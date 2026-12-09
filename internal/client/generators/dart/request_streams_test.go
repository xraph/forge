package dart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xraph/forge/internal/client"
)

// agentSpec is the TwinOS agent chat: a POST that sends a message and streams
// the reply as server-sent events, beside one ordinary REST call.
func agentSpec() *client.APISpec {
	bearer := []client.SecurityRequirement{{SchemeName: "bearerAuth"}}

	return &client.APISpec{
		Info: client.APIInfo{Title: "Agents API", Version: "1"},
		Schemas: map[string]*client.Schema{
			"ChatRequestBody": {
				Type: "object", Required: []string{"message"},
				Properties: map[string]*client.Schema{
					"message":    {Type: "string"},
					"session_id": {Type: "string"},
				},
			},
			"ContentDelta": {
				Type: "object", Required: []string{"type", "content"},
				Properties: map[string]*client.Schema{"type": {Type: "string"}, "content": {Type: "string"}},
			},
			"MessageEnd": {
				Type: "object", Required: []string{"type"},
				Properties: map[string]*client.Schema{"type": {Type: "string"}, "stop_reason": {Type: "string"}},
			},
			"Agent": {
				Type: "object", Required: []string{"id"},
				Properties: map[string]*client.Schema{"id": {Type: "string"}},
			},
		},
		Security: []client.SecurityScheme{{Key: "bearerAuth", Type: "http", Scheme: "bearer"}},
		Endpoints: []client.Endpoint{{
			Method: "GET", Path: "/twinos/api/v1/agents/{id}", OperationID: "agentsGet",
			PathParams: []client.Parameter{{Name: "id", In: "path", Required: true, Schema: &client.Schema{Type: "string"}}},
			Security:   bearer,
			Responses:  map[int]*client.Response{200: {Content: jsonContent(ref("Agent"))}},
		}},
		RequestStreams: []client.RequestStream{{
			Endpoint: client.Endpoint{
				Method: "POST", Path: "/twinos/api/v1/agents/{id}/chat/stream", OperationID: "agentsChatStream",
				Summary:    "Chat with an agent",
				PathParams: []client.Parameter{{Name: "id", In: "path", Required: true, Schema: &client.Schema{Type: "string"}}},
				QueryParams: []client.Parameter{
					{Name: "mode", In: "query", Schema: &client.Schema{Type: "string"}},
				},
				RequestBody: &client.RequestBody{Required: true, Content: jsonContent(ref("ChatRequestBody"))},
				Security:    bearer,
				Stream:      client.StreamSSE,
			},
			EventSchemas: map[string]*client.Schema{
				"content_delta": ref("ContentDelta"),
				"message_end":   ref("MessageEnd"),
				// An inline schema names no type, so it gets a constant and
				// no payload decoder.
				"values": {Type: "object"},
			},
		}, {
			// A GET log tail with a path parameter and nothing describing
			// its events.
			Endpoint: client.Endpoint{
				Method: "GET", Path: "/instances/{id}/logs", OperationID: "instances.logs",
				PathParams: []client.Parameter{{Name: "id", In: "path", Required: true, Schema: &client.Schema{Type: "string"}}},
				Stream:     client.StreamSSE,
			},
			EventSchemas: map[string]*client.Schema{},
		}, {
			// A POST with no arguments at all.
			Endpoint: client.Endpoint{
				Method: "POST", Path: "/events/replay", OperationID: "eventsReplay",
				Stream: client.StreamSSE,
			},
			EventSchemas: map[string]*client.Schema{},
		}},
	}
}

func requestStreamsFixture() gateFixture {
	cfg := baseConfig()
	cfg.PackageName = "agents_client"

	return gateFixture{Name: "request-streams", Spec: agentSpec(), Config: cfg}
}

