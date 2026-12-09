// RestTransport.stream: an operation sent like any REST call whose response
// body is read as server-sent events.
import 'dart:async';
import 'dart:convert';

import 'package:forge_client/forge_client.dart';
import 'package:http/http.dart' as http;
import 'package:test/test.dart';

import 'support/harness.dart';

const chat = OperationMeta(
  id: 'op_agents_chat_stream',
  method: 'POST',
  path: '/twinos/api/v1/agents/{id}/chat/stream',
  security: ['bearer'],
  bodyCodec: _ShoutingCodec(),
);

/// Upper-cases every key, standing in for a generated wire codec.
final class _ShoutingCodec implements WireCodec {
  const _ShoutingCodec();

  @override
  Object? decode(Object? wire) => wire;

  @override
  Object? encode(Object? client) => {
    for (final MapEntry(:key, :value)
        in (client! as Map<String, Object?>).entries)
      key.toUpperCase(): value,
  };
}

/// One response body the test writes to, and whether the transport let it go.
final class _Body {
  _Body() {
    controller = StreamController<List<int>>(onCancel: () => released = true);
  }

  late final StreamController<List<int>> controller;
  bool released = false;

  void write(String text) => controller.add(utf8.encode(text));

  Future<void> close() => controller.close();
}

/// A network that answers each request with whatever [respond] builds,
/// recording the requests, their bodies and whether each was aborted.
final class _Network extends http.BaseClient {
  _Network(this.respond);

  final FutureOr<http.StreamedResponse> Function(int call) respond;
  final List<http.BaseRequest> requests = [];
  final List<String> bodies = [];
  final List<bool> aborted = [];

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    final index = requests.length;
    requests.add(request);
    aborted.add(false);
    bodies.add(await request.finalize().bytesToString());

    if (request is http.Abortable) {
      unawaited(request.abortTrigger?.then((_) => aborted[index] = true));
    }

    return respond(index);
  }
}

http.StreamedResponse _events(
  _Body body, {
  int status = 200,
  String type = 'text/event-stream',
}) => http.StreamedResponse(
  body.controller.stream,
  status,
  headers: {'content-type': type},
);

http.StreamedResponse _reply(int status, String text, {String? type}) =>
    http.StreamedResponse(
      Stream.value(utf8.encode(text)),
      status,
      headers: {'content-type': ?type},
    );

TransportRequest _call({
  Map<String, Object?> path = const {'id': 'a/1'},
  Future<void>? cancel,
}) => TransportRequest(
  meta: chat,
  args: TagContext(
    path: path,
    query: const {'mode': 'fast'},
    body: const {'message': 'hello'},
  ),
  cancel: cancel,
);

