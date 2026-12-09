package golang_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/xraph/forge/internal/client"
	"github.com/xraph/forge/internal/client/generators/golang"
)

const agentsChatStreamPath = "/twinos/api/v1/agents/{id}/chat/stream"

// specWithRequestStreams is the agent chat stream as the router describes it:
// a POST that OpenAPI marks as answering text/event-stream, plus the AsyncAPI
// SSE channel at the same path that carries its event schemas. It also has a
// GET log tail (a request stream because its path has parameters and no
// channel describes it) and a PUT with an optional inline body, and runs the
// spec through SeparateStreamEndpoints the way client.Generator does.
func specWithRequestStreams() *client.APISpec {
	str := &client.Schema{Type: "string"}
	bearer := []client.SecurityRequirement{{SchemeName: "bearerAuth"}}

	spec := &client.APISpec{
		Info:     client.APIInfo{Title: "Agents API", Version: "1.0.0"},
		Security: []client.SecurityScheme{{Key: "bearerAuth", Type: "http", Scheme: "bearer"}},
		Schemas: map[string]*client.Schema{
			"ChatRequestBody": {
				Type:       "object",
				Properties: map[string]*client.Schema{"message": str, "session_id": str},
				Required:   []string{"message"},
			},
			"ContentDelta": {
				Type:       "object",
				Properties: map[string]*client.Schema{"type": str, "content": str},
			},
			"MessageEnd": {
				Type:       "object",
				Properties: map[string]*client.Schema{"type": str},
			},
		},
		Endpoints: []client.Endpoint{
			{ID: "listAgents", OperationID: "listAgents", Method: "GET", Path: "/twinos/api/v1/agents", Security: bearer},
			{
				ID:          "agentsChatStream",
				OperationID: "agentsChatStream",
				Method:      "POST",
				Path:        agentsChatStreamPath,
				Summary:     "Chat with an agent",
				PathParams:  []client.Parameter{{Name: "id", In: "path", Required: true, Schema: str}},
				QueryParams: []client.Parameter{{Name: "mode", In: "query", Schema: str}},
				RequestBody: &client.RequestBody{
					Required: true,
					Content: map[string]*client.MediaType{
						"application/json": {Schema: &client.Schema{Ref: "#/components/schemas/ChatRequestBody"}},
					},
				},
				Security: bearer,
				Stream:   client.StreamSSE,
			},
			{
				ID:          "instanceLogs",
				OperationID: "instanceLogs",
				Method:      "GET",
				Path:        "/instances/{instance_id}/logs",
				PathParams:  []client.Parameter{{Name: "instance_id", In: "path", Required: true, Schema: str}},
				Security:    bearer,
				Stream:      client.StreamSSE,
			},
			{
				ID:          "watchJob",
				OperationID: "watchJob",
				Method:      "PUT",
				Path:        "/jobs/{id}/watch",
				PathParams:  []client.Parameter{{Name: "id", In: "path", Required: true, Schema: str}},
				RequestBody: &client.RequestBody{
					Content: map[string]*client.MediaType{
						"application/json": {Schema: &client.Schema{
							Type:       "object",
							Properties: map[string]*client.Schema{"filter": str},
						}},
					},
				},
				Stream: client.StreamSSE,
			},
		},
		SSEs: []client.SSEEndpoint{{
			ID:   "agentsChat",
			Path: agentsChatStreamPath,
			EventSchemas: map[string]*client.Schema{
				"content_delta": {Ref: "#/components/schemas/ContentDelta"},
				"message_end":   {Ref: "#/components/schemas/MessageEnd"},
				"done":          {Type: "object"},
			},
		}},
	}

	spec.SeparateStreamEndpoints()

	return spec
}

func requestStreamConfig() client.GeneratorConfig {
	return client.GeneratorConfig{
		Language:    "go",
		PackageName: "agentsclient",
		APIName:     "AgentsClient",
		BaseURL:     "https://api.example.com",
		Version:     "1.0.0",
		IncludeAuth: true,
		Features:    client.Features{Timeout: true},
	}
}

