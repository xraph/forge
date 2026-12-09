import { afterEach, describe, expect, it } from 'vitest';

import { configureClient, QueryCache, setClient } from '../src';
import { requestStream, streamRequest } from '../src/request-stream';
import type { SSEFrame } from '../src/sse';
import { RestTransport, statusOf } from '../src/transport';
import type { OperationMeta, RestClientLike, RestRequestConfig } from '../src/transport';
import { HttpFailure } from './harness';

/** The real target: TwinOS's agent chat, a POST answered as SSE. */
const chat: OperationMeta = {
  method: 'POST',
  path: '/twinos/api/v1/agents/{id}/chat/stream',
  provides: [],
  invalidates: [],
  security: ['bearerAuth'],
  bodyCodec: 'ChatRequestBody',
  responseCodec: 'Ignored',
  stream: 'sse',
  events: ['content_delta', 'message_end'],
};

const CHAT_REPLY =
  'event: content_delta\ndata: {"type":"content_delta","content":"Hi"}\n\n' +
  'event: done\ndata: {"run_id":"r1","session_id":"s1"}\n\n';

interface Body {
  readonly stream: ReadableStream<Uint8Array>;
  /** Whether the consumer cancelled it. */
  cancelled(): boolean;
}

function sseBody(text: string, keepOpen = false): Body {
  let cancelled = false;
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      controller.enqueue(new TextEncoder().encode(text));

      if (!keepOpen) controller.close();
    },
    cancel() {
      cancelled = true;
    },
  });

  return { stream, cancelled: () => cancelled };
}

function sse(body: Body | string, status = 200): Response {
  const stream = typeof body === 'string' ? sseBody(body).stream : body.stream;

  return new Response(stream, {
    status,
    headers: { 'content-type': 'text/event-stream; charset=utf-8' },
  });
}

interface StreamClient extends RestClientLike {
  readonly calls: RestRequestConfig[];
}

/** A generated client that streams: `handler` answers each attempt. */
function streamClient(
  handler: (config: RestRequestConfig, attempt: number) => Response | Promise<Response>,
): StreamClient {
  const calls: RestRequestConfig[] = [];

  return {
    calls,
    request: () => Promise.reject(new Error('request() must not be used for a stream')),
    stream(config) {
      const attempt = calls.length;
      calls.push({ ...config, headers: { ...config.headers } });

      return Promise.resolve().then(() => handler(config, attempt));
    },
  };
}

async function collect(stream: AsyncIterable<SSEFrame>): Promise<SSEFrame[]> {
  const frames: SSEFrame[] = [];

  for await (const frame of stream) frames.push(frame);

  return frames;
}

async function failure(stream: AsyncIterable<SSEFrame>): Promise<unknown> {
  try {
    await collect(stream);
  } catch (error) {
    return error;
  }

  throw new Error('expected the stream to fail');
}

afterEach(() => setClient(undefined));