void main() {
  test('sends the operation like a REST call and yields the frames', () async {
    final body = _Body();
    final network = _Network((_) => _events(body));
    final transport = RestTransport(
      baseUrl: Uri.parse('https://api.test/'),
      client: network,
      headers: const {'x-app': 'probe'},
      auth: AuthProvider.callbacks(
        credentials: (meta) => {'authorization': 'Bearer t1'},
      ),
    );

    final frames = transport.stream(_call(), lastEventId: '41').toList();
    await settle();
    body
      ..write('event: content_delta\nid: 42\n')
      ..write('data: {"type":"content_delta","content":"Hi"}\n\n')
      ..write('event: done\ndata: {"run_id":"r1","session_id":"s1"}\n\n');
    await body.close();

    expect(await frames, [
      const SseFrame(
        event: 'content_delta',
        id: '42',
        data: '{"type":"content_delta","content":"Hi"}',
      ),
      const SseFrame(event: 'done', data: '{"run_id":"r1","session_id":"s1"}'),
    ]);

    final sent = network.requests.single;

    expect(sent.method, 'POST');
    expect(
      sent.url.toString(),
      'https://api.test/twinos/api/v1/agents/a%2F1/chat/stream?mode=fast',
    );
    expect(sent.headers['accept'], 'text/event-stream');
    expect(sent.headers['last-event-id'], '41');
    expect(sent.headers['authorization'], 'Bearer t1');
    expect(sent.headers['x-app'], 'probe');
    expect(sent.headers['content-type'], startsWith('application/json'));
    expect(jsonDecode(network.bodies.single), {'MESSAGE': 'hello'});
  });

  test('sends no Last-Event-ID when the caller gives none', () async {
    final body = _Body();
    final network = _Network((_) => _events(body));
    final transport = RestTransport(baseUrl: base, client: network);

    final frames = transport.stream(_call()).toList();
    await settle();
    await body.close();
    await frames;

    expect(
      network.requests.single.headers.containsKey('last-event-id'),
      isFalse,
    );
  });

  test('delivers each frame as it arrives, before the body ends', () async {
    final body = _Body();
    final transport = RestTransport(
      baseUrl: base,
      client: _Network((_) => _events(body)),
    );
    final seen = <SseFrame>[];

    final subscription = transport.stream(_call()).listen(seen.add);
    await settle();
    body.write('data: one\n\n');
    await settle();

    expect(seen, [const SseFrame(data: 'one')]);

    await subscription.cancel();
  });

  group('a non-2xx response fails with an HttpStatusError carrying', () {
    Future<HttpStatusError> failWith(http.StreamedResponse response) async {
      final transport = RestTransport(
        baseUrl: base,
        client: _Network((_) => response),
      );

      try {
        await transport.stream(_call()).toList();
      } on HttpStatusError catch (error) {
        return error;
      }

      fail('expected an HttpStatusError');
    }

    test('the JSON message', () async {
      final error = await failWith(
        _reply(
          404,
          '{"message":"no agent","error":"x"}',
          type: 'application/json',
        ),
      );

      expect(error.status, 404);
      expect(error.message, 'no agent');
      expect(error.body, {'message': 'no agent', 'error': 'x'});
      expect(statusOf(error), 404);
    });

    test('else the JSON error', () async {
      final error = await failWith(
        _reply(422, '{"error":"bad body"}', type: 'application/json'),
      );

      expect(error.message, 'bad body');
    });

    test('else the body text', () async {
      final error = await failWith(
        _reply(502, 'upstream down', type: 'text/plain'),
      );

      expect(error.message, 'upstream down');
    });

    test('else the method, path and status', () async {
      final error = await failWith(_reply(500, ''));

      expect(error.status, 500);
      expect(error.message, 'POST /twinos/api/v1/agents/{id}/chat/stream: 500');
      expect(error.toString(), contains('500'));
    });
  });

  test(
    'a 401 refreshes once and retries once with the new credential',
    () async {
      final body = _Body();
      var token = 'old';
      var refreshes = 0;
      final network = _Network(
        (call) => call == 0
            ? _reply(401, '{"message":"expired"}', type: 'application/json')
            : _events(body),
      );
      final transport = RestTransport(
        baseUrl: base,
        client: network,
        auth: AuthProvider.callbacks(
          credentials: (meta) => {'authorization': 'Bearer $token'},
          refresh: () {
            refreshes++;
            token = 'new';
          },
        ),
      );

      final frames = transport.stream(_call()).toList();
      await settle();
      body.write('data: ok\n\n');
      await body.close();

      expect(await frames, [const SseFrame(data: 'ok')]);
      expect(refreshes, 1);
      expect(network.requests.map((r) => r.headers['authorization']), [
        'Bearer old',
        'Bearer new',
      ]);
    },
  );

  test('a second 401 after the refresh is final', () async {
    var refreshes = 0;
    final network = _Network(
      (_) => _reply(401, '{"message":"denied"}', type: 'application/json'),
    );
    final transport = RestTransport(
      baseUrl: base,
      client: network,
      auth: AuthProvider.callbacks(
        credentials: (meta) => {'authorization': 'Bearer t'},
        refresh: () => refreshes++,
      ),
    );

    await expectLater(
      transport.stream(_call()).toList(),
      throwsA(httpError(401)),
    );
    expect(refreshes, 1);
    expect(network.requests, hasLength(2));
  });

  test('a 401 with no refresh to call is final', () async {
    final network = _Network((_) => _reply(401, ''));
    final transport = RestTransport(
      baseUrl: base,
      client: network,
      auth: AuthProvider.callbacks(credentials: (meta) => const {}),
    );

    await expectLater(
      transport.stream(_call()).toList(),
      throwsA(httpError(401)),
    );
    expect(network.requests, hasLength(1));
  });

  test('a failed refresh leaves the 401 standing', () async {
    final network = _Network(
      (_) => _reply(401, '{"message":"expired"}', type: 'application/json'),
    );
    final transport = RestTransport(
      baseUrl: base,
      client: network,
      auth: AuthProvider.callbacks(
        credentials: (meta) => const {},
        refresh: () => throw StateError('signed out'),
      ),
    );

    await expectLater(
      transport.stream(_call()).toList(),
      throwsA(
        isA<HttpStatusError>()
            .having((e) => e.status, 'status', 401)
            .having((e) => e.message, 'message', 'expired'),
      ),
    );
    expect(network.requests, hasLength(1));
  });

  test('is never retried once a frame has been read', () async {
    final body = _Body();
    final network = _Network((_) => _events(body));
    final transport = RestTransport(baseUrl: base, client: network);
    final seen = <SseFrame>[];
    final failed = Completer<Object>();

    transport
        .stream(_call())
        .listen(seen.add, onError: failed.complete, cancelOnError: true);
    await settle();
    body
      ..write('data: one\n\n')
      ..controller.addError(http.ClientException('connection reset'));

    expect(await failed.future, isA<http.ClientException>());
    expect(seen, [const SseFrame(data: 'one')]);
    expect(network.requests, hasLength(1));
  });

  test(
    'a 2xx that is not an event stream fails and releases the body',
    () async {
      final body = _Body();
      final transport = RestTransport(
        baseUrl: base,
        client: _Network((_) => _events(body, type: 'application/json')),
      );

      await expectLater(
        transport.stream(_call()).toList(),
        throwsA(
          isA<FormatException>().having(
            (e) => e.message,
            'message',
            allOf(contains('text/event-stream'), contains('application/json')),
          ),
        ),
      );
      expect(body.released, isTrue);
    },
  );

  test('accepts an event-stream content type with parameters', () async {
    final body = _Body();
    final transport = RestTransport(
      baseUrl: base,
      client: _Network(
        (_) => _events(body, type: 'Text/Event-Stream; charset=utf-8'),
      ),
    );

    final frames = transport.stream(_call()).toList();
    await settle();
    body.write('data: x\n\n');
    await body.close();

    expect(await frames, [const SseFrame(data: 'x')]);
  });

  test('a missing path parameter fails before anything is sent', () async {
    final network = _Network((_) => _events(_Body()));
    final transport = RestTransport(baseUrl: base, client: network);

    await expectLater(
      transport.stream(_call(path: const {})).toList(),
      throwsA(isA<MissingPathParamsError>()),
    );
    expect(network.requests, isEmpty);
  });

  test(
    'cancelling the subscription aborts the request and releases the body',
    () async {
      final body = _Body();
      final network = _Network((_) => _events(body));
      final transport = RestTransport(baseUrl: base, client: network);

      final subscription = transport.stream(_call()).listen((_) {});
      await settle();
      await subscription.cancel();
      await settle();

      expect(body.released, isTrue);
      expect(network.aborted.single, isTrue);
    },
  );

  test('cancelling before the response arrives aborts the request', () async {
    final answer = Completer<http.StreamedResponse>();
    final network = _Network((_) => answer.future);
    final transport = RestTransport(baseUrl: base, client: network);

    final subscription = transport.stream(_call()).listen((_) {});
    await settle();
    await subscription.cancel();
    await settle();

    expect(network.aborted.single, isTrue);

    // A response that lands after the cancel is let go, not read.
    final late = _Body();
    answer.complete(_events(late));
    await settle();

    expect(late.released, isTrue);
  });

  test(
    'completing the cancel future ends the stream and aborts the request',
    () async {
      final body = _Body();
      final cancel = Completer<void>();
      final network = _Network((_) => _events(body));
      final transport = RestTransport(baseUrl: base, client: network);
      final seen = <SseFrame>[];

      final done = Completer<void>();
      transport
          .stream(_call(cancel: cancel.future))
          .listen(seen.add, onDone: done.complete, onError: done.completeError);
      await settle();
      body.write('data: one\n\n');
      await settle();
      cancel.complete();

      await done.future;

      expect(seen, [const SseFrame(data: 'one')]);
      expect(body.released, isTrue);
      expect(network.aborted.single, isTrue);
    },
  );

  test('a cancel already complete sends nothing', () async {
    final network = _Network((_) => _events(_Body()));
    final transport = RestTransport(baseUrl: base, client: network);

    expect(
      await transport.stream(_call(cancel: Future<void>.value())).toList(),
      isEmpty,
    );
    expect(network.requests, isEmpty);
  });

  test('the timeout bounds waiting for the response, not the stream', () async {
    final body = _Body();
    final stalled = _Network((_) => Completer<http.StreamedResponse>().future);
    final open = _Network((_) => _events(body));

    await expectLater(
      RestTransport(
        baseUrl: base,
        client: stalled,
        timeout: const Duration(milliseconds: 10),
      ).stream(_call()).toList(),
      throwsA(isA<TimeoutException>()),
    );
    expect(stalled.aborted.single, isTrue);

    final frames = RestTransport(
      baseUrl: base,
      client: open,
      timeout: const Duration(milliseconds: 10),
    ).stream(_call()).toList();
    await Future<void>.delayed(const Duration(milliseconds: 30));
    body.write('data: late\n\n');
    await body.close();

    expect(await frames, [const SseFrame(data: 'late')]);
  });

  test('reports the request to the observer', () async {
    final body = _Body();
    final events = <RequestEvent>[];
    final transport = RestTransport(
      baseUrl: base,
      client: _Network((_) => _events(body)),
      observer: events.add,
    );

    final frames = transport.stream(_call()).toList();
    await settle();
    await body.close();
    await frames;

    expect(
      events.first,
      isA<RequestStarted>().having((e) => e.limit, 'limit', 1),
    );
    expect(
      events.last,
      isA<RequestSettled>().having((e) => e.ok, 'ok', isTrue),
    );
  });
}