func TestGoGeneratorEmitsRequestStreams(t *testing.T) {
	spec := specWithRequestStreams()
	if len(spec.RequestStreams) != 3 {
		t.Fatalf("fixture should carry three request streams, got %d", len(spec.RequestStreams))
	}

	result, err := golang.NewGenerator().Generate(context.Background(), spec, requestStreamConfig())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	src, ok := result.Files["request_streams.go"]
	if !ok {
		t.Fatalf("request_streams.go not emitted; files: %v", keysOf(result.Files))
	}

	for _, want := range []string{
		"func (c *Client) AgentsChatStream(ctx context.Context, id string, mode *string, req ChatRequestBody, opts ...StreamOption) iter.Seq2[StreamFrame, error]",
		"func (c *Client) InstanceLogs(ctx context.Context, instanceId string, opts ...StreamOption) iter.Seq2[StreamFrame, error]",
		"func (c *Client) WatchJob(ctx context.Context, id string, req *WatchJobRequest, opts ...StreamOption) iter.Seq2[StreamFrame, error]",
		"type StreamFrame struct",
		"func WithLastEventID(id string) StreamOption",
		"func DecodeStreamFrame[T any](frame StreamFrame) (T, error)",
		`AgentsChatStreamEventContentDelta = "content_delta"`,
		`AgentsChatStreamEventMessageEnd = "message_end"`,
		`AgentsChatStreamEventDone = "done"`,
		"type AgentsChatStreamContentDeltaPayload = ContentDelta",
		"type AgentsChatStreamMessageEndPayload = MessageEnd",
	} {
		if !strings.Contains(squashSpaces(src), squashSpaces(want)) {
			t.Errorf("request_streams.go is missing %q", want)
		}
	}

	// "done" has an inline schema, so it has no named payload type to point at.
	if strings.Contains(src, "AgentsChatStreamDonePayload") {
		t.Error("an inline event schema should not get a payload alias")
	}

	// The optional inline body still needs its type declared.
	if !strings.Contains(result.Files["types.go"], "type WatchJobRequest struct") {
		t.Error("types.go does not declare the request stream's inline body type")
	}

	// A request stream is neither a REST call nor an EventSource channel.
	rest := result.Files["rest.go"]
	if !strings.Contains(rest, "func (c *Client) ListAgents(") {
		t.Error("rest.go lost the ordinary REST method")
	}

	for _, name := range []string{"AgentsChatStream", "InstanceLogs", "WatchJob"} {
		if strings.Contains(rest, name) {
			t.Errorf("rest.go binds request stream %s as a REST call", name)
		}
	}

	if sse, ok := result.Files["sse.go"]; ok && strings.Contains(sse, "AgentsChat") {
		t.Error("sse.go binds the POST stream's channel as an EventSource client")
	}
}

// TestGoGeneratorRequestStreamsOnlyIsSelfContained covers a spec whose only
// operation is a request stream: there is no rest.go to borrow helpers or
// imports from, and auth is off so the client carries no auth field.
func TestGoGeneratorRequestStreamsOnlyIsSelfContained(t *testing.T) {
	spec := &client.APISpec{
		Info: client.APIInfo{Title: "Logs API", Version: "1.0.0"},
		RequestStreams: []client.RequestStream{{
			Endpoint: client.Endpoint{
				ID: "tail", OperationID: "tail", Method: "GET", Path: "/logs/{name}",
				PathParams: []client.Parameter{{Name: "name", In: "path", Required: true, Schema: &client.Schema{Type: "string"}}},
				Stream:     client.StreamSSE,
			},
			EventSchemas: map[string]*client.Schema{},
		}},
	}

	config := client.GeneratorConfig{PackageName: "logsclient", APIName: "LogsClient", BaseURL: "https://logs.example.com"}

	result, err := golang.NewGenerator().Generate(context.Background(), spec, config)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	if _, ok := result.Files["rest.go"]; ok {
		t.Error("rest.go emitted for a spec with no REST operations")
	}

	if !strings.Contains(result.Files["request_streams.go"], "func (c *Client) Tail(ctx context.Context, name string, opts ...StreamOption)") {
		t.Errorf("request_streams.go does not declare Tail:\n%s", result.Files["request_streams.go"])
	}

	runGeneratedModuleTests(t, result.Files, "logsclient", `package logsclient
import "testing"
func TestBuilds(t *testing.T) { _ = NewClient().Tail }
`)
}