func TestRequestStreamsAreTypedStreamingCalls(t *testing.T) {
	out := generate(t, requestStreamsFixture())
	streams := file(t, out, "lib/src/request_streams.dart")

	assertContains(t, "request_streams.dart", streams,
		"import 'package:forge_client/forge_client.dart'\n    show OperationArgs, OperationMeta, RequestStreamTransport, SseFrame, TagContext, TransportRequest;",
		"import 'dart:convert';",
		"import 'codecs/chat_request_body_codec.dart';",
		"import 'codecs/content_delta_codec.dart';",
		"import 'models/content_delta.dart';",
		"final class RequestStreamClient {",
		"const RequestStreamClient(this.transport);",
		"final RequestStreamTransport transport;",
		// Named from the operation id, as the REST methods are.
		"/// `POST /twinos/api/v1/agents/{id}/chat/stream`: Chat with an agent",
		"Stream<SseFrame> agentsChatStream(\n    AgentsChatStreamArgs args, {\n    String? lastEventId,\n    Future<void>? cancel,\n  }) => transport.stream(",
		"TransportRequest(meta: _opAgentsChatStream, args: args.toTagContext(), cancel: cancel),",
		"lastEventId: lastEventId,",
		// A dotted id is one flat method, and a stream with path parameters
		// takes them through its Args.
		"Stream<SseFrame> instancesLogs(\n    InstancesLogsArgs args, {",
		// A stream that takes no arguments takes none.
		"Stream<SseFrame> eventsReplay({\n    String? lastEventId,",
		"TransportRequest(meta: _opEventsReplay, args: TagContext.empty, cancel: cancel),",
		// The request goes out like a REST call: method, path template,
		// security and the body's wire codec.
		"const _opAgentsChatStream = OperationMeta(",
		"method: 'POST',",
		"path: '/twinos/api/v1/agents/{id}/chat/stream',",
		"security: ['bearerAuth'],",
		"bodyCodec: chatRequestBodyCodec,",
		// Path, query and body arguments, as a binding's Args carries them.
		"final class AgentsChatStreamArgs implements OperationArgs {",
		"path: {'id': id},",
		"if (mode case final v?) 'mode': v",
		"body: body.toClient(),",
		// The event names, and a payload decoder for each named schema.
		"abstract final class AgentsChatStreamEvents {",
		"static const String contentDelta = 'content_delta';",
		"static const String messageEnd = 'message_end';",
		"static const String values$ = 'values';",
		"static const Set<String> values = {contentDelta, messageEnd, values$};",
		"static ContentDelta contentDeltaPayload(SseFrame frame) =>",
		"ContentDelta.fromClient(contentDeltaCodec.decode(jsonDecode(frame.data)))",
		"static MessageEnd messageEndPayload(SseFrame frame) =>",
	)

	if strings.Contains(streams, "valuesPayload") {
		t.Errorf("an inline event schema names no type, so it has no payload decoder:\n%s", streams)
	}

	// A stream whose events nothing describes has no events class.
	if strings.Contains(streams, "InstancesLogsEvents") {
		t.Errorf("a stream with no declared events has no events class:\n%s", streams)
	}

	assertContains(t, "barrel", file(t, out, "lib/agents_client.dart"), "export 'src/request_streams.dart';")
}

// A request stream is neither a REST call, a query or mutation binding, nor an
// EventSource channel client.
func TestRequestStreamsAreNotRestCallsOrChannels(t *testing.T) {
	f := requestStreamsFixture()
	f.Config = allStreaming(f.Config)
	out := generate(t, f)

	if _, ok := out.Files["lib/src/bindings/agents_chat_stream.dart"]; ok {
		t.Error("a request stream must not get a query or mutation binding")
	}

	for name, content := range out.Files {
		if name == "lib/src/request_streams.dart" {
			continue
		}

		for _, banned := range []string{"agentsChatStream", "chat/stream", "AgentsChatStream"} {
			if strings.Contains(content, banned) {
				t.Errorf("%s names %q: a request stream belongs to request_streams.dart alone", name, banned)
			}
		}
	}

	for name := range out.Files {
		if strings.HasPrefix(name, "lib/src/streaming/") && strings.Contains(name, "chat") {
			t.Errorf("%s: a request stream is not an EventSource channel client", name)
		}
	}
}

func TestRequestStreamsNeedHooks(t *testing.T) {
	f := requestStreamsFixture()
	f.Config.Hooks = false
	out := generate(t, f)

	if _, ok := out.Files["lib/src/request_streams.dart"]; ok {
		t.Error("without hooks the package depends on package:http alone, so it has no request streams")
	}

	assertContains(t, "warnings", strings.Join(out.Warnings, "\n"),
		"request streams are generated only with --hooks")

	// Nothing to warn about when the document has none.
	plain := generate(t, fixture(t, "no-hooks"))
	if strings.Contains(strings.Join(plain.Warnings, "\n"), "request streams") {
		t.Errorf("a document without request streams must not warn about them:\n%s", strings.Join(plain.Warnings, "\n"))
	}

	if _, ok := generate(t, fixture(t, "default")).Files["lib/src/request_streams.dart"]; ok {
		t.Error("a document without request streams gets no request_streams.dart")
	}
}

