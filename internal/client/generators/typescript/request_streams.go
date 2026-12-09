package typescript

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/xraph/forge/internal/client"
)

// requestStreamRuntime is src/request-stream.ts: the server-sent event parser
// and the reader a request stream method yields frames through.
//
// The parser is packages/client-core/src/sse.ts, copied verbatim into the
// embedded file, because a generated client without hooks does not depend on
// @forge-go/client-core and still has to read a stream exactly as the runtime
// does. TestRequestStreamIsGeneratedAsAStreamCall fails when the two differ.
//
//go:embed request_stream_runtime.ts
var requestStreamRuntime string

// requestStreamKeys returns one operation key per request stream, in order,
// unique against the REST operations' keys and against each other.
//
// Computed over the REST operations followed by the streams, so every REST key
// is exactly what operationKeys(spec.Endpoints) gives it: adding a request
// stream never renames an existing operation.
func requestStreamKeys(spec *client.APISpec) []string {
	if len(spec.RequestStreams) == 0 {
		return nil
	}

	return operationKeys(allOperationEndpoints(spec))[len(spec.Endpoints):]
}

// allOperationEndpoints is the REST operations followed by the request
// streams' operations: everything the manifest describes as an operation.
func allOperationEndpoints(spec *client.APISpec) []client.Endpoint {
	all := make([]client.Endpoint, 0, len(spec.Endpoints)+len(spec.RequestStreams))
	all = append(all, spec.Endpoints...)

	for i := range spec.RequestStreams {
		all = append(all, spec.RequestStreams[i].Endpoint)
	}

	return all
}

// requestStreamTypes names the event union and payload map rest.ts exports
// for one request stream. Both are empty when the stream declares no events,
// and payloads is empty when none of its events has a named schema.
type requestStreamTypes struct {
	event    string
	payloads string
}

// requestStreamTypeNames names each request stream's exported types, in
// spec.RequestStreams order, from its operation key: `agentsChatStream`
// exports `AgentsChatStreamEvent` and `AgentsChatStreamEventPayloads`.
//
// index.ts re-exports rest.ts and types.ts side by side, so a name a schema
// already holds would make the package fail to compile. Such a name gets a
// numeric suffix instead.
func requestStreamTypeNames(spec *client.APISpec) []requestStreamTypes {
	names := make([]requestStreamTypes, len(spec.RequestStreams))
	taken := map[string]bool{"RESTClient": true}

	for name := range spec.Schemas {
		taken[name] = true
	}

	claim := func(base string) string {
		name := base
		for n := 2; taken[name]; n++ {
			name = fmt.Sprintf("%s%d", base, n)
		}

		taken[name] = true

		return name
	}

	for i, key := range requestStreamKeys(spec) {
		rs := &spec.RequestStreams[i]
		if len(rs.EventSchemas) == 0 {
			continue
		}

		base := tsIdent(toPascal(key))
		if base == "" || strings.HasPrefix(base, "_") {
			base = "Stream" + base
		}

		names[i].event = claim(base + "Event")

		for _, schema := range rs.EventSchemas {
			if schema != nil && schema.Ref != "" {
				names[i].payloads = claim(base + "EventPayloads")

				break
			}
		}
	}

	return names
}

// streamBodyCodecRef is requestBodyCodecRef for a request stream.
//
// The codec table registers an array-of-$ref body only for the REST
// operations, and a request stream is no longer one of them by the time the
// table is built, so an array body's id would name a codec that does not
// exist. It is sent unrenamed instead, with a warning, which is what an
// unresolvable REST body gets too.
func streamBodyCodecRef(ep *client.Endpoint) (id string, warning string) {
	id, warning = requestBodyCodecRef(ep)
	if strings.HasPrefix(id, "[]") {
		return "", fmt.Sprintf(
			"request stream %q: an array request body is sent wire-cased, unrenamed; wrap it in a named schema to have it encoded",
			endpointLabel(ep))
	}

	return id, warning
}

// requestStreamRow is the OperationMeta a request stream carries before its
// stream fields: method, path, security and the body codec. Nothing
// cache-shaped, because a stream is never cached: no entity, no tags.
func requestStreamRow(rs *client.RequestStream, needsCodecs bool) client.TableOp {
	row := client.TableOp{
		Method:   strings.ToUpper(rs.Method),
		Path:     rs.Path,
		Security: operationSecurityKeys(rs.Security),
	}

	if needsCodecs {
		row.BodyCodec, _ = streamBodyCodecRef(&rs.Endpoint)
	}

	return row
}

// writeRequestStreamFields emits one request stream's OperationMeta body.
func writeRequestStreamFields(
	buf *strings.Builder, rs *client.RequestStream, needsCodecs bool, indent string, codecRef func(string) string,
) {
	writeOperationRow(buf, requestStreamRow(rs, needsCodecs), indent, codecRef)
	fmt.Fprintf(buf, "%sstream: 'sse',\n", indent)

	if len(rs.EventSchemas) > 0 {
		fmt.Fprintf(buf, "%sevents: %s,\n", indent, tsStringArray(sortedKeys(rs.EventSchemas)))
	}
}

// writeRequestStreamTypes emits the event union and payload map for each
// request stream that declares events.
func (r *RESTGenerator) writeRequestStreamTypes(buf *strings.Builder, spec *client.APISpec, names []requestStreamTypes) {
	for i := range spec.RequestStreams {
		rs := &spec.RequestStreams[i]
		if names[i].event == "" {
			continue
		}

		events := sortedKeys(rs.EventSchemas)
		literals := make([]string, len(events))

		for j, event := range events {
			literals[j] = tsString(event)
		}

		fmt.Fprintf(buf, "/** The events %s declares. A server may still send others. */\n",
			jsdocInline(endpointLabel(&rs.Endpoint)))
		fmt.Fprintf(buf, "export type %s = %s;\n\n", names[i].event, strings.Join(literals, " | "))

		if names[i].payloads == "" {
			continue
		}

		buf.WriteString("/**\n")
		fmt.Fprintf(buf, " * The payload each event of %s carries, where its schema is named.\n",
			jsdocInline(endpointLabel(&rs.Endpoint)))
		buf.WriteString(" * A frame's `data` is the raw text; parse it to read one of these.\n")
		buf.WriteString(" */\n")
		fmt.Fprintf(buf, "export interface %s {\n", names[i].payloads)

		for _, event := range events {
			if schema := rs.EventSchemas[event]; schema != nil && schema.Ref != "" {
				fmt.Fprintf(buf, "  %s: %s;\n", tsPropertyKey(event), r.getSchemaTypeName(schema, spec))
			}
		}

		buf.WriteString("}\n\n")
	}
}