// TestGoGeneratorRequestStreamEdgeShapes compiles the shapes the agent chat
// fixture does not reach: a stream with no parameters at all (so nothing in
// the file uses net/url) and one whose query parameter is called opts.
func TestGoGeneratorRequestStreamEdgeShapes(t *testing.T) {
	str := &client.Schema{Type: "string"}

	cases := []struct {
		name, want, use string
		ep              client.Endpoint
	}{
		{
			name: "no parameters",
			ep:   client.Endpoint{OperationID: "follow", Method: "POST", Path: "/follow"},
			want: "func (c *Client) Follow(ctx context.Context, opts ...StreamOption)",
			use:  "_ = NewClient().Follow",
		},
		{
			name: "query parameter named opts",
			ep: client.Endpoint{
				OperationID: "search", Method: "POST", Path: "/search",
				QueryParams: []client.Parameter{{Name: "opts", In: "query", Required: true, Schema: str}},
			},
			want: "func (c *Client) Search(ctx context.Context, opts string, streamOpts ...StreamOption)",
			use:  "_ = NewClient().Search",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.ep.Stream = client.StreamSSE
			spec := &client.APISpec{
				Info:           client.APIInfo{Title: "Edge API", Version: "1.0.0"},
				RequestStreams: []client.RequestStream{{Endpoint: tc.ep, EventSchemas: map[string]*client.Schema{}}},
			}

			result, err := golang.NewGenerator().Generate(context.Background(), spec,
				client.GeneratorConfig{PackageName: "edgeclient", BaseURL: "https://edge.example.com"})
			if err != nil {
				t.Fatalf("Generate: %v", err)
			}

			if !strings.Contains(result.Files["request_streams.go"], tc.want) {
				t.Fatalf("request_streams.go does not contain %q:\n%s", tc.want, result.Files["request_streams.go"])
			}

			runGeneratedModuleTests(t, result.Files, "edgeclient",
				"package edgeclient\nimport \"testing\"\nfunc TestBuilds(t *testing.T) { "+tc.use+" }\n")
		})
	}
}

