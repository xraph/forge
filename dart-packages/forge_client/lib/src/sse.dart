/// The server-sent events wire format, parsed in Dart for platforms with no
/// `EventSource`. Follows the WHATWG HTML "event stream interpretation".
library;

import 'dart:async';
import 'dart:convert';

/// One frame of a server-sent event stream, with the fields its own block
/// sent. Unlike [SseEvent] nothing is defaulted or carried over from an
/// earlier frame: [event], [id] and [retry] are null when this frame did not
/// send them.
final class SseFrame {
  /// A frame carrying [data].
  const SseFrame({required this.data, this.event, this.id, this.retry});

  /// The `event` field, or null when the frame named none (or an empty one).
  final String? event;

  /// The `id` field this frame sent, or null when it sent none.
  final String? id;

  /// The data lines, joined with a newline. Raw text, never JSON-decoded.
  final String data;

  /// The `retry` field in milliseconds, or null when the frame sent none.
  final int? retry;

  @override
  bool operator ==(Object other) =>
      other is SseFrame &&
      other.event == event &&
      other.id == id &&
      other.data == data &&
      other.retry == retry;

  @override
  int get hashCode => Object.hash(event, id, data, retry);

  @override
  String toString() =>
      'SseFrame(${event ?? '-'}, $data${id == null ? '' : ', id: $id'}'
      '${retry == null ? '' : ', retry: $retry'})';
}

/// Turns decoded text chunks into [SseFrame]s, by the same rules as
/// [SseParser]: LF, CR or CRLF line endings (split across chunks or not),
/// comments skipped, data lines joined with a newline, a frame dispatched on a
/// blank line only when it has data, and an incomplete frame at the end of the
/// stream dropped.
///
/// Cancelling the output cancels the source at once.
final class SseFrameParser extends StreamTransformerBase<String, SseFrame> {
  /// The parser holds no state between streams.
  const SseFrameParser();

  @override
  Stream<SseFrame> bind(Stream<String> stream) => _parse(
    stream,
    (machine, chunk) => [
      for (final dispatched in machine.feed(chunk)) dispatched.frame,
    ],
  );
}

/// Reads a response body of server-sent events: decodes the bytes as UTF-8,
/// a character split across chunks included, and parses the text with
/// [SseFrameParser]. Malformed UTF-8 is replaced rather than thrown on.
Stream<SseFrame> decodeSseFrames(Stream<List<int>> bytes) => bytes
    .transform(const Utf8Decoder(allowMalformed: true))
    .transform(const SseFrameParser());

/// Runs a [_Machine] over [stream], emitting what [take] reads from each
/// chunk. Built on a controller rather than `async*` so that cancelling the
/// output cancels the source at once (see [SseParser]).
Stream<T> _parse<T>(
  Stream<String> stream,
  List<T> Function(_Machine machine, String chunk) take, {
  void Function(String id)? onLastEventId,
}) {
  final machine = _Machine(onLastEventId);
  late final StreamController<T> controller;
  StreamSubscription<String>? source;

  controller = StreamController<T>(
    onListen: () {
      source = stream.listen(
        (chunk) => take(machine, chunk).forEach(controller.add),
        onError: controller.addError,
        onDone: () => unawaited(controller.close()),
      );
    },
    onPause: () => source?.pause(),
    onResume: () => source?.resume(),
    onCancel: () => source?.cancel(),
  );

  return controller.stream;
}

/// One dispatched event.
final class SseEvent {
  /// An event named [event] carrying [data].
  const SseEvent({required this.event, required this.data, this.lastEventId});

  /// The event type; `message` when the stream named none.
  final String event;

  /// The data lines, joined with a newline.
  final String data;

  /// The last event id the stream set at or before this event, or null.
  final String? lastEventId;

  @override
  bool operator ==(Object other) =>
      other is SseEvent &&
      other.event == event &&
      other.data == data &&
      other.lastEventId == lastEventId;

  @override
  int get hashCode => Object.hash(event, data, lastEventId);

  @override
  String toString() => 'SseEvent($event, $data, id: $lastEventId)';
}

