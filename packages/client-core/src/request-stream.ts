import type { QueryCache } from './cache.js';
import { getClient } from './client.js';
import { readSSE } from './sse.js';
import type { SSEFrame } from './sse.js';
import type { TagContext } from './tags.js';
import type {
  OperationMeta,
  RestClientLike,
  RestRequestConfig,
  Transport,
  TransportRequest,
} from './transport.js';

/** One request stream invocation. */
export interface StreamRequest extends TransportRequest {
  /** Sent as `Last-Event-ID`, to resume after the last frame the caller saw. */
  readonly lastEventId?: string | undefined;
}

/**
 * A transport a request stream can be sent through: `RestTransport`, or
 * anything else offering its `dispatch` seam.
 */
export interface DispatchingTransport extends Transport {
  dispatch<T>(
    request: TransportRequest,
    run: (client: RestClientLike, config: RestRequestConfig) => Promise<T>,
  ): Promise<T>;
}

/**
 * A request stream failed before its first frame.
 *
 * `status` is the HTTP status when the server answered with one, which is what
 * `statusOf` reads, so the status helpers a REST error goes through work on
 * this one too. It is undefined for a 2xx that was not an event stream.
 */
export class RequestStreamError extends Error {
  readonly status: number | undefined;

  constructor(message: string, status?: number) {
    super(message);

    this.name = 'RequestStreamError';
    this.status = status;
  }
}

/**
 * Send a request stream and yield its frames.
 *
 * The operation goes out the way `transport` sends any operation: the same
 * base URL, path substitution, query string, body and body codec, credentials
 * mode and `AuthProvider`, plus `Accept: text/event-stream` and, when the
 * caller resumes, `Last-Event-ID`. A 401 before the first frame refreshes the
 * credential once and retries once, joining any refresh already in flight.
 * Nothing is retried after that: a stream is often a `POST`, and once a frame
 * was read the server has acted.
 *
 * A non-2xx fails with a `RequestStreamError` (or the generated client's own
 * `HTTPError`) carrying the status and the server's message. A 2xx that is not
 * `text/event-stream` fails too, rather than being parsed as one.
 *
 * Frames are yielded raw: `data` is a string. Aborting `request.signal` ends
 * the iteration without an error and releases the body, and so does leaving
 * the loop early. There is no automatic reconnect; resume by calling again
 * with the last `id` seen as `lastEventId`.
 */
export async function* streamRequest<E extends string = string>(
  transport: Transport,
  request: StreamRequest,
): AsyncGenerator<SSEFrame<E>, void, undefined> {
  const { meta, signal } = request;
  const operation = `${meta.method.toUpperCase()} ${meta.path}`;
  const headers: Record<string, string> = { ...request.headers, Accept: 'text/event-stream' };

  if (request.lastEventId !== undefined) headers['Last-Event-ID'] = request.lastEventId;

  let response: Response;

  const send = (client: RestClientLike, config: RestRequestConfig): Promise<Response> => {
    if (client.stream === undefined) {
      throw new Error(
        `[forge] ${operation}: the configured REST client cannot stream; ` +
          'regenerate it, or give the adapter a stream() method',
      );
    }

    // The response is a stream of frames, never one JSON document.
    const { responseCodec: _ignored, ...rest } = config;

    return client.stream(rest).then(async (answer) => {
      if (!answer.ok) throw await statusError(answer, operation);

      return answer;
    });
  };

  try {
    response = await dispatcher(transport).dispatch(
      { meta, args: request.args, headers, signal },
      send,
    );
  } catch (error) {
    if (signal?.aborted === true) return;

    throw error;
  }

  const type = response.headers.get('content-type') ?? '';

  if (type.split(';')[0]?.trim().toLowerCase() !== 'text/event-stream') {
    await response.body?.cancel().catch(() => {});

    throw new RequestStreamError(
      `${operation}: expected text/event-stream, got ${type === '' ? 'no content type' : type}`,
    );
  }

  if (response.body !== null) {
    yield* readSSE(response.body, signal) as AsyncGenerator<SSEFrame<E>>;
  }
}

function dispatcher(transport: Transport): DispatchingTransport {
  if (typeof (transport as Partial<DispatchingTransport>).dispatch !== 'function') {
    throw new Error('[forge] this transport cannot stream: use a RestTransport');
  }

  return transport as DispatchingTransport;
}

/**
 * The error for a non-2xx answer: JSON `message`, else JSON `error`, else the
 * body text, else the operation and status.
 */
async function statusError(response: Response, operation: string): Promise<RequestStreamError> {
  const text = await response.text().catch(() => '');
  let message = text;

  try {
    const parsed = JSON.parse(text) as { message?: unknown; error?: unknown } | null;
    const said = parsed?.message ?? parsed?.error;

    if (typeof said === 'string' && said !== '') message = said;
  } catch {
    // Not JSON: the text is the message.
  }

  return new RequestStreamError(message || `${operation}: ${response.status}`, response.status);
}

/** Per-call options a request stream binding accepts. */
export interface RequestStreamOptions {
  /** Stream through this cache's transport rather than the configured default. */
  readonly client?: QueryCache;
  readonly signal?: AbortSignal | undefined;
  /** Resume after this event id. */
  readonly lastEventId?: string | undefined;
  readonly headers?: Readonly<Record<string, string>> | undefined;
}

/** What `requestStream(ops.x)` produces. */
export interface RequestStreamBinding<E extends string = string> {
  (args?: TagContext, options?: RequestStreamOptions): AsyncIterable<SSEFrame<E>>;
  readonly kind: 'stream';
  readonly meta: OperationMeta;
}

/**
 * Bind one request stream to the configured client.
 *
 * Calling the binding sends the operation through the transport the cache was
 * configured with (`configureClient`), or through `options.client`'s, so a
 * stream carries the same credentials and refresh as every query. The cache
 * itself is not involved: frames are not entities, and nothing is stored.
 *
 * The transport is resolved when the binding is called, and one that cannot
 * stream is reported then, synchronously.
 */
export function requestStream<E extends string = string>(
  meta: OperationMeta,
): RequestStreamBinding<E> {
  const bind = (args?: TagContext, options?: RequestStreamOptions): AsyncIterable<SSEFrame<E>> =>
    streamRequest<E>(dispatcher((options?.client ?? getClient()).transport), {
      meta,
      args: args ?? {},
      headers: options?.headers,
      signal: options?.signal,
      lastEventId: options?.lastEventId,
    });

  return Object.assign(bind, { kind: 'stream', meta } as const);
}