// TestGoGeneratorWarnsOnCollidingEventNames: two event names that map to
// the same Go name would declare one constant twice.
func TestGoGeneratorWarnsOnCollidingEventNames(t *testing.T) {
	spec := &client.APISpec{
		Info: client.APIInfo{Title: "Events API", Version: "1.0.0"},
		RequestStreams: []client.RequestStream{{
			Endpoint: client.Endpoint{OperationID: "run", Method: "POST", Path: "/run", Stream: client.StreamSSE},
			EventSchemas: map[string]*client.Schema{
				"step-done": nil,
				"step_done": nil,
			},
		}},
	}

	result, err := golang.NewGenerator().Generate(context.Background(), spec,
		client.GeneratorConfig{PackageName: "eventsclient", BaseURL: "https://events.example.com"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	if strings.Count(result.Files["request_streams.go"], "RunEventStepDone") != 1 {
		t.Errorf("want one RunEventStepDone constant:\n%s", result.Files["request_streams.go"])
	}

	if !slices.ContainsFunc(result.Warnings, func(w string) bool { return strings.Contains(w, "step_done") }) {
		t.Errorf("no warning for the dropped event constant: %v", result.Warnings)
	}
}

// TestGeneratedRequestStreamRuntime compiles the generated client and runs it
// against an httptest server that streams SSE.
func TestGeneratedRequestStreamRuntime(t *testing.T) {
	result, err := golang.NewGenerator().Generate(context.Background(), specWithRequestStreams(), requestStreamConfig())
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	runGeneratedModuleTests(t, result.Files, "agentsclient", requestStreamRuntimeTests)
}

// runGeneratedModuleTests writes the generated package and one test file into
// a throwaway module and runs `go test` there.
func runGeneratedModuleTests(t *testing.T, files map[string]string, pkg, testSource string) {
	t.Helper()

	if testing.Short() {
		t.Skip("skipping generated module test under -short")
	}

	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skipf("no go toolchain on PATH: %v", err)
	}

	dir := t.TempDir()

	for name, src := range files {
		if !strings.HasSuffix(name, ".go") {
			continue
		}

		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	mod := "module example.test/" + pkg + "\n\ngo 1.24.0\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "generated_runtime_test.go"), []byte(testSource), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), goBin, "test", "-count=1", "./...")
	cmd.Dir = dir

	cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOFLAGS=")

	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated client tests failed: %v\n%s", err, out)
	}
}

// squashSpaces collapses runs of blanks, so gofmt's alignment of a const
// block does not decide whether a declaration matches.
func squashSpaces(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '\t' }), " ")
}

func keysOf(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	return keys
}