/// Turns decoded text chunks into [SseEvent]s.
///
/// Lines end in LF, CR or CRLF, and a CRLF may be split across chunks. An
/// event is dispatched on a blank line; one the stream ends inside is dropped,
/// as the spec requires, so a connection that dies mid-event never delivers
/// half a payload. `retry` is ignored: the subscription manager owns backoff.
///
/// The last event id is committed at a blank line, whether or not the event
/// carried data, as the spec's dispatch step does. [onLastEventId] hears each
/// change, an empty string meaning the stream cleared it. An id inside an
/// event the stream ended in the middle of is never committed.
///
/// Built on a controller rather than `async*` so that cancelling the output
/// cancels the source at once. A cancelled `async*` generator waits for its
/// next input event before it finishes, which would leave a quiet SSE
/// connection open until the server happened to write again.
final class SseParser extends StreamTransformerBase<String, SseEvent> {
  /// The parser holds no state between streams. [onLastEventId] is told each
  /// time a blank line commits a different last event id.
  const SseParser({this.onLastEventId});

  /// Called with the committed last event id, or `''` when it was cleared.
  final void Function(String id)? onLastEventId;

  @override
  Stream<SseEvent> bind(Stream<String> stream) => _parse(
    stream,
    (machine, chunk) => [
      for (final (:frame, :lastEventId) in machine.feed(chunk))
        SseEvent(
          event: frame.event ?? 'message',
          data: frame.data,
          lastEventId: lastEventId,
        ),
    ],
    onLastEventId: onLastEventId,
  );
}

final RegExp _digits = RegExp(r'^[0-9]+$');

/// The parser's state between chunks of one stream.
final class _Machine {
  _Machine(this._onLastEventId);

  final void Function(String id)? _onLastEventId;
  String? _committedId;
  final StringBuffer _line = StringBuffer();
  final StringBuffer _data = StringBuffer();
  String _type = '';
  bool _hasData = false;
  String? _frameId;
  int? _retry;
  String? _lastEventId;
  bool _skipLineFeed = false;
  bool _first = true;

  /// The frames [chunk] completes, in order, each with the last event id
  /// committed when it was dispatched.
  List<({SseFrame frame, String? lastEventId})> feed(String chunk) {
    final events = <({SseFrame frame, String? lastEventId})>[];

    for (var i = 0; i < chunk.length; i++) {
      final unit = chunk.codeUnitAt(i);

      if (_first) {
        _first = false;

        if (unit == 0xFEFF) continue;
      }

      if (_skipLineFeed) {
        _skipLineFeed = false;

        if (unit == 0x0A) continue;
      }

      if (unit != 0x0A && unit != 0x0D) {
        _line.writeCharCode(unit);

        continue;
      }

      if (unit == 0x0D) _skipLineFeed = true;

      final text = _line.toString();
      _line.clear();

      if (text.isEmpty) {
        if (_lastEventId case final id? when id != _committedId) {
          _committedId = id;
          _onLastEventId?.call(id);
        }

        if (_hasData) {
          events.add((
            frame: SseFrame(
              event: _type.isEmpty ? null : _type,
              id: _frameId,
              data: _data.toString(),
              retry: _retry,
            ),
            lastEventId: _lastEventId,
          ));
        }

        _type = '';
        _data.clear();
        _hasData = false;
        _frameId = null;
        _retry = null;

        continue;
      }

      if (text.startsWith(':')) continue;

      final colon = text.indexOf(':');
      final field = colon == -1 ? text : text.substring(0, colon);
      var value = colon == -1 ? '' : text.substring(colon + 1);

      if (value.startsWith(' ')) value = value.substring(1);

      switch (field) {
        case 'event':
          _type = value;
        case 'data':
          if (_hasData) _data.write('\n');
          _data.write(value);
          _hasData = true;
        case 'id':
          if (!value.contains('\u0000')) _lastEventId = _frameId = value;
        case 'retry':
          if (_digits.hasMatch(value)) _retry = int.tryParse(value) ?? _retry;
      }
    }

    return events;
  }
}