func TestRequestStreamsReadme(t *testing.T) {
	readme := generate(t, requestStreamsFixture()).Instructions

	assertContains(t, "README", readme,
		"## Request streams",
		"RequestStreamClient(transport)",
		"agentsChatStream(",
	)

	if strings.Contains(generate(t, fixture(t, "default")).Instructions, "## Request streams") {
		t.Error("the README names request streams only when the package has them")
	}
}

func TestRequestStreamNamesAreReserved(t *testing.T) {
	reserved := ReservedIdentifiers()

	for _, name := range []string{"RequestStreamClient", "SseFrame", "SseFrameParser", "RequestStreamTransport"} {
		if !reserved[name] {
			t.Errorf("%s must be reserved: a model with that name would clash with it", name)
		}
	}

	if !topLevelReserved["decodeSseFrames"] {
		t.Error("decodeSseFrames is a forge_client top-level function, so a binding must not take its name")
	}
}

// requestStreamScript drives the generated agentsChatStream over forge_client's
// RestTransport against a fake network.
const requestStreamScript = `import 'dart:async';
import 'dart:convert';

import 'package:agents_client/agents_client.dart';
import 'package:forge_client/forge_client.dart';
import 'package:http/http.dart' as http;
import 'package:test/test.dart';

final class Network extends http.BaseClient {
  final List<http.BaseRequest> requests = [];
  final List<String> bodies = [];

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    requests.add(request);
    bodies.add(await request.finalize().bytesToString());

    return http.StreamedResponse(
      Stream.value(utf8.encode(
        'event: content_delta\nid: 1\ndata: {"type":"content_delta","content":"Hi"}\n\n'
        'event: done\ndata: {"run_id":"r1","session_id":"s1"}\n\n',
      )),
      200,
      headers: {'content-type': 'text/event-stream'},
    );
  }
}

void main() {
  test('agentsChatStream sends the request and yields its frames', () async {
    final network = Network();
    final streams = RequestStreamClient(
      RestTransport(
        baseUrl: Uri.parse('https://api.test'),
        client: network,
        auth: AuthProvider.callbacks(credentials: (meta) => {'authorization': 'Bearer t'}),
      ),
    );

    final frames = await streams
        .agentsChatStream(
          const AgentsChatStreamArgs(id: 'a/1', mode: 'fast', body: ChatRequestBody(message: 'hello', sessionId: 's1')),
          lastEventId: '0',
        )
        .toList();

    expect(frames.map((f) => f.event), [AgentsChatStreamEvents.contentDelta, 'done']);
    expect(frames.first.id, '1');
    expect(frames.last.data, '{"run_id":"r1","session_id":"s1"}');

    final delta = AgentsChatStreamEvents.contentDeltaPayload(frames.first);
    expect(delta.content, 'Hi');

    final sent = network.requests.single;
    expect(sent.method, 'POST');
    expect(sent.url.toString(), 'https://api.test/twinos/api/v1/agents/a%2F1/chat/stream?mode=fast');
    expect(sent.headers['accept'], 'text/event-stream');
    expect(sent.headers['last-event-id'], '0');
    expect(sent.headers['authorization'], 'Bearer t');
    expect(jsonDecode(network.bodies.single), {'message': 'hello', 'session_id': 's1'});
  });
}
`

// TestGeneratedRequestStreamRuns runs the generated request stream against
// forge_client's transport with dart test.
func TestGeneratedRequestStreamRuns(t *testing.T) {
	fvm := requireDart(t)
	dir := writePackage(t, requestStreamsFixture())

	pubspec := filepath.Join(dir, "pubspec.yaml")

	data, err := os.ReadFile(pubspec)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(pubspec, append(data, []byte("\ndev_dependencies:\n  test: ^1.32.0\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := os.MkdirAll(filepath.Join(dir, "test"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "test", "request_stream_test.dart"), []byte(requestStreamScript), 0o644); err != nil {
		t.Fatal(err)
	}

	runFvm(t, fvm, dir, "pub", "get")
	runFvm(t, fvm, dir, "analyze", "--fatal-infos")
	t.Log(runFvm(t, fvm, dir, "test"))
}
