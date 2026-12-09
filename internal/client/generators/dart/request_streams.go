package dart

import (
	"fmt"
	"strings"

	"github.com/xraph/forge/internal/client"
)

// requestStreamMemberReserved are RequestStreamClient's own members, which a
// stream method must not shadow.
var requestStreamMemberReserved = map[string]bool{
	"transport": true, "hashCode": true, "runtimeType": true, "toString": true, "noSuchMethod": true,
}

// streamEventReserved are the members of an events class that an event
// constant or payload decoder must not take.
var streamEventReserved = map[string]bool{
	"values": true, "hashCode": true, "runtimeType": true, "toString": true, "noSuchMethod": true,
}

// requestStream is one operation answered with server-sent events, planned
// like a REST operation for its request and with its events alongside.
type requestStream struct {
	op     *operation
	method string
	meta   string
	events *streamEvents
}

// streamEvents is the events class of a request stream: a constant per event
// name and a payload decoder per event whose schema is a named type.
type streamEvents struct {
	class    string
	names    []streamEvent
	payloads []streamPayload
}

type streamEvent struct {
	wire, member string
}

type streamPayload struct {
	event, member string
	recv          direction
}

// planRequestStreams resolves every request stream: its request as an
// operation (path, query, header and body arguments, codecs, security), its
// method name on RequestStreamClient from its operation id, and its events.
func planRequestStreams(spec *client.APISpec, config client.GeneratorConfig, reg *registry, naming codecNaming) ([]requestStream, []string) {
	if len(spec.RequestStreams) == 0 {
		return nil, nil
	}

	endpoints := make([]client.Endpoint, len(spec.RequestStreams))
	for i := range spec.RequestStreams {
		endpoints[i] = spec.RequestStreams[i].Endpoint
	}

	sub := *spec
	sub.Endpoints = endpoints

	ops, warnings := planOperations(&sub, config, reg)

	keys := make([]string, len(ops))
	for i, op := range ops {
		keys[i] = op.key
	}

	methods := uniqueNames(keys, func(k string) string { return memberIdent(k, requestStreamMemberReserved) },
		copySet(requestStreamMemberReserved), false)

	out := make([]requestStream, len(ops))

	for i, op := range ops {
		// The Args class documents the call it is for.
		op.binding = "RequestStreamClient." + methods[i]

		rs := requestStream{op: op, method: methods[i], meta: "_" + op.constant}

		if events := spec.RequestStreams[i].EventSchemas; len(events) > 0 {
			rs.events = planStreamEvents(op.key, events, reg, naming)
		}

		out[i] = rs
	}

	return out, warnings
}

// planStreamEvents names an events class's constants and payload decoders.
func planStreamEvents(key string, schemas map[string]*client.Schema, reg *registry, naming codecNaming) *streamEvents {
	ev := &streamEvents{class: reg.claim(typeIdent(key) + "Events")}

	taken := copySet(streamEventReserved)
	wires := sortedKeys(schemas)
	members := uniqueNames(wires, func(s string) string { return memberIdent(s, streamEventReserved) }, taken, false)

	for i, wire := range wires {
		ev.names = append(ev.names, streamEvent{wire: wire, member: members[i]})
	}

	for i, wire := range wires {
		schema := schemas[wire]
		if schema == nil || schema.Ref == "" {
			continue
		}

		d := direction{typ: reg.resolve(schema, rctx{imports: map[string]bool{}})}
		if d.typ.dynamic {
			continue
		}

		if ref, ok := naming.byID[schemaCodecRef(schema)]; ok {
			d.codec = ref
		}

		member := uniqueNames([]string{members[i] + "Payload"}, func(s string) string { return memberIdent(s, streamEventReserved) }, taken, false)[0]
		ev.payloads = append(ev.payloads, streamPayload{event: wire, member: member, recv: d})
	}

	return ev
}

