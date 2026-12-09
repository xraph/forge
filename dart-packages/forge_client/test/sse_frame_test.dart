import 'dart:convert';

import 'package:forge_client/forge_client.dart';
import 'package:test/test.dart';

Future<List<SseFrame>> _parse(List<String> chunks) =>
    Stream.fromIterable(chunks).transform(const SseFrameParser()).toList();

Future<List<SseFrame>> _parseBytes(List<List<int>> chunks) =>
    decodeSseFrames(Stream.fromIterable(chunks)).toList();

void main() {
  test('a frame carries its event, id, data and retry as sent', () async {
    expect(
      await _parse([
        'event: content_delta\nid: 7\nretry: 1500\n'
            'data: {"type":"content_delta","content":"Hi"}\n\n',
      ]),
      [
        const SseFrame(
          event: 'content_delta',
          id: '7',
          retry: 1500,
          data: '{"type":"content_delta","content":"Hi"}',
        ),
      ],
    );
  });

  test('event, id and retry are absent when the frame sent none', () async {
    final frames = await _parse(['data: x\n\n']);

    expect(frames, [const SseFrame(data: 'x')]);
    expect(frames.single.event, isNull);
    expect(frames.single.id, isNull);
    expect(frames.single.retry, isNull);
  });

  test('an empty event field names no event', () async {
    expect(await _parse(['event:\ndata: x\n\n']), [const SseFrame(data: 'x')]);
  });

  test('each frame has only the fields its own block sent', () async {
    expect(await _parse(['id: 1\nevent: a\ndata: x\n\ndata: y\n\n']), [
      const SseFrame(event: 'a', id: '1', data: 'x'),
      const SseFrame(data: 'y'),
    ]);
  });

  test('data stays raw text and is never JSON-decoded', () async {
    final frames = await _parse(['data: {"n":1}\n\n']);

    expect(frames.single.data, '{"n":1}');
  });

  test('several data lines join with a newline', () async {
    expect(await _parse(['data: a\ndata:\ndata: b\n\n']), [
      const SseFrame(data: 'a\n\nb'),
    ]);
  });

  test('one leading space after the colon is stripped, and only one', () async {
    expect(await _parse(['data:  two\n\ndata:none\n\n']), [
      const SseFrame(data: ' two'),
      const SseFrame(data: 'none'),
    ]);
  });

  test(
    'lines end with LF, CRLF or CR, a CRLF split across chunks too',
    () async {
      expect(
        await _parse([
          'data: a\r\n\r\ndata: b\r',
          '\n\r\ndata: c\r\rdata: d\n\n',
        ]),
        [
          const SseFrame(data: 'a'),
          const SseFrame(data: 'b'),
          const SseFrame(data: 'c'),
          const SseFrame(data: 'd'),
        ],
      );
    },
  );

  test('comments are skipped', () async {
    expect(await _parse([': keepalive\n\n:x\ndata: a\n: mid\n\n']), [
      const SseFrame(data: 'a'),
    ]);
  });

  test('a block with no data lines is not dispatched', () async {
    expect(await _parse(['event: ping\nid: 4\nretry: 10\n\ndata: a\n\n']), [
      const SseFrame(data: 'a'),
    ]);
  });

  test('a retry that is not all digits is ignored', () async {
    expect(await _parse(['retry: 1.5\ndata: a\n\nretry: x\ndata: b\n\n']), [
      const SseFrame(data: 'a'),
      const SseFrame(data: 'b'),
    ]);
  });

  test('an id containing NUL is ignored', () async {
    expect(await _parse(['id: a\u0000b\ndata: x\n\n']), [
      const SseFrame(data: 'x'),
    ]);
  });

  test('an incomplete frame at the end of the stream is discarded', () async {
    expect(await _parse(['data: a\n\ndata: b\n']), [const SseFrame(data: 'a')]);
    expect(await _parse(['data: a\n\ndata: b']), [const SseFrame(data: 'a')]);
  });

  test('a field split across chunks is read whole', () async {
    expect(await _parse(['ev', 'ent: message_', 'end\nda', 'ta: {}\n', '\n']), [
      const SseFrame(event: 'message_end', data: '{}'),
    ]);
  });

  test(
    'bytes decode as UTF-8 even when a character is split across chunks',
    () async {
      final bytes = utf8.encode(
        'event: content_delta\ndata: café \u{1F600}\n\n',
      );
      // Split inside the two-byte é and inside the four-byte emoji.
      final e = bytes.indexOf(0xC3) + 1;
      final emoji = bytes.indexOf(0xF0) + 2;

      expect(
        await _parseBytes([
          bytes.sublist(0, e),
          bytes.sublist(e, emoji),
          bytes.sublist(emoji),
        ]),
        [const SseFrame(event: 'content_delta', data: 'café \u{1F600}')],
      );
    },
  );

  test('a leading byte order mark is skipped', () async {
    expect(
      await _parseBytes([
        [0xEF, 0xBB, 0xBF, ...utf8.encode('data: a\n\n')],
      ]),
      [const SseFrame(data: 'a')],
    );
  });

  test('frames compare by value', () {
    expect(
      const SseFrame(event: 'a', id: '1', data: 'x', retry: 2),
      const SseFrame(event: 'a', id: '1', data: 'x', retry: 2),
    );
    expect(
      const SseFrame(event: 'a', data: 'x'),
      isNot(const SseFrame(data: 'x')),
    );
  });

  test(
    'the existing SseParser still reports the committed last event id',
    () async {
      expect(
        await Stream.fromIterable(['id: 1\ndata: a\n\nevent: e\ndata: b\n\n'])
            .transform(const SseParser())
            .toList(),
        [
          const SseEvent(event: 'message', data: 'a', lastEventId: '1'),
          const SseEvent(event: 'e', data: 'b', lastEventId: '1'),
        ],
      );
    },
  );
}