const requestStreamRuntimeTests = `package agentsclient

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestClient(t *testing.T, h http.HandlerFunc, opts ...ClientOption) *Client {
	t.Helper()
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	c, err := NewClientChecked(append([]ClientOption{WithBaseURL(server.URL), WithAuth(AuthConfig{BearerAuth: "tok"})}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func collect(t *testing.T, seq func(func(StreamFrame, error) bool)) ([]StreamFrame, error) {
	t.Helper()
	var frames []StreamFrame
	for frame, err := range seq {
		if err != nil {
			return frames, err
		}
		frames = append(frames, frame)
	}
	return frames, nil
}

type seenRequest struct {
	r    *http.Request
	body []byte
}

func record(ch chan seenRequest, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	ch <- seenRequest{r: r, body: body}
}

func TestRequestShapeAndFrames(t *testing.T) {
	seen := make(chan seenRequest, 1)
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		record(seen, r)
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		io.WriteString(w, "event: content_delta\ndata: {\"type\":\"content_delta\",\"content\":\"Hi\"}\n\n")
		io.WriteString(w, ": a comment\n\n")
		io.WriteString(w, "event: no_data\nid: skipped\n\n")
		io.WriteString(w, "data: line one\r\ndata:line two\r\nid: 7\r\nretry: 1500\r\n\r\n")
		io.WriteString(w, "event: cr\rdata: x\r\r")
		io.WriteString(w, "data\n\n")
		io.WriteString(w, "retry: soon\ndata: bad retry\nunknown: field\n\n")
		io.WriteString(w, "event: done\ndata: {\"run_id\":\"r1\",\"session_id\":\"s1\"}\n\n")
		io.WriteString(w, "event: partial\ndata: never dispatched\n")
	})

	mode := "fast"
	frames, err := collect(t, c.AgentsChatStream(context.Background(), "a/b c", &mode, ChatRequestBody{Message: "hello"}, WithLastEventID("41")))
	if err != nil {
		t.Fatal(err)
	}

	s := <-seen
	got, body := s.r, s.body
	if got.Method != "POST" {
		t.Errorf("method %s", got.Method)
	}
	if got.URL.EscapedPath() != "/twinos/api/v1/agents/a%2Fb%20c/chat/stream" {
		t.Errorf("path %s", got.URL.EscapedPath())
	}
	if got.URL.Query().Get("mode") != "fast" {
		t.Errorf("query %s", got.URL.RawQuery)
	}
	if got.Header.Get("Accept") != "text/event-stream" {
		t.Errorf("accept %q", got.Header.Get("Accept"))
	}
	if got.Header.Get("Last-Event-ID") != "41" {
		t.Errorf("last event id %q", got.Header.Get("Last-Event-ID"))
	}
	if got.Header.Get("Authorization") != "Bearer tok" {
		t.Errorf("authorization %q", got.Header.Get("Authorization"))
	}
	if got.Header.Get("Content-Type") != "application/json" {
		t.Errorf("content type %q", got.Header.Get("Content-Type"))
	}
	var sent map[string]any
	if err := json.Unmarshal(body, &sent); err != nil || sent["message"] != "hello" {
		t.Errorf("body %s (%v)", body, err)
	}

	want := []StreamFrame{
		{Event: "content_delta", Data: "{\"type\":\"content_delta\",\"content\":\"Hi\"}"},
		{Data: "line one\nline two", ID: "7", Retry: 1500},
		{Event: "cr", Data: "x"},
		{Data: ""},
		{Data: "bad retry"},
		{Event: "done", Data: "{\"run_id\":\"r1\",\"session_id\":\"s1\"}"},
	}
	if len(frames) != len(want) {
		t.Fatalf("got %d frames %+v, want %d", len(frames), frames, len(want))
	}
	for i := range want {
		if frames[i] != want[i] {
			t.Errorf("frame %d = %+v, want %+v", i, frames[i], want[i])
		}
	}

	if frames[0].Event != AgentsChatStreamEventContentDelta {
		t.Error("event constant does not match the wire name")
	}
	delta, err := DecodeStreamFrame[AgentsChatStreamContentDeltaPayload](frames[0])
	if err != nil || delta.Content != "Hi" {
		t.Errorf("decode content_delta: %+v %v", delta, err)
	}
}

func TestOptionalBodyAndNoLastEventID(t *testing.T) {
	seen := make(chan seenRequest, 1)
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		record(seen, r)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: ok\n\n")
	})
	frames, err := collect(t, c.WatchJob(context.Background(), "j1", nil))
	if err != nil || len(frames) != 1 {
		t.Fatal(frames, err)
	}
	s := <-seen
	got, body := s.r, s.body
	if got.Method != "PUT" || len(body) != 0 || got.Header.Get("Content-Type") != "" || got.Header.Get("Last-Event-ID") != "" {
		t.Errorf("method=%s body=%q ct=%q leid=%q", got.Method, body, got.Header.Get("Content-Type"), got.Header.Get("Last-Event-ID"))
	}
	frames, err = collect(t, c.WatchJob(context.Background(), "j1", &WatchJobRequest{Filter: "errors"}))
	s = <-seen
	if err != nil || len(frames) != 1 || !strings.Contains(string(s.body), "errors") || s.r.Header.Get("Content-Type") != "application/json" {
		t.Fatal(frames, err, string(s.body))
	}
}

func TestErrorStatuses(t *testing.T) {
	cases := []struct {
		name, ct, body, want string
		status               int
	}{
		{"json message", "application/json", "{\"message\":\"token expired\",\"error\":\"ignored\"}", "token expired", 401},
		{"json error", "application/json", "{\"error\":\"boom\"}", "boom", 500},
		{"text", "text/plain", "plain failure\n", "plain failure", 503},
		{"empty", "", "", "POST /twinos/api/v1/agents/x/chat/stream: 502", 502},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if tc.ct != "" {
					w.Header().Set("Content-Type", tc.ct)
				}
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}, WithServiceConfig("api", staticConfig{"services.api.retry.attempts": "3"}), WithRetryMethods("POST"))
			frames, err := collect(t, c.AgentsChatStream(context.Background(), "x", nil, ChatRequestBody{Message: "m"}))
			if len(frames) != 0 {
				t.Fatalf("frames on an error response: %+v", frames)
			}
			var apiErr *APIError
			if !errors.As(err, &apiErr) || !IsAPIError(err) {
				t.Fatalf("want *APIError, got %T %v", err, err)
			}
			if apiErr.StatusCode != tc.status || apiErr.Message != tc.want {
				t.Errorf("status %d message %q", apiErr.StatusCode, apiErr.Message)
			}
			if tc.status == 401 && !IsClientError(err) {
				t.Error("401 is not a client error")
			}
			if tc.status >= 500 && !IsServerError(err) {
				t.Error("5xx is not a server error")
			}
			if calls.Load() != 1 {
				t.Errorf("a stream was sent %d times; it must never be retried", calls.Load())
			}
		})
	}
}

type staticConfig map[string]string

func (s staticConfig) GetString(key string, defaults ...string) string {
	if v, ok := s[key]; ok {
		return v
	}
	if len(defaults) > 0 {
		return defaults[0]
	}
	return ""
}

func TestWrongContentType(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, "{\"ok\":true}")
	})
	frames, err := collect(t, c.InstanceLogs(context.Background(), "i1"))
	if err == nil || len(frames) != 0 || !strings.Contains(err.Error(), "text/event-stream") || IsAPIError(err) {
		t.Fatalf("frames=%v err=%v", frames, err)
	}
}

func TestCancellationEndsTheStream(t *testing.T) {
	gone := make(chan struct{})
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: first\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(gone)
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var frames []StreamFrame
	var last error
	for frame, err := range c.InstanceLogs(ctx, "i1") {
		if err != nil {
			last = err
			break
		}
		frames = append(frames, frame)
		cancel()
	}
	if len(frames) != 1 || !errors.Is(last, context.Canceled) {
		t.Fatalf("frames=%v err=%v", frames, last)
	}
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("the request was not aborted")
	}
}

func TestBreakReleasesTheBody(t *testing.T) {
	gone := make(chan struct{})
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: first\n\ndata: second\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
		close(gone)
	})
	for frame, err := range c.InstanceLogs(context.Background(), "i1") {
		if err != nil || frame.Data != "first" {
			t.Fatal(frame, err)
		}
		break
	}
	select {
	case <-gone:
	case <-time.After(5 * time.Second):
		t.Fatal("breaking out of the loop left the response open")
	}
}

func TestClientTimeoutBoundsHeadersNotTheStream(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for i := 0; i < 4; i++ {
			io.WriteString(w, "data: tick\n\n")
			w.(http.Flusher).Flush()
			time.Sleep(150 * time.Millisecond)
		}
	}, WithTimeout(250*time.Millisecond))
	frames, err := collect(t, c.InstanceLogs(context.Background(), "i1"))
	if err != nil || len(frames) != 4 {
		t.Fatalf("a stream longer than the client timeout was cut: %d frames, %v", len(frames), err)
	}

	slow := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-r.Context().Done():
		}
	}, WithTimeout(100*time.Millisecond))
	start := time.Now()
	_, err = collect(t, slow.InstanceLogs(context.Background(), "i1"))
	if err == nil || time.Since(start) > time.Second {
		t.Fatalf("a server that never answers was not timed out: %v after %s", err, time.Since(start))
	}
}

func TestRangingTwiceSendsTwice(t *testing.T) {
	var calls atomic.Int32
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: x\n\n")
	})
	seq := c.InstanceLogs(context.Background(), "i1")
	collect(t, seq)
	collect(t, seq)
	if calls.Load() != 2 {
		t.Fatalf("calls %d", calls.Load())
	}
}

func TestConfigurationErrorSurfaces(t *testing.T) {
	c := NewClient(WithBaseURL("not a url"))
	_, err := collect(t, c.InstanceLogs(context.Background(), "i1"))
	if err == nil {
		t.Fatal("a misconfigured client opened a stream")
	}
}
`
