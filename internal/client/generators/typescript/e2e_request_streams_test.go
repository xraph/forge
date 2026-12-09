package typescript

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xraph/forge/internal/client"
)

// agentChatSpec is TwinOS's agent chat as the IR arrives at the generator: a
// POST whose answer is server-sent events, with AsyncAPI describing the
// frames, and a resume POST only OpenAPI knows about. One ordinary GET keeps a
// REST surface beside them.
func agentChatSpec() *client.APISpec {
	str := &client.Schema{Type: "string"}
	idParam := client.Parameter{Name: "id", In: "path", Required: true, Schema: str}
	eventStream := map[int]*client.Response{200: {Description: "frames", Content: map[string]*client.MediaType{
		"text/event-stream": {Schema: str},
	}}}
	bearer := []client.SecurityRequirement{{SchemeName: "bearerAuth"}}
	object := func(required []string, props map[string]*client.Schema) *client.Schema {
		return &client.Schema{Type: "object", Required: required, Properties: props}
	}

	return &client.APISpec{
		Info:     client.APIInfo{Title: "TwinOS", Version: "1.0.0"},
		Security: []client.SecurityScheme{{Key: "bearerAuth", Type: "http", Scheme: "bearer"}},
		Endpoints: []client.Endpoint{
			{
				Method: "GET", Path: "/twinos/api/v1/agents/{id}", OperationID: "agentsGet",
				PathParams: []client.Parameter{idParam}, Security: bearer,
				Responses: map[int]*client.Response{200: {Content: map[string]*client.MediaType{
					"application/json": {Schema: &client.Schema{Ref: "#/components/schemas/Agent"}},
				}}},
			},
			{
				Method: "POST", Path: "/twinos/api/v1/agents/{id}/chat/stream", OperationID: "agentsChatStream",
				Stream: client.StreamSSE, PathParams: []client.Parameter{idParam}, Security: bearer,
				RequestBody: &client.RequestBody{Required: true, Content: map[string]*client.MediaType{
					"application/json": {Schema: &client.Schema{Ref: "#/components/schemas/ChatRequestBody"}},
				}},
				Responses: eventStream,
			},
			{
				Method: "POST", Path: "/twinos/api/v1/agents/{id}/runs/{runId}/resume", OperationID: "agentsRunsResume",
				Stream: client.StreamSSE, Security: bearer,
				PathParams: []client.Parameter{idParam, {Name: "runId", In: "path", Required: true, Schema: str}},
				RequestBody: &client.RequestBody{Content: map[string]*client.MediaType{
					"application/json": {Schema: &client.Schema{Ref: "#/components/schemas/ChatRequestBody"}},
				}},
				Responses: eventStream,
			},
		},
		SSEs: []client.SSEEndpoint{{
			ID: "agentChatStream", Path: "/twinos/api/v1/agents/{id}/chat/stream",
			EventSchemas: map[string]*client.Schema{
				"content_delta": {Ref: "#/components/schemas/ContentDelta"},
				"message_end":   {Ref: "#/components/schemas/MessageEnd"},
				"error":         object(nil, map[string]*client.Schema{"message": str}),
			},
		}},
		Schemas: map[string]*client.Schema{
			"Agent":           object([]string{"id"}, map[string]*client.Schema{"id": str}),
			"ChatRequestBody": object([]string{"message"}, map[string]*client.Schema{"message": str, "session_id": str}),
			"ContentDelta":    object([]string{"type", "content"}, map[string]*client.Schema{"type": str, "content": str}),
			"MessageEnd":      object([]string{"run_id"}, map[string]*client.Schema{"run_id": str}),
		},
	}
}