describe('streamRequest', () => {
  it('sends the operation like a REST call and yields its frames raw', async () => {
    const client = streamClient(() => sse(CHAT_REPLY));
    const transport = new RestTransport({
      client,
      baseUrl: 'https://api.test',
      credentials: 'include',
      auth: { credentials: () => ({ Authorization: 'Bearer t0' }) },
    });

    const frames = await collect(
      streamRequest(transport, {
        meta: chat,
        args: { path: { id: 'agent/1' }, query: { trace: true }, body: { message: 'hello' } },
        headers: { 'X-Trace': 'abc' },
      }),
    );

    expect(frames).toEqual([
      { event: 'content_delta', data: '{"type":"content_delta","content":"Hi"}' },
      { event: 'done', data: '{"run_id":"r1","session_id":"s1"}' },
    ]);

    const [sent] = client.calls;

    expect(sent?.method).toBe('POST');
    expect(sent?.url).toBe('https://api.test/twinos/api/v1/agents/agent%2F1/chat/stream?trace=true');
    expect(sent?.body).toEqual({ message: 'hello' });
    expect(sent?.bodyCodec).toBe('ChatRequestBody');
    // The response is SSE, never a JSON document a codec could decode.
    expect(sent?.responseCodec).toBeUndefined();
    expect(sent?.credentials).toBe('include');
    expect(sent?.headers).toEqual({
      Accept: 'text/event-stream',
      Authorization: 'Bearer t0',
      'X-Trace': 'abc',
    });
  });

  it('sends Last-Event-ID when the caller resumes', async () => {
    const client = streamClient(() => sse(CHAT_REPLY));
    const transport = new RestTransport({ client });

    await collect(
      streamRequest(transport, { meta: chat, args: { path: { id: 'a1' } }, lastEventId: 'evt-7' }),
    );

    expect(client.calls[0]?.headers?.['Last-Event-ID']).toBe('evt-7');
  });

  it.each([
    ['a JSON message', 'application/json', '{"message":"agent is busy","error":"busy"}', 'agent is busy'],
    ['a JSON error', 'application/problem+json', '{"error":"no such agent"}', 'no such agent'],
    ['the body text', 'text/plain', 'upstream exploded', 'upstream exploded'],
    ['the method, path and status', 'text/plain', '', 'POST /twinos/api/v1/agents/{id}/chat/stream: 503'],
  ])('fails a non-2xx with its status and %s', async (_name, type, text, message) => {
    const client = streamClient(
      () => new Response(text, { status: 503, headers: { 'content-type': type } }),
    );

    const error = await failure(
      streamRequest(new RestTransport({ client }), { meta: chat, args: { path: { id: 'a1' } } }),
    );

    expect(statusOf(error)).toBe(503);
    expect((error as Error).message).toBe(message);
    expect(client.calls).toHaveLength(1);
  });

  it('passes through the status error a generated client throws', async () => {
    const client = streamClient(() => Promise.reject(new HttpFailure(404)));

    const error = await failure(
      streamRequest(new RestTransport({ client }), { meta: chat, args: { path: { id: 'a1' } } }),
    );

    expect(statusOf(error)).toBe(404);
  });

  it('refreshes once on a 401 before any frame, then retries once', async () => {
    let token = 't0';
    let refreshes = 0;
    const client = streamClient((config) =>
      config.headers?.Authorization === 'Bearer t1'
        ? sse(CHAT_REPLY)
        : new Response('{"message":"expired"}', {
            status: 401,
            headers: { 'content-type': 'application/json' },
          }),
    );
    const transport = new RestTransport({
      client,
      auth: {
        credentials: () => ({ Authorization: `Bearer ${token}` }),
        refresh: () => {
          refreshes++;
          token = 't1';
        },
      },
    });

    const frames = await collect(
      streamRequest(transport, { meta: chat, args: { path: { id: 'a1' } } }),
    );

    expect(frames).toHaveLength(2);
    expect(refreshes).toBe(1);
    expect(client.calls.map((call) => call.headers?.Authorization)).toEqual([
      'Bearer t0',
      'Bearer t1',
    ]);
  });

  it('does not loop on a second 401', async () => {
    let refreshes = 0;
    const client = streamClient(
      () => new Response('', { status: 401, headers: { 'content-type': 'text/plain' } }),
    );
    const transport = new RestTransport({
      client,
      auth: { credentials: () => ({ Authorization: 'Bearer t' }), refresh: () => void refreshes++ },
    });

    const error = await failure(
      streamRequest(transport, { meta: chat, args: { path: { id: 'a1' } } }),
    );

    expect(statusOf(error)).toBe(401);
    expect(refreshes).toBe(1);
    expect(client.calls).toHaveLength(2);
  });

  it('never retries once a frame was read', async () => {
    let refreshes = 0;
    const broken = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(new TextEncoder().encode('data: one\n\n'));
      },
      pull(controller) {
        controller.error(Object.assign(new Error('connection reset'), { status: 401 }));
      },
    });
    const client = streamClient(() => sse({ stream: broken, cancelled: () => false }));
    const transport = new RestTransport({
      client,
      auth: { refresh: () => void refreshes++ },
    });
    const frames: SSEFrame[] = [];

    await expect(async () => {
      for await (const frame of streamRequest(transport, { meta: chat, args: { path: { id: 'a' } } })) {
        frames.push(frame);
      }
    }).rejects.toThrow('connection reset');

    expect(frames).toEqual([{ data: 'one' }]);
    expect(client.calls).toHaveLength(1);
    expect(refreshes).toBe(0);
  });

  it('fails a 2xx that is not an event stream, and releases its body', async () => {
    const body = sseBody('{"ok":true}');
    const client = streamClient(
      () => new Response(body.stream, { status: 200, headers: { 'content-type': 'application/json' } }),
    );

    const error = await failure(
      streamRequest(new RestTransport({ client }), { meta: chat, args: { path: { id: 'a1' } } }),
    );

    expect((error as Error).message).toBe(
      'POST /twinos/api/v1/agents/{id}/chat/stream: expected text/event-stream, got application/json',
    );
    expect(body.cancelled()).toBe(true);
  });

  it('ends the iteration when the caller aborts, and releases the body', async () => {
    const body = sseBody('data: first\n\n', true);
    const client = streamClient(() => sse(body));
    const controller = new AbortController();
    const frames: SSEFrame[] = [];

    for await (const frame of streamRequest(new RestTransport({ client }), {
      meta: chat,
      args: { path: { id: 'a1' } },
      signal: controller.signal,
    })) {
      frames.push(frame);
      controller.abort();
    }

    expect(frames).toEqual([{ data: 'first' }]);
    expect(body.cancelled()).toBe(true);
    expect(client.calls[0]?.signal).toBe(controller.signal);
  });

  it('says so when the configured client cannot stream', async () => {
    const transport = new RestTransport({ client: { request: <T>() => Promise.resolve({} as T) } });

    await expect(
      collect(streamRequest(transport, { meta: chat, args: { path: { id: 'a1' } } })),
    ).rejects.toThrow(/cannot stream/);
  });
});

describe('requestStream', () => {
  it('streams through the transport configureClient was given', async () => {
    const client = streamClient(() => sse(CHAT_REPLY));

    configureClient({ transport: new RestTransport({ client }), entities: {} });

    const agentsChatStream = requestStream<'content_delta' | 'message_end'>(chat);

    expect(agentsChatStream.kind).toBe('stream');
    expect(agentsChatStream.meta).toBe(chat);

    const frames = await collect(
      agentsChatStream({ path: { id: 'a1' }, body: { message: 'hi' } }, { lastEventId: '3' }),
    );

    expect(frames.map((frame) => frame.event)).toEqual(['content_delta', 'done']);
    expect(client.calls[0]?.headers?.['Last-Event-ID']).toBe('3');
  });

  it('uses the cache it is handed over the default', async () => {
    const client = streamClient(() => sse(CHAT_REPLY));
    const cache = new QueryCache({ transport: new RestTransport({ client }), entities: {} });

    const frames = await collect(requestStream(chat)({ path: { id: 'a1' } }, { client: cache }));

    expect(frames).toHaveLength(2);
  });

  it('refuses a transport with no request seam', () => {
    const cache = new QueryCache({
      transport: { execute: () => Promise.resolve({}) },
      entities: {},
    });

    expect(() => requestStream(chat)({ path: { id: 'a1' } }, { client: cache })).toThrow(
      /cannot stream/,
    );
  });
});
