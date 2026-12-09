// Request streams: operations answered as server-sent events.
//
// SSEFrame, SSEParser and readSSE below are @forge-go/client-core's own
// (src/sse.ts), carried verbatim so this client streams without depending on
// that package, and reads a stream exactly the way the runtime does.

/**
 * One server-sent event, as a request stream yields it.
 *
 * `data` is raw: the lines the server sent, joined with `\n`, never
 * JSON-decoded. A stream's frames are not all JSON (a keepalive or a `done`
 * marker need not be), and the caller is the one who knows which are, so
 * decoding stays with the caller.
 *
 * `event` is absent when the frame named none, rather than defaulting to
 * `'message'`, so a caller can tell an unnamed frame from one named `message`.
 * `E` narrows it to the names a generated stream declares, while still
 * admitting any other string: a server may send an event its document never
 * listed, and the type should not claim otherwise.
 */
export interface SSEFrame<E extends string = string> {
  readonly event?: E | (string & {});
  readonly id?: string;
  readonly data: string;
  /** The server's requested reconnection delay, in milliseconds. */
  readonly retry?: number;
}

/**
 * An incremental `text/event-stream` parser, following the HTML standard's
 * event stream interpretation.
 *
 * Fed decoded text in whatever pieces the network delivers, it keeps an
 * incomplete line, and a `\r` whose `\n` has not arrived yet, until the next
 * piece completes them. A frame is dispatched on a blank line, and only when it
 * carried at least one `data` line. Whatever has not been dispatched when the
 * stream ends is simply never returned: an incomplete frame at EOF is
 * discarded.
 */
export class SSEParser {
  private line = '';
  /** The previous piece ended in `\r`, so a leading `\n` here ends nothing. */
  private cr = false;
  private data: string[] = [];
  private event: string | undefined;
  private id: string | undefined;
  private retry: number | undefined;

  /** Feed the next piece of decoded text. Returns the frames it completed. */
  push(text: string): SSEFrame[] {
    const frames: SSEFrame[] = [];
    let start = 0;

    if (this.cr && text.startsWith('\n')) start = 1;

    this.cr = false;

    for (let i = start; i < text.length; i++) {
      const char = text[i];

      if (char !== '\n' && char !== '\r') continue;

      this.take(this.line + text.slice(start, i), frames);
      this.line = '';

      if (char === '\r') {
        if (i + 1 === text.length) this.cr = true;
        else if (text[i + 1] === '\n') i++;
      }

      start = i + 1;
    }

    this.line += text.slice(start);

    return frames;
  }

  private take(line: string, frames: SSEFrame[]): void {
    if (line === '') {
      if (this.data.length > 0) {
        const frame: { event?: string; id?: string; data: string; retry?: number } = {
          data: this.data.join('\n'),
        };

        if (this.event !== undefined) frame.event = this.event;
        if (this.id !== undefined) frame.id = this.id;
        if (this.retry !== undefined) frame.retry = this.retry;

        frames.push(frame);
      }

      this.data = [];
      this.event = this.id = this.retry = undefined;

      return;
    }

    if (line.startsWith(':')) return;

    const colon = line.indexOf(':');
    const field = colon === -1 ? line : line.slice(0, colon);
    let value = colon === -1 ? '' : line.slice(colon + 1);

    if (value.startsWith(' ')) value = value.slice(1);

    if (field === 'data') this.data.push(value);
    else if (field === 'event') this.event = value === '' ? undefined : value;
    else if (field === 'id') {
      // The standard ignores an id carrying NULL, so a server cannot plant one
      // that a resuming request would then send back as a header.
      if (!value.includes('\0')) this.id = value;
    } else if (field === 'retry' && /^\d+$/.test(value)) this.retry = Number(value);
  }
}

/**
 * Read a response body as server-sent events.
 *
 * Bytes are decoded as UTF-8 in streaming mode, so a character split across two
 * network chunks arrives whole. Aborting `signal` cancels the body and ends the
 * iteration without an error: the caller asked for it to stop. Leaving the loop
 * early (`break`, `return`, a throw in its body) cancels the body too, so the
 * connection is released rather than left draining into nothing.
 */
export async function* readSSE(
  body: ReadableStream<Uint8Array>,
  signal?: AbortSignal,
): AsyncGenerator<SSEFrame, void, undefined> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  const parser = new SSEParser();
  const stop = (): void => {
    reader.cancel().catch(() => {});
  };

  signal?.addEventListener('abort', stop);

  const aborted = (): boolean => signal?.aborted === true;

  try {
    while (!aborted()) {
      const { done, value } = await reader.read();

      if (done) return;

      for (const frame of parser.push(decoder.decode(value, { stream: true }))) {
        yield frame;

        // The consumer may have aborted while it held this frame.
        if (aborted()) return;
      }
    }
  } catch (error) {
    if (!aborted()) throw error;
  } finally {
    signal?.removeEventListener('abort', stop);
    stop();
  }
}

/** Per-call options a request stream method accepts. */
export interface StreamOptions {
  readonly signal?: AbortSignal | undefined;
  /** Sent as `Last-Event-ID`, to resume after the last frame the caller saw. */
  readonly lastEventId?: string | undefined;
  /** Merged over the operation's own headers. */
  readonly headers?: Readonly<Record<string, string>> | undefined;
}

/**
 * Send a request stream with `open` and yield its frames.
 *
 * `open` resolves with the response once its headers are in, or throws the
 * error a non-2xx or a wrong content type became. Aborting `signal` before
 * then ends the iteration without an error, as aborting it later does.
 */
export async function* openSSE<E extends string = string>(
  open: () => Promise<Response>,
  signal?: AbortSignal,
): AsyncGenerator<SSEFrame<E>, void, undefined> {
  let response: Response;

  try {
    response = await open();
  } catch (error) {
    if (signal?.aborted === true) return;

    throw error;
  }

  if (response.body !== null) {
    yield* readSSE(response.body, signal) as AsyncGenerator<SSEFrame<E>, void, undefined>;
  }
}