func TestRequestStreamIsGeneratedAsAStreamCall(t *testing.T) {
	out := generateWithWarnings(t, agentChatSpec(), true)
	files := out.Files

	rest := files["src/rest.ts"]
	for _, want := range []string{
		"import type { SSEFrame, StreamOptions } from './request-stream';",
		"export type AgentsChatStreamEvent = 'content_delta' | 'error' | 'message_end';",
		"export interface AgentsChatStreamEventPayloads {\n  content_delta: types.ContentDelta;\n  message_end: types.MessageEnd;\n}",
		"public readonly agentsChatStream = (id: string, body: types.ChatRequestBody, options?: StreamOptions): AsyncIterable<SSEFrame<AgentsChatStreamEvent>> => {",
		"let __path = `/twinos/api/v1/agents/${encodeURIComponent(String(id))}/chat/stream`;",
		"bodyCodec: CODECS[\"ChatRequestBody\"],",
		"return this.streamRequest<AgentsChatStreamEvent>(config, options);",
		// No AsyncAPI channel: no event union, any frame.
		"public readonly agentsRunsResume = (id: string, runId: string, body?: types.ChatRequestBody, options?: StreamOptions): AsyncIterable<SSEFrame> => {",
		"return this.streamRequest(config, options);",
	} {
		if !strings.Contains(rest, want) {
			t.Errorf("rest.ts lacks %q:\n%s", want, rest)
		}
	}

	if strings.Contains(rest, "agentsChatStream = async") || strings.Contains(rest, "AgentsRunsResumeEvent") {
		t.Errorf("rest.ts binds a request stream as a REST call, or invents events:\n%s", rest)
	}

	if !strings.Contains(files["src/client.ts"], "protected streamRequest<E extends string = string>(") {
		t.Errorf("client.ts has no streamRequest:\n%s", files["src/client.ts"])
	}

	if !strings.Contains(files["src/fetch.ts"], "  stream(config: RequestConfig): Promise<Response> {") {
		t.Errorf("fetch.ts has no stream method:\n%s", files["src/fetch.ts"])
	}

	ops := ClientManifestText(files)
	for _, want := range []string{
		"  readonly stream?: 'sse';",
		"  readonly events?: readonly string[];",
		"  'agentsChatStream': {\n    method: 'POST',\n    path: '/twinos/api/v1/agents/{id}/chat/stream',",
		"    stream: 'sse',\n    events: ['content_delta', 'error', 'message_end'],\n",
		"  'agentsRunsResume': {\n",
	} {
		if !strings.Contains(ops, want) {
			t.Errorf("ops.ts lacks %q:\n%s", want, ops)
		}
	}

	module := files["src/ops/agentsChatStream.ts"]
	if !strings.Contains(module, "export const op_agentsChatStream = {") || !strings.Contains(module, "  stream: 'sse',\n") {
		t.Errorf("the request stream has no operation module of its own:\n%s", module)
	}

	hooks := ClientHooksText(files)
	if !strings.Contains(hooks, "useAgentsGet") {
		t.Errorf("the ordinary GET lost its hook:\n%s", hooks)
	}

	if strings.Contains(strings.ToLower(hooks), "chatstream") || strings.Contains(strings.ToLower(hooks), "runsresume") {
		t.Errorf("hooks bind a request stream as a query or mutation:\n%s", hooks)
	}

	// An EventSource client cannot POST: the channel describing the chat's
	// frames is not bound as one.
	if all := joinFiles(files); strings.Contains(all, "AgentChatStreamSSEClient") {
		t.Error("the POST stream's AsyncAPI channel was generated as an EventSource client")
	}

	if !strings.Contains(files["src/index.ts"], "export * from './request-stream';") {
		t.Errorf("index.ts does not export the request stream runtime:\n%s", files["src/index.ts"])
	}

	// The parser is client-core's, word for word, so the generated client and
	// the runtime read a stream the same way.
	core, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packages", "client-core", "src", "sse.ts"))
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(files["src/request-stream.ts"], string(core)) {
		t.Errorf("src/request-stream.ts does not carry packages/client-core/src/sse.ts verbatim:\n%s",
			files["src/request-stream.ts"])
	}

	// Without hooks, because they import @forge-go/client-core, which the
	// type-check sandbox does not install.
	dir := t.TempDir()
	writeTree(t, dir, generateWithWarnings(t, agentChatSpec(), false).Files)

	if errs := typeCheck(t, dir); len(errs) > 0 {
		t.Errorf("%d type error(s):\n%s", len(errs), strings.Join(errs, "\n"))
	}
}

