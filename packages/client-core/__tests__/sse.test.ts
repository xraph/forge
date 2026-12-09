import { describe, expect, it } from 'vitest';

import { readSSE, SSEParser } from '../src/sse';
import type { SSEFrame } from '../src/sse';

/** Feed every chunk to one parser and collect what it dispatched. */
function parse(...chunks: string[]): SSEFrame[] {
  const parser = new SSEParser();

  return chunks.flatMap((chunk) => parser.push(chunk));
}

/** A response body that hands out exactly these byte chunks, in order. */
function body(...chunks: (string | Uint8Array)[]): ReadableStream<Uint8Array> {
  const encoder = new TextEncoder();

  return new ReadableStream<Uint8Array>({
    start(controller) {
      for (const chunk of chunks) {
        controller.enqueue(typeof chunk === 'string' ? encoder.encode(chunk) : chunk);
      }

      controller.close();
    },
  });
}

async function collect(stream: AsyncIterable<SSEFrame>): Promise<SSEFrame[]> {
  const frames: SSEFrame[] = [];

  for await (const frame of stream) frames.push(frame);

  return frames;
}

describe('SSEParser', () => {
  it('reads one frame with its event name and raw data', () => {
    expect(parse('event: content_delta\ndata: {"type":"content_delta","content":"Hi"}\n\n')).toEqual([
      { event: 'content_delta', data: '{"type":"content_delta","content":"Hi"}' },
    ]);
  });

  it('leaves event absent when the frame named none', () => {
    const [frame] = parse('data: x\n\n');

    expect(frame).toEqual({ data: 'x' });
    expect(frame !== undefined && 'event' in frame).toBe(false);
  });

  it('accepts \\r\\n and bare \\r line endings', () => {
    expect(parse('event: a\r\ndata: 1\r\n\r\nevent: b\rdata: 2\r\r')).toEqual([
      { event: 'a', data: '1' },
      { event: 'b', data: '2' },
    ]);
  });

  it('joins several data lines with \\n', () => {
    expect(parse('data: one\ndata: two\ndata:\ndata: four\n\n')).toEqual([
      { data: 'one\ntwo\n\nfour' },
    ]);
  });

  it('strips exactly one leading space after the colon', () => {
    expect(parse('data:  two spaces\ndata:none\n\n')).toEqual([{ data: ' two spaces\nnone' }]);
  });

  it('ignores comment lines and unknown fields', () => {
    expect(parse(': keepalive\nfoo: bar\ndata: x\n: another\n\n')).toEqual([{ data: 'x' }]);
  });

  it('carries id and an integer retry', () => {
    expect(parse('id: 42\nretry: 1500\ndata: x\n\n')).toEqual([{ id: '42', retry: 1500, data: 'x' }]);
  });

  it('ignores a retry that is not an integer', () => {
    expect(parse('retry: 1.5\ndata: x\n\nretry: soon\ndata: y\n\n')).toEqual([
      { data: 'x' },
      { data: 'y' },
    ]);
  });

  it('dispatches only on a blank line, and only a frame that has data', () => {
    expect(parse('event: ping\n\nid: 7\n\ndata: x\n')).toEqual([]);
    expect(parse('event: ping\n\ndata: x\n\n')).toEqual([{ data: 'x' }]);
  });

  it('dispatches a data field with no value as an empty string', () => {
    expect(parse('data\n\n')).toEqual([{ data: '' }]);
  });

  it('keeps fields from leaking into the next frame', () => {
    expect(parse('event: a\nid: 1\ndata: x\n\ndata: y\n\n')).toEqual([
      { event: 'a', id: '1', data: 'x' },
      { data: 'y' },
    ]);
  });

  it('reassembles a line split across chunks', () => {
    expect(parse('eve', 'nt: content_d', 'elta\nda', 'ta: {"a":', '1}\n', '\n')).toEqual([
      { event: 'content_delta', data: '{"a":1}' },
    ]);
  });

  it('treats a \\r\\n split across chunks as one line ending', () => {
    expect(parse('data: x\r', '\n\r', '\n')).toEqual([{ data: 'x' }]);
  });
});

describe('readSSE', () => {
  it('decodes a multi-byte character split across chunks', async () => {
    const bytes = new TextEncoder().encode('data: héllo €\n\n');
    // Split inside the two-byte é and again inside the three-byte €.
    const e = bytes.indexOf(0xc3);
    const euro = bytes.indexOf(0xe2);

    const frames = await collect(
      readSSE(body(bytes.slice(0, e + 1), bytes.slice(e + 1, euro + 2), bytes.slice(euro + 2))),
    );

    expect(frames).toEqual([{ data: 'héllo €' }]);
  });

  it('discards an incomplete frame at end of stream', async () => {
    expect(await collect(readSSE(body('data: done\n\n', 'event: half\ndata: cut off\n')))).toEqual([
      { data: 'done' },
    ]);
  });

  it('ends iteration when the signal aborts, and releases the body', async () => {
    let cancelled = false;
    let push: ((text: string) => void) | undefined;
    const encoder = new TextEncoder();
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        push = (text) => controller.enqueue(encoder.encode(text));
      },
      cancel() {
        cancelled = true;
      },
    });
    const controller = new AbortController();
    const frames: SSEFrame[] = [];

    push?.('data: first\n\n');

    for await (const frame of readSSE(stream, controller.signal)) {
      frames.push(frame);
      controller.abort();
    }

    expect(frames).toEqual([{ data: 'first' }]);
    expect(cancelled).toBe(true);
  });

  it('releases the body when the consumer stops early', async () => {
    let cancelled = false;
    const encoder = new TextEncoder();
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(encoder.encode('data: a\n\ndata: b\n\n'));
      },
      cancel() {
        cancelled = true;
      },
    });

    for await (const frame of readSSE(stream)) {
      expect(frame).toEqual({ data: 'a' });
      break;
    }

    expect(cancelled).toBe(true);
  });
});