// renderRequestStreams renders lib/src/request_streams.dart: the
// RequestStreamClient with one method per request stream, each stream's
// operation row and Args class, and its events class.
func renderRequestStreams(streams []requestStream, reg *registry, naming codecNaming) string {
	var body strings.Builder

	forge := map[string]bool{"OperationMeta": true, "RequestStreamTransport": true, "SseFrame": true, "TransportRequest": true}
	codecs := map[string]bool{}

	codecConst := func(id string) string {
		ref, ok := naming.byID[id]
		if id == "" || !ok {
			return ""
		}

		codecs[fmt.Sprintf("import 'codecs/%s.dart';", ref.file)] = true

		return ref.constant
	}

	body.WriteString("\n/// Calls answered with a stream of server-sent events.\n")
	body.WriteString("///\n")
	body.WriteString("/// Each sends its request the way a REST call does and yields the response's\n")
	body.WriteString("/// events as raw [SseFrame]s, their data undecoded. Build it over the\n")
	body.WriteString("/// `RestTransport` the bindings use, so it sends the same credentials and\n")
	body.WriteString("/// refreshes them the same way. Nothing reconnects by itself: call again with\n")
	body.WriteString("/// the last frame id as `lastEventId` to resume.\n")
	body.WriteString("final class RequestStreamClient {\n")
	body.WriteString("  /// Creates a client that sends through [transport].\n")
	body.WriteString("  const RequestStreamClient(this.transport);\n\n")
	body.WriteString("  /// Sends each request and reads its events.\n")
	body.WriteString("  final RequestStreamTransport transport;\n")

	for _, rs := range streams {
		op := rs.op

		summary := fmt.Sprintf("`%s %s`", strings.ToUpper(op.ep.Method), docText(op.ep.Path))
		if op.ep.Summary != "" {
			summary += ": " + op.ep.Summary
		}

		body.WriteString("\n")
		body.WriteString(docComment(summary, "", "  "))
		body.WriteString("  ///\n")
		body.WriteString("  /// Yields the response's events as they arrive. Pass [lastEventId] to send\n")
		body.WriteString("  /// `Last-Event-ID`; completing [cancel], or cancelling the subscription,\n")
		body.WriteString("  /// aborts the request.")

		if rs.events != nil {
			fmt.Fprintf(&body, " [%s] names the events it declares.", rs.events.class)
		}

		body.WriteString("\n")

		if op.ep.Deprecated {
			body.WriteString("  @Deprecated('Deprecated by the API specification.')\n")
		}

		args := "TagContext.empty"
		params := "{\n    String? lastEventId,\n    Future<void>? cancel,\n  }"

		if op.hasArgs() {
			args = "args.toTagContext()"
			params = fmt.Sprintf("\n    %s args, {\n    String? lastEventId,\n    Future<void>? cancel,\n  }", op.args)
		} else {
			forge["TagContext"] = true
		}

		fmt.Fprintf(&body, "  Stream<SseFrame> %s(%s) => transport.stream(\n", rs.method, params)
		fmt.Fprintf(&body, "        TransportRequest(meta: %s, args: %s, cancel: cancel),\n", rs.meta, args)
		body.WriteString("        lastEventId: lastEventId,\n")
		body.WriteString("      );\n")
	}

	body.WriteString("}\n")

	for _, rs := range streams {
		op := rs.op

		body.WriteString("\n")
		body.WriteString(renderStreamMeta(rs, codecConst))

		if rs.events != nil {
			body.WriteString("\n")
			body.WriteString(renderStreamEvents(rs, codecConst))
		}

		if op.hasArgs() {
			forge["OperationArgs"] = true
			forge["TagContext"] = true

			body.WriteString("\n")
			body.WriteString(renderArgs(op, forge))
		}
	}

	text := body.String()

	var b strings.Builder

	b.WriteString(generatedHeader)

	dartImports := coreImports(text)
	if usesIdentifier(text, "jsonDecode") {
		dartImports = append(dartImports, "import 'dart:convert';")
	}

	if usesIdentifier(text, "Uint8List") {
		dartImports = append(dartImports, "import 'dart:typed_data';")
	}

	sortStrings(dartImports)

	local := sortedKeys(codecs)
	local = append(local, reg.importsFor(text, "models/")...)

	if shown := usedSymbols(text, supportSymbols); len(shown) > 0 {
		local = append(local, "import 'support.dart' show "+strings.Join(shown, ", ")+";")
	}

	sortStrings(local)

	b.WriteString(importBlock(dartImports,
		[]string{"import 'package:forge_client/forge_client.dart'\n    show " + strings.Join(sortedKeys(forge), ", ") + ";"},
		local))
	b.WriteString(text)

	return b.String()
}

// renderStreamMeta renders a request stream's operation row: what the
// transport needs to send it like any operation.
func renderStreamMeta(rs requestStream, codecConst func(string) string) string {
	var b strings.Builder

	op := rs.op

	fmt.Fprintf(&b, "/// `%s %s`\n", strings.ToUpper(op.row.Method), docText(op.row.Path))
	fmt.Fprintf(&b, "const %s = OperationMeta(\n", rs.meta)
	fmt.Fprintf(&b, "  id: %s,\n", dartString(op.id))
	fmt.Fprintf(&b, "  method: %s,\n", dartString(strings.ToUpper(op.row.Method)))
	fmt.Fprintf(&b, "  path: %s,\n", dartString(op.row.Path))

	if len(op.row.Security) > 0 {
		fmt.Fprintf(&b, "  security: %s,\n", dartStringList(op.row.Security))
	}

	if c := codecConst(op.row.BodyCodec); c != "" {
		fmt.Fprintf(&b, "  bodyCodec: %s,\n", c)
	}

	if t := op.requestContentType(); t != "" {
		fmt.Fprintf(&b, "  requestContentType: %s,\n", dartString(t))
	}

	b.WriteString(");\n")

	return b.String()
}

// renderStreamEvents renders a request stream's events class: the event
// names as constants and a decoder for each named payload.
func renderStreamEvents(rs requestStream, codecConst func(string) string) string {
	var b strings.Builder

	ev := rs.events

	fmt.Fprintf(&b, "/// The events `%s %s` declares.\n", strings.ToUpper(rs.op.ep.Method), docText(rs.op.ep.Path))
	b.WriteString("///\n")
	fmt.Fprintf(&b, "/// [RequestStreamClient.%s] yields them as raw frames: match a frame's\n", rs.method)
	b.WriteString("/// [SseFrame.event] against these names.\n")
	fmt.Fprintf(&b, "abstract final class %s {\n", ev.class)

	members := make([]string, len(ev.names))

	for i, name := range ev.names {
		members[i] = name.member

		fmt.Fprintf(&b, "  /// `%s`.\n", docText(name.wire))
		fmt.Fprintf(&b, "  static const String %s = %s;\n\n", name.member, dartString(name.wire))
	}

	b.WriteString("  /// Every event name above.\n")
	fmt.Fprintf(&b, "  static const Set<String> values = {%s};\n", strings.Join(members, ", "))

	for _, p := range ev.payloads {
		codecConst(p.recv.codec.id)

		fmt.Fprintf(&b, "\n  /// Decodes the data of a `%s` frame.\n", docText(p.event))
		fmt.Fprintf(&b, "  static %s %s(SseFrame frame) =>\n", p.recv.typ.name, p.member)
		fmt.Fprintf(&b, "      %s;\n", p.recv.decodeExpr("jsonDecode(frame.data)"))
	}

	b.WriteString("}\n")

	return b.String()
}