// A client with no request stream is generated exactly as before.
func TestNoRequestStreamLeavesTheClientAlone(t *testing.T) {
	spec := agentChatSpec()
	spec.Endpoints = spec.Endpoints[:1]
	spec.SSEs = nil

	files := generateWithWarnings(t, spec, true).Files

	if _, ok := files["src/request-stream.ts"]; ok {
		t.Error("src/request-stream.ts emitted for a client with no request stream")
	}

	for name, unwanted := range map[string]string{
		"src/fetch.ts":  "stream(config",
		"src/client.ts": "streamRequest",
		"src/rest.ts":   "request-stream",
		"src/ops.ts":    "stream?:",
		"src/index.ts":  "request-stream",
	} {
		if strings.Contains(files[name], unwanted) {
			t.Errorf("%s mentions %q:\n%s", name, unwanted, files[name])
		}
	}
}

// The generated call against a fake fetch: what goes on the wire, the frames
// that come back, every failure the contract names, and cancellation.
func TestRequestStreamRuntime(t *testing.T) {
	cfg := baseConfig()
	cfg.Hooks = false
	cfg.FieldNaming = client.NamingCamel

	gen := client.NewGenerator()
	if err := gen.Register(NewGenerator()); err != nil {
		t.Fatal(err)
	}

	out, err := gen.Generate(t.Context(), agentChatSpec(), cfg)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	writeTree(t, dir, out.Files)

	driver := `
import { RESTClient } from './rest';

const encoder = new TextEncoder();
let reply: () => Response = () => new Response('');
const seen: any[] = [];
let cancelled = false;

(globalThis as any).fetch = async (url: string, init: any) => {
  seen.push({ url, method: init.method, headers: init.headers, body: init.body });
  return reply();
};

function sse(chunks: (string | Uint8Array)[], open = false): Response {
  cancelled = false;
  const body = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(typeof chunk === 'string' ? encoder.encode(chunk) : chunk);
      if (!open) controller.close();
    },
    cancel() {
      cancelled = true;
    },
  });
  return new Response(body, { status: 200, headers: { 'content-type': 'text/event-stream; charset=utf-8' } });
}

async function failure(run: () => AsyncIterable<unknown>): Promise<unknown> {
  try {
    for await (const _ of run()) {
      // drain
    }
  } catch (error: any) {
    return { name: error.name, status: error.statusCode, message: error.message };
  }
  return 'no error';
}

async function main() {
  const client = new RESTClient({ baseURL: 'http://example.invalid', auth: { bearerToken: 't0' } });
  const out: Record<string, unknown> = {};

  const euro = encoder.encode('event: content_delta\ndata: {"type":"content_delta","content":"€"}\n\n');
  const split = euro.indexOf(0xe2) + 1;
  reply = () => sse([
    'event: content_delta\ndata: {"type":"content_delta","con',
    'tent":"Hi"}\n\n',
    euro.slice(0, split),
    euro.slice(split),
    'event: done\r\ndata: {"run_id":"r1","session_id":"s1"}\r\n\r\n',
    'data: cut off',
  ]);
  const frames: unknown[] = [];
  for await (const frame of client.agentsChatStream('agent/1', { message: 'hi', sessionId: 's1' }, { lastEventId: '7' })) {
    frames.push(frame);
  }
  out.frames = frames;
  out.request = seen[0];

  reply = () => new Response('{"message":"agent is busy","error":"busy"}', { status: 409, headers: { 'content-type': 'application/json' } });
  out.jsonMessage = await failure(() => client.agentsChatStream('a', { message: 'x' }));

  reply = () => new Response('{"error":"no such agent"}', { status: 404, headers: { 'content-type': 'application/json' } });
  out.jsonError = await failure(() => client.agentsChatStream('a', { message: 'x' }));

  reply = () => new Response('upstream exploded', { status: 502, headers: { 'content-type': 'text/plain' } });
  out.text = await failure(() => client.agentsChatStream('a', { message: 'x' }));

  reply = () => new Response('', { status: 503 });
  out.empty = await failure(() => client.agentsChatStream('a', { message: 'x' }));

  reply = () => new Response('{"ok":true}', { status: 200, headers: { 'content-type': 'application/json' } });
  out.contentType = await failure(() => client.agentsChatStream('a', { message: 'x' }));
  out.attempts = seen.length;

  const controller = new AbortController();
  reply = () => sse(['data: first\n\n'], true);
  const kept: unknown[] = [];
  for await (const frame of client.agentsRunsResume('a', 'r1', undefined, { signal: controller.signal })) {
    kept.push(frame);
    controller.abort();
  }
  out.aborted = { frames: kept, cancelled };

  console.log(JSON.stringify(out));
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
`
	if err := os.WriteFile(filepath.Join(dir, "src", "__driver.ts"), []byte(driver), 0o600); err != nil {
		t.Fatal(err)
	}

	var got struct {
		Frames  []map[string]any `json:"frames"`
		Request struct {
			URL     string            `json:"url"`
			Method  string            `json:"method"`
			Headers map[string]string `json:"headers"`
			Body    string            `json:"body"`
		} `json:"request"`
		JSONMessage map[string]any `json:"jsonMessage"`
		JSONError   map[string]any `json:"jsonError"`
		Text        map[string]any `json:"text"`
		Empty       map[string]any `json:"empty"`
		ContentType map[string]any `json:"contentType"`
		Attempts    int            `json:"attempts"`
		Aborted     struct {
			Frames    []map[string]any `json:"frames"`
			Cancelled bool             `json:"cancelled"`
		} `json:"aborted"`
	}

	stdout := runNodeDriver(t, dir, "src/__driver.ts")
	if err := json.Unmarshal([]byte(strings.TrimSpace(stdout)), &got); err != nil {
		t.Fatalf("driver output is not JSON: %v\n%s", err, stdout)
	}

	wantFrames := []map[string]any{
		{"event": "content_delta", "data": `{"type":"content_delta","content":"Hi"}`},
		{"event": "content_delta", "data": `{"type":"content_delta","content":"€"}`},
		{"event": "done", "data": `{"run_id":"r1","session_id":"s1"}`},
	}
	if gotJSON, wantJSON := mustJSON(t, got.Frames), mustJSON(t, wantFrames); gotJSON != wantJSON {
		t.Errorf("frames = %s, want %s", gotJSON, wantJSON)
	}

	req := got.Request
	if req.Method != http.MethodPost || req.URL != "http://example.invalid/twinos/api/v1/agents/agent%2F1/chat/stream" {
		t.Errorf("request = %s %s", req.Method, req.URL)
	}

	if req.Headers["Accept"] != "text/event-stream" || req.Headers["Last-Event-ID"] != "7" ||
		req.Headers["Authorization"] != "Bearer t0" || req.Headers["Content-Type"] != "application/json" {
		t.Errorf("headers = %v", req.Headers)
	}

	// The body goes through the codec, as a REST call's does.
	if req.Body != `{"message":"hi","session_id":"s1"}` {
		t.Errorf("body = %s, want the wire (snake_case) shape", req.Body)
	}

	for name, c := range map[string]struct {
		got     map[string]any
		status  float64
		message string
	}{
		"json message": {got.JSONMessage, 409, "agent is busy"},
		"json error":   {got.JSONError, 404, "no such agent"},
		"body text":    {got.Text, 502, "upstream exploded"},
		"fallback":     {got.Empty, 503, "POST /twinos/api/v1/agents/a/chat/stream: 503"},
	} {
		if c.got["status"] != c.status || c.got["message"] != c.message {
			t.Errorf("%s: error = %v, want status %v and message %q", name, c.got, c.status, c.message)
		}
	}

	if got.ContentType["message"] != "POST /twinos/api/v1/agents/a/chat/stream: expected text/event-stream, got application/json" {
		t.Errorf("wrong content type: error = %v", got.ContentType)
	}

	// One request per call: a stream is never retried, not even a 502 or 503.
	if got.Attempts != 6 {
		t.Errorf("fetch called %d times for 6 calls", got.Attempts)
	}

	if len(got.Aborted.Frames) != 1 || !got.Aborted.Cancelled {
		t.Errorf("abort: frames = %v, body cancelled = %v; want one frame and a released body",
			got.Aborted.Frames, got.Aborted.Cancelled)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()

	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}
