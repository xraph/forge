package typescript

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/xraph/forge/internal/client"
)

// RESTGenerator generates TypeScript REST client code.
type RESTGenerator struct {
	// warnings accumulates generation-time messages that don't abort
	// generation but are worth surfacing -- currently, one per endpoint whose
	// JSON request body or response could not be resolved to a codec-table
	// id (see requestBodyCodecRef/responseCodecRef): an inline schema, an
	// array wrapping anything but a direct $ref, or a 2xx set that resolves
	// to more than one named schema. Reset at the start of each Generate
	// call (see Generate) so a reused *RESTGenerator (several tests call
	// Generate more than once on the same instance) never leaks a prior
	// call's warnings into the next one.
	warnings []string

	// streams maps each request stream's operation, as inserted into the
	// endpoint tree, to the frame type its method yields. Set by Generate.
	streams map[*client.Endpoint]*streamCall
}

// streamCall is what generateMethodBody needs to emit a request stream
// method instead of a REST one.
type streamCall struct {
	// event is the stream's event union type, or "" when it declares none.
	event string
}

// NewRESTGenerator creates a new REST generator.
func NewRESTGenerator() *RESTGenerator {
	return &RESTGenerator{}
}

// EndpointNode represents a node in the endpoint tree for nested structure generation.
type EndpointNode struct {
	MethodName string                   // Leaf node: actual method name
	Endpoint   *client.Endpoint         // Leaf node: the endpoint data
	Children   map[string]*EndpointNode // Branch node: nested namespaces
	IsLeaf     bool                     // Whether this is a method or namespace
}

// buildEndpointTree groups endpoints by dot-separated namespaces.
func (r *RESTGenerator) buildEndpointTree(endpoints []client.Endpoint) *EndpointNode {
	root := &EndpointNode{Children: make(map[string]*EndpointNode)}

	for i := range endpoints {
		endpoint := &endpoints[i]

		opID := endpoint.OperationID
		if opID == "" {
			// Generate from path+method
			opID = r.generateOperationIDFromPath(*endpoint)
		}

		parts := strings.Split(opID, ".")
		r.insertIntoTree(root, parts, endpoint)
	}

	return root
}

// insertIntoTree recursively inserts an endpoint into the tree.
func (r *RESTGenerator) insertIntoTree(node *EndpointNode, parts []string, endpoint *client.Endpoint) {
	if len(parts) == 1 {
		// Leaf node - actual method
		name := parts[0]

		if existing := node.Children[name]; existing != nil && !existing.IsLeaf {
			// A namespace already occupies this name (e.g. "users.active.list"
			// was inserted before "users"). Keep the namespace and hang the
			// method inside it under its own name, rather than discarding the
			// subtree. This mirrors the leaf-then-branch conversion below, so
			// both insertion orders produce the same tree shape.
			existing.Children[name] = &EndpointNode{
				MethodName: name,
				Endpoint:   endpoint,
				IsLeaf:     true,
			}

			return
		}

		node.Children[name] = &EndpointNode{
			MethodName: name,
			Endpoint:   endpoint,
			IsLeaf:     true,
		}

		return
	}

	// Branch node - namespace
	namespace := parts[0]
	child := node.Children[namespace]

	if child == nil {
		// Create new branch node
		child = &EndpointNode{
			Children: make(map[string]*EndpointNode),
			IsLeaf:   false,
		}
		node.Children[namespace] = child
	} else if child.IsLeaf {
		// Convert leaf to branch - this handles cases where we have both
		// "users.list" and "users.active.list" - "users" needs to be both
		// a namespace and have a method
		existingEndpoint := child.Endpoint
		child.IsLeaf = false
		child.Endpoint = nil
		child.Children = make(map[string]*EndpointNode)

		// Re-insert the existing endpoint as a direct child
		// This preserves the original method at this level
		child.Children[child.MethodName] = &EndpointNode{
			MethodName: child.MethodName,
			Endpoint:   existingEndpoint,
			IsLeaf:     true,
		}
		child.MethodName = ""
	}

	r.insertIntoTree(child, parts[1:], endpoint)
}

// generateOperationIDFromPath creates an operation ID from path and method.
//
// Delegates to the package-level operationIDFromPath (opkeys.go) so the REST
// client, the operation manifest and the hook facades all fall back to exactly
// one naming rule for an operation the spec left unnamed.
func (r *RESTGenerator) generateOperationIDFromPath(endpoint client.Endpoint) string {
	return operationIDFromPath(endpoint)
}

// Generate generates the REST client methods. The second return value lists
// generation-time warnings -- currently, one per endpoint whose JSON request
// body or response could not be resolved to a codec-table id (see
// requestBodyCodecRef/responseCodecRef) -- mirroring CodecGenerator.Generate's
// own (string, []string) shape (codecs.go) so callers have exactly one place
// to look for out-of-band information about a generation run. Without this,
// an endpoint whose declared TypeScript type still promises renamed fields
// (e.g. `Promise<types.User | types.Team>`) but will never actually be
// decoded at runtime would fail completely silently -- the fields still look
// renamed at the type level, but nothing renames them.
func (r *RESTGenerator) Generate(spec *client.APISpec, config client.GeneratorConfig) (string, []string) {
	r.warnings = nil

	var buf strings.Builder

	base := config.APIName
	if base == "" {
		base = "Client"
	}

	// `import type`: RequestConfig is a type, and verbatimModuleSyntax refuses
	// a type imported as a value.
	buf.WriteString("import type { RequestConfig } from './fetch';\n")

	if len(spec.RequestStreams) > 0 {
		buf.WriteString("import type { SSEFrame, StreamOptions } from './request-stream';\n")
	}

	fmt.Fprintf(&buf, "import { %s } from './client';\n", base)
	buf.WriteString("import * as types from './types';\n")

	// The typed methods carry the codec itself rather than its id, because
	// fetch.ts no longer sits next to a table it could resolve one against.
	// Taken from CODECS here rather than from the per-codec modules: this file
	// names nearly every codec in the document anyway, so importing the table
	// once costs what it always cost, where 449 module imports would only add
	// to it.
	if codecsNeeded(config) {
		buf.WriteString("import { CODECS } from './codecs';\n")
	}

	buf.WriteString("\n")

	// The request streams' event unions and payload maps, ahead of the class
	// whose methods name them.
	names := requestStreamTypeNames(spec)
	r.writeRequestStreamTypes(&buf, spec, names)

	// Extend the main client class
	fmt.Fprintf(&buf, "export class RESTClient extends %s {\n", base)

	// Build endpoint tree from all endpoints
	tree := r.buildEndpointTree(spec.Endpoints)

	// Request streams are methods of the same namespaces, named the same way.
	r.streams = make(map[*client.Endpoint]*streamCall, len(spec.RequestStreams))

	for i := range spec.RequestStreams {
		ep := &spec.RequestStreams[i].Endpoint

		opID := ep.OperationID
		if opID == "" {
			opID = r.generateOperationIDFromPath(*ep)
		}

		r.insertIntoTree(tree, strings.Split(opID, "."), ep)
		r.streams[ep] = &streamCall{event: names[i].event}
	}

	// Generate nested properties from tree
	r.generateTreeNode(&buf, tree, spec, config, 2, true)

	buf.WriteString("}\n")

	sort.Strings(r.warnings)

	return buf.String(), r.warnings
}

// isValidTSIdentifier reports whether name can be used verbatim as an unquoted
// object-literal key or class member name.
func isValidTSIdentifier(name string) bool {
	if name == "" {
		return false
	}

	for i, c := range name {
		switch {
		case c == '_' || c == '$':
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case i > 0 && c >= '0' && c <= '9':
		default:
			return false
		}
	}

	return true
}

// tsPropertyKey returns name quoted if it is not a valid TypeScript identifier,
// so keys like "platform-admin" or "3dtiles" emit as valid property names.
// Uses json.Marshal to properly escape quotes and backslashes.
func tsPropertyKey(name string) string {
	if isValidTSIdentifier(name) {
		return name
	}

	// jsonString is json.Marshal with the (unreachable, for a string) error
	// handled, so the escaping is exactly what it always was.
	return jsonString(name)
}

// generateTreeNode recursively generates TypeScript object literals.
func (r *RESTGenerator) generateTreeNode(buf *strings.Builder, node *EndpointNode, spec *client.APISpec, config client.GeneratorConfig, indent int, isRoot bool) {
	indentStr := strings.Repeat(" ", indent)

	// Sort keys for deterministic output
	var keys []string
	for name := range node.Children {
		keys = append(keys, name)
	}

	sort.Strings(keys)

	for _, name := range keys {
		child := node.Children[name]
		if child.IsLeaf {
			// Generate arrow function for leaf nodes (actual methods)
			r.generateArrowFunction(buf, name, child.Endpoint, spec, config, indent, isRoot)
		} else {
			// Generate nested object for branch nodes (namespaces)
			if isRoot {
				fmt.Fprintf(buf, "%spublic readonly %s = {\n", indentStr, tsPropertyKey(name))
			} else {
				fmt.Fprintf(buf, "%s%s: {\n", indentStr, tsPropertyKey(name))
			}

			r.generateTreeNode(buf, child, spec, config, indent+2, false)

			// Root members are class fields (terminated with ';'); nested
			// members are object-literal entries (terminated with ',').
			if isRoot {
				fmt.Fprintf(buf, "%s};\n\n", indentStr)
			} else {
				fmt.Fprintf(buf, "%s},\n\n", indentStr)
			}
		}
	}
}

// generateArrowFunction generates a single arrow function method.
func (r *RESTGenerator) generateArrowFunction(buf *strings.Builder, methodName string, endpoint *client.Endpoint, spec *client.APISpec, config client.GeneratorConfig, indent int, isRoot bool) {
	indentStr := strings.Repeat(" ", indent)

	// Generate JSDoc
	fmt.Fprintf(buf, "%s/**\n", indentStr)

	if endpoint.Summary != "" {
		buf.WriteString(jsdocBody(endpoint.Summary, indentStr+" * "))
	}

	if endpoint.Description != "" {
		buf.WriteString(jsdocBody(endpoint.Description, indentStr+" * "))
	}

	if endpoint.Deprecated {
		fmt.Fprintf(buf, "%s * @deprecated\n", indentStr)
	}

	fmt.Fprintf(buf, "%s */\n", indentStr)

	// Generate arrow function
	params := r.generateParameters(*endpoint, spec)
	if params != "" {
		params += ", "
	}

	// A request stream returns its frames as they arrive, so it is a plain
	// arrow returning an AsyncIterable rather than an async one.
	if stream := r.streams[endpoint]; stream != nil {
		frame := "SSEFrame"
		if stream.event != "" {
			frame = "SSEFrame<" + stream.event + ">"
		}

		member := tsPropertyKey(methodName) + ": "
		if isRoot {
			member = "public readonly " + tsPropertyKey(methodName) + " = "
		}

		fmt.Fprintf(buf, "%s%s(%soptions?: StreamOptions): AsyncIterable<%s> => {\n", indentStr, member, params, frame)
		r.generateMethodBody(buf, endpoint, spec, config, indent+2)

		if isRoot {
			fmt.Fprintf(buf, "%s};\n\n", indentStr)
		} else {
			fmt.Fprintf(buf, "%s},\n\n", indentStr)
		}

		return
	}

	params += "options?: { signal?: AbortSignal; retry?: { maxAttempts?: number } }"

	returnType, _ := r.generateReturnType(*endpoint, spec)

	if isRoot {
		// Root level property
		fmt.Fprintf(buf, "%spublic readonly %s = async (%s): Promise<%s> => {\n",
			indentStr, tsPropertyKey(methodName), params, returnType)
	} else {
		// Nested property
		fmt.Fprintf(buf, "%s%s: async (%s): Promise<%s> => {\n",
			indentStr, tsPropertyKey(methodName), params, returnType)
	}

	// Generate method body (path, query params, request config)
	r.generateMethodBody(buf, endpoint, spec, config, indent+2)

	// Root members are class fields (terminated with ';'); nested members are
	// object-literal entries (terminated with ',').
	if isRoot {
		fmt.Fprintf(buf, "%s};\n\n", indentStr)
	} else {
		fmt.Fprintf(buf, "%s},\n\n", indentStr)
	}
}

// generateMethodBody generates the method implementation.
func (r *RESTGenerator) generateMethodBody(buf *strings.Builder, endpoint *client.Endpoint, spec *client.APISpec, config client.GeneratorConfig, indent int) {
	indentStr := strings.Repeat(" ", indent)

	// Computed once up front: both the config object (which needs to tell
	// executeRequest whether an empty body is a legitimate outcome for this
	// specific endpoint) and the final discard-vs-forward decision below
	// depend on it.
	returnType, hasVoid := r.generateReturnType(*endpoint, spec)

	// Build URL. The accumulator is prefixed with underscores so it never
	// collides with a request parameter that happens to be named "path".
	pathExpr := r.generatePathExpression(*endpoint)
	fmt.Fprintf(buf, "%slet __path = %s;\n", indentStr, pathExpr)

	// Add query parameters
	if len(endpoint.QueryParams) > 0 {
		fmt.Fprintf(buf, "%sconst queryParams: Record<string, any> = {};\n", indentStr)

		for _, param := range endpoint.QueryParams {
			paramName := r.toTSParamName(param.Name)
			if param.Required {
				fmt.Fprintf(buf, "%squeryParams[%s] = %s;\n", indentStr, jsonString(param.Name), paramName)
			} else {
				fmt.Fprintf(buf, "%sif (%s !== undefined) {\n", indentStr, paramName)
				fmt.Fprintf(buf, "%s  queryParams[%s] = %s;\n", indentStr, jsonString(param.Name), paramName)
				fmt.Fprintf(buf, "%s}\n", indentStr)
			}
		}

		fmt.Fprintf(buf, "%sconst queryString = new URLSearchParams(queryParams).toString();\n", indentStr)
		fmt.Fprintf(buf, "%sif (queryString) {\n", indentStr)
		fmt.Fprintf(buf, "%s  __path += '?' + queryString;\n", indentStr)
		fmt.Fprintf(buf, "%s}\n", indentStr)
	}

	// Build request config
	fmt.Fprintf(buf, "%sconst config: RequestConfig = {\n", indentStr)
	fmt.Fprintf(buf, "%s  method: '%s',\n", indentStr, strings.ToUpper(endpoint.Method))
	fmt.Fprintf(buf, "%s  url: __path,\n", indentStr)

	// Only forward a `body` when a matching `body` parameter was generated
	// (see generateParameters); otherwise the shorthand references nothing.
	stream := r.streams[endpoint]

	if r.hasBodyParam(endpoint) {
		fmt.Fprintf(buf, "%s  body,\n", indentStr)

		// Only set when the request body is application/json AND resolves to
		// a named component schema (or an array of one) -- see
		// requestBodyCodecRef's doc comment for why an inline schema (or any
		// non-JSON content type) must not get a codec ref at all. When the
		// body IS JSON but no id could be resolved, requestBodyCodecRef
		// returns a warning instead: the generated body parameter's
		// TypeScript type still promises a renamed shape, but it will be
		// sent wire-cased and unrenamed, so that must be visible somewhere,
		// not silent.
		//
		// Both the ref AND its unresolvable-ref warning are gated on
		// codecsNeeded(config): under NamingPreserve with no
		// FieldOverrides, src/codecs.ts is never emitted (generator.go), so
		// a bodyCodec value here would reference a table that doesn't
		// exist, and a warning about failing to resolve one would be noise
		// about renaming machinery that isn't running at all.
		bodyCodecRef := requestBodyCodecRef
		if stream != nil {
			bodyCodecRef = streamBodyCodecRef
		}

		if codecsNeeded(config) {
			if codecID, warning := bodyCodecRef(endpoint); codecID != "" {
				fmt.Fprintf(buf, "%s  bodyCodec: CODECS[%s],\n", indentStr, jsonString(codecID))
			} else if warning != "" {
				r.warnings = append(r.warnings, warning)
			}
		}
	}

	// Headers
	if len(endpoint.HeaderParams) > 0 {
		fmt.Fprintf(buf, "%s  headers: {\n", indentStr)

		for _, param := range endpoint.HeaderParams {
			paramName := r.toTSParamName(param.Name)
			if param.Required {
				fmt.Fprintf(buf, "%s    %s: %s,\n", indentStr, jsonString(param.Name), paramName)
			} else {
				fmt.Fprintf(buf, "%s    ...(%s ? { %s: %s } : {}),\n", indentStr, paramName, jsonString(param.Name), paramName)
			}
		}

		fmt.Fprintf(buf, "%s  },\n", indentStr)
	}

	fmt.Fprintf(buf, "%s  signal: options?.signal,\n", indentStr)

	// A request stream is never retried and its response is never a document
	// to decode, so it stops here.
	if stream != nil {
		fmt.Fprintf(buf, "%s};\n\n", indentStr)

		if stream.event != "" {
			fmt.Fprintf(buf, "%sreturn this.streamRequest<%s>(config, options);\n", indentStr, stream.event)
		} else {
			fmt.Fprintf(buf, "%sreturn this.streamRequest(config, options);\n", indentStr)
		}

		return
	}

	fmt.Fprintf(buf, "%s  retry: options?.retry,\n", indentStr)

	// Tell executeRequest whether an empty body is a legitimate outcome for
	// THIS endpoint specifically. executeRequest is one generic function
	// shared by every method, so it cannot infer this from the bytes alone —
	// an empty text/plain body and an empty octet-stream body are both
	// perfectly valid non-void payloads, and collapsing them to `undefined`
	// unconditionally would silently corrupt them for any endpoint that
	// never declared a no-content 2xx. Only set the flag (never emit it as
	// `false`) when the spec actually contributes a void member, i.e. when
	// generateReturnType found at least one 2xx response with no content.
	if hasVoid {
		fmt.Fprintf(buf, "%s  allowEmptyBody: true,\n", indentStr)
	}

	// The file downloads this endpoint declares under a JSON or text media
	// type (binaryResponseMediaTypes), so executeRequest returns them as the
	// Blob the return type promises instead of parsing or decoding them. Only
	// set when there is one, like allowEmptyBody.
	if binary := binaryResponseMediaTypes(endpoint, spec); len(binary) > 0 {
		fmt.Fprintf(buf, "%s  binaryResponseTypes: %s,\n", indentStr, tsStringArray(binary))
	}

	// Only set when every JSON 2xx response in the union agrees on a single
	// named component schema (or array of one) -- see responseCodecRef's doc
	// comment for why an inline schema, or two DIFFERENT named schemas across
	// the status codes, must leave this unset rather than guess. Either skip
	// reason is returned as a warning instead: generateReturnType's declared
	// union still promises a renamed shape for a response that will never
	// actually be decoded, which must be visible, not silent.
	//
	// Gated on codecsNeeded(config) for the same reason as the request-body
	// ref above: no live src/codecs.ts to reference, and no live renaming to
	// warn about failing to resolve, under NamingPreserve with no
	// FieldOverrides.
	if codecsNeeded(config) {
		if codecID, warning := responseCodecRef(endpoint); codecID != "" {
			fmt.Fprintf(buf, "%s  responseCodec: CODECS[%s],\n", indentStr, jsonString(codecID))
		} else if warning != "" {
			r.warnings = append(r.warnings, warning)
		}
	}

	fmt.Fprintf(buf, "%s};\n\n", indentStr)

	// Make request.
	//
	// The comparison below is deliberately an exact match against the literal
	// string "void", not a "contains void" check on a union. Discarding is
	// correct only when NO caller could ever want the resolved value — true
	// for the exact-void case (every 2xx response is content-less, so
	// generateReturnType's dedupe collapses the whole union to "void"), but
	// not for a mixed union such as "types.User | void" (a 200-with-body
	// alongside a 202-with-none): there, a caller hitting the 200 path
	// legitimately wants the User back, so the value must be forwarded via
	// `return this.request<T>(config)`, not thrown away. This is safe
	// specifically because executeRequest's response parsing (fetch_client.go)
	// now resolves an empty body to a real `undefined` — but only when
	// `allowEmptyBody` says the spec actually allows that for this call — so
	// `types.User | void` callers who write `if (result) { result.id }` get a
	// guard that is actually meaningful, not a compiling lie.
	if returnType != "void" {
		fmt.Fprintf(buf, "%sreturn this.request<%s>(config);\n", indentStr, returnType)
	} else {
		fmt.Fprintf(buf, "%sawait this.request(config);\n", indentStr)
	}
}

// hasBodyParam reports whether the endpoint carries a usable request body —
// any content type requestBodyContentType can resolve to, not just
// "application/json" — which is the condition under which a `body` parameter
// is generated.
func (r *RESTGenerator) hasBodyParam(endpoint *client.Endpoint) bool {
	return requestBodyContentType(endpoint) != ""
}

// mediaEssence is a content type without its parameters, trimmed and
// lower-cased: "application/problem+json; charset=utf-8" -> "application/problem+json".
func mediaEssence(contentType string) string {
	essence, _, _ := strings.Cut(contentType, ";")

	return strings.ToLower(strings.TrimSpace(essence))
}

// isJSONMediaType reports whether a content type carries JSON: application/json,
// text/json, or any structured-syntax +json type (application/problem+json,
// application/vnd.api+json). One rule for every generator, because a +json body
// is JSON on the wire whatever its media type is called.
func isJSONMediaType(contentType string) bool {
	essence := mediaEssence(contentType)

	return essence == "application/json" || essence == "text/json" || strings.HasSuffix(essence, "+json")
}

// textApplicationTypes are the application/* types that carry text, not bytes.
// The list matches the Dart runtime's (dart-packages/forge_client/lib/src/
// transport.dart) and fetch.ts's TEXT_APPLICATION_TYPES, so every client reads
// the same response as the same thing.
var textApplicationTypes = map[string]bool{
	"application/ecmascript":            true,
	"application/graphql":               true,
	"application/javascript":            true,
	"application/jsonl":                 true,
	"application/sql":                   true,
	"application/x-javascript":          true,
	"application/x-ndjson":              true,
	"application/x-www-form-urlencoded": true,
	"application/x-yaml":                true,
	"application/xml":                   true,
	"application/yaml":                  true,
}

// isTextMediaType reports whether a non-JSON content type carries text:
// text/*, any +xml or +yaml type, or one of textApplicationTypes. Callers test
// isJSONMediaType first, since text/json is both.
func isTextMediaType(contentType string) bool {
	essence := mediaEssence(contentType)

	return strings.HasPrefix(essence, "text/") ||
		strings.HasSuffix(essence, "+xml") ||
		strings.HasSuffix(essence, "+yaml") ||
		textApplicationTypes[essence]
}

// jsonMediaKey picks the JSON entry of a body's content map, deterministically:
// application/json when declared, otherwise the first JSON-like key in sorted
// order. With withSchema set an entry that has no schema is skipped, as
// requestBodyContentType does for a schemaless application/json. Returns "" when
// no entry qualifies.
func jsonMediaKey(content map[string]*client.MediaType, withSchema bool) string {
	usable := func(key string) bool {
		media, ok := content[key]

		return ok && media != nil && (!withSchema || media.Schema != nil)
	}

	if usable("application/json") {
		return "application/json"
	}

	for _, key := range sortedKeys(content) {
		if isJSONMediaType(key) && usable(key) {
			return key
		}
	}

	return ""
}

// requestBodyContentType selects the single content type an endpoint's
// request body is generated for, following the precedence responseBodyType
// established for responses — application/json, then text/*, then anything
// else — with one deliberate difference. Here application/json only wins
// when it actually carries a schema; a schemaless entry is skipped, INCLUDING
// in the final fallback, because mapping it back to `any` would erase a
// sibling multipart/form-data or octet-stream body that the caller can
// actually use. responseBodyType has no equivalent hazard: its fallback
// returns a hard "Blob" and can never re-enter the JSON branch.
// RequestBody.Content is a map, so an endpoint
// COULD declare more than one content type (e.g. a spec offering both JSON
// and multipart upload for the same operation); a generated TypeScript
// method can only accept one shape for its `body` parameter, so exactly one
// content type must win, and it must win the same way every generation run
// picks it — hence sorting rather than ranging the map directly. Returns ""
// when there is no usable request body at all.
func requestBodyContentType(endpoint *client.Endpoint) string {
	if endpoint.RequestBody == nil || len(endpoint.RequestBody.Content) == 0 {
		return ""
	}

	if key := jsonMediaKey(endpoint.RequestBody.Content, true); key != "" {
		return key
	}

	for _, contentType := range sortedKeys(endpoint.RequestBody.Content) {
		if strings.HasPrefix(contentType, "text/") {
			return contentType
		}
	}

	// Fall back to the first remaining content type, skipping
	// "application/json" — reaching here means the JSON entry exists but
	// carries no schema (`content: {application/json: {}}` is legal
	// OpenAPI), so selecting it would map back to `any` via
	// requestBodyParamType and silently erase a perfectly good
	// multipart/form-data or application/octet-stream sibling. "a" sorts
	// first, so without this skip the schemaless JSON entry wins every
	// mixed-content body.
	keys := sortedKeys(endpoint.RequestBody.Content)
	for _, contentType := range keys {
		if !isJSONMediaType(contentType) {
			return contentType
		}
	}

	// Schemaless application/json really was the only option.
	if len(keys) == 0 {
		return ""
	}

	return keys[0]
}

// requestBodyParamType maps the content type requestBodyContentType selected
// to the TypeScript type of the generated `body` parameter:
// application/json -> the declared schema's type (a real interface/type
// name, or a primitive, so callers get full type safety); multipart/form-data
// -> FormData, the DOM type a caller assembles an upload with (setting a
// Content-Type header for it manually — including a JSON default — breaks
// the request, since the browser/runtime computes the multipart boundary
// only when it sets the header itself; see fetch.ts's executeRequest);
// text/* -> string; anything else (e.g. application/octet-stream, an image
// type, or any other opaque binary content type) -> Blob, the DOM type for an
// opaque byte payload, mirroring responseBodyType's fallback for the same
// reason. Returns "" when hasBodyParam(endpoint) is false; callers must check
// that first.
func (r *RESTGenerator) requestBodyParamType(endpoint *client.Endpoint, spec *client.APISpec) string {
	contentType := requestBodyContentType(endpoint)

	switch {
	case contentType == "":
		return ""
	case isJSONMediaType(contentType):
		media := endpoint.RequestBody.Content[contentType]

		return r.getSchemaTypeName(media.Schema, spec)
	case contentType == "multipart/form-data":
		return "FormData"
	case contentType == "application/x-www-form-urlencoded":
		// URLSearchParams, not Blob: this is the idiomatic DOM type for
		// form-urlencoded, it is a native BodyInit fetch serialises itself
		// (and sets the matching Content-Type for), and it is the most
		// common non-JSON request body in practice. Handing the caller a
		// Blob here would make them hand-encode the pairs themselves.
		return "URLSearchParams"
	case strings.HasPrefix(contentType, "text/"):
		return "string"
	default:
		return "Blob"
	}
}

// endpointLabel returns a short, human-identifiable name for an endpoint, for
// use in a generation-time warning: its OperationID when the spec declares
// one (the common case, and the same identifier the generated method itself
// is named after), or "METHOD path" as a fallback for an endpoint with no
// OperationID at all.
func endpointLabel(endpoint *client.Endpoint) string {
	if endpoint.OperationID != "" {
		return endpoint.OperationID
	}

	return endpoint.Method + " " + endpoint.Path
}

// schemaCodecRef returns the codec table id (see codecs.go) for a JSON
// body/response schema at an endpoint boundary, or "" when none applies.
//
// Two shapes resolve to something real:
//
//   - a direct $ref to a named component schema -- codecs.go's
//     CodecGenerator.Generate walks spec.Schemas (see its top-level loop),
//     registering entries keyed by component schema NAME;
//   - an array wrapping a direct $ref (`{type: array, items: $ref X}`), the
//     single most common OpenAPI "list of X" wire shape. This does NOT come
//     from the same top-level walk -- an endpoint body/response is not
//     itself a named schema -- so codecs.go's
//     registerEndpointArrayBodyCodecs registers a synthetic id for exactly
//     this shape (see arrayRefCodecID), and this function must return that
//     SAME id for the two sides to agree on what to look up.
//
// Anything else -- an inline object, oneOf/anyOf, allOf, or an array of
// anything but a direct $ref (an inline item schema, a nested array, etc.) --
// returns "": there is no codec-table entry for those shapes, and referencing
// a nonexistent id would be silently inert at best.
func schemaCodecRef(schema *client.Schema) string {
	if schema == nil {
		return ""
	}

	if name := refName(schema.Ref); name != "" {
		return name
	}

	if schema.Type == "array" && schema.Items != nil {
		if itemName := refName(schema.Items.Ref); itemName != "" {
			return arrayRefCodecID(itemName)
		}
	}

	return ""
}

// requestBodyCodecRef returns the codec table id (see schemaCodecRef) for an
// endpoint's request body, and a warning to append to RESTGenerator.warnings
// when one is needed.
//
// Only application/json ever gets an id at all: the codecs.go table renames
// JSON object shapes, and executeRequest's encode() call site
// (fetch_client.go) is itself gated to the JSON-serialisation branch only, so
// a codec ref on a FormData/URLSearchParams/Blob/octet-stream body would be
// inert at best -- simplest to never emit it, and never warn about it
// either, for those content types: there is no "declared as renamed but
// isn't" lie for a body whose declared TypeScript type was never
// schema-driven in the first place (FormData, Blob, etc. are fixed DOM
// types, not derived from the schema's shape).
//
// Within application/json, a warning is returned (id "") specifically when
// the body has a resolvable schema that schemaCodecRef could NOT turn into
// an id -- an inline schema, or an array of anything but a direct $ref.
// Silence there would be worse than the wrong-rename bug this fixes: the
// generated `body` parameter is still typed in its camelCase TypeScript
// shape (requestBodyParamType/getSchemaTypeName don't change), so it LOOKS
// renamed at the type level while actually being sent wire-cased and
// unrenamed -- exactly the "never renamed but still typed as if it were"
// failure a silent skip would leave in place.
//
// Package-level, not a *RESTGenerator method, because opsmanifest.go emits
// the SAME id into OperationMeta.bodyCodec so the runtime's generic
// `HTTPClient#request` caller applies the identical codec the typed method
// does. Two resolvers would be two answers to "which codec encodes this
// body", and the runtime would silently pick the other one. The warning
// return is the caller's to surface: only rest.go appends it to
// RESTGenerator.warnings, so the manifest reusing this cannot double-report.
func requestBodyCodecRef(endpoint *client.Endpoint) (id string, warning string) {
	contentType := requestBodyContentType(endpoint)
	if !isJSONMediaType(contentType) {
		return "", ""
	}

	media := endpoint.RequestBody.Content[contentType]
	if media == nil || media.Schema == nil {
		return "", ""
	}

	if ref := schemaCodecRef(media.Schema); ref != "" {
		return ref, ""
	}

	return "", fmt.Sprintf(
		"endpoint %q: request body is application/json but its schema is not a direct $ref (or an array of one) to a named component schema -- the generated body parameter is still declared in its camelCase TypeScript shape, but it will be sent wire-cased, unrenamed, because there is no codec-table entry to encode it with",
		endpointLabel(endpoint))
}

// responseCodecRef returns the codec table id (see schemaCodecRef) for an
// endpoint's response, and a warning to append to RESTGenerator.warnings when
// one is needed.
//
// generateReturnType unions every 2xx response into one TypeScript type, but
// decode() is applied unconditionally by executeRequest's JSON branch
// regardless of which status code the server actually returned — there is no
// per-call information about which 2xx a given response is at the point
// decode() runs. That makes a SINGLE codec id safe only when every JSON 2xx
// response in the set agrees on it:
//
//   - a 2xx with no content (e.g. a 202 ack) contributes nothing to check —
//     it can never reach the JSON decode branch at all, so it needs no
//     warning either;
//   - a 2xx whose content is JSON but has no schema, or isn't JSON at all
//     (text/*, Blob), also contributes nothing and needs no warning — decode()
//     never runs for those response shapes either (see fetch_client.go's
//     content-type branching), and their declared TypeScript type was never
//     schema-rename-shaped to begin with;
//   - a 2xx whose JSON schema resolves to no codec id at all (an inline
//     schema, or an array of anything but a direct $ref) returns a warning
//     immediately — bailing out entirely rather than risk decoding some
//     OTHER status's differently-shaped response through an unrelated named
//     schema's codec;
//   - two DIFFERENT resolved ids across the 2xx set (e.g. 200 -> "User",
//     201 -> "Team") resolve to a union of them, in status order
//     (responseUnionCodecID). decode() still cannot see the status, but the
//     runtime's undiscriminated union picks the member whose required fields
//     the value carries, so each status decodes as its own schema. The codec
//     table registers the union and warns when a member has no required
//     fields to be told apart by (registerEndpointResponseUnions).
//
// The warning path matters for the same reason requestBodyCodecRef's does:
// generateReturnType's declared union still promises a renamed shape
// (`Promise<types.User | types.Team>`), so silently emitting no
// responseCodec at all would leave that promise looking honored at the type
// level while nothing actually renames the value at runtime.
//
// Responses is a map[int]*client.Response, so status codes are collected and
// sorted before iterating, matching generateReturnType's own determinism
// requirement (ranging the map directly would make the emitted output
// non-deterministic across runs).
//
// Package-level for the same reason requestBodyCodecRef is: opsmanifest.go
// emits this id into OperationMeta.responseCodec, and the runtime decoding a
// response through a DIFFERENT codec than the typed method would is exactly
// the contradiction between a generated client and its own generated types
// this function is now shared to prevent.
func responseCodecRef(endpoint *client.Endpoint) (id string, warning string) {
	codes := make([]int, 0, len(endpoint.Responses))

	for code := range endpoint.Responses {
		if code >= 200 && code < 300 {
			codes = append(codes, code)
		}
	}

	sort.Ints(codes)

	refs := make([]string, 0, len(codes))
	seen := make(map[string]bool, len(codes))

	for _, code := range codes {
		resp := endpoint.Responses[code]
		if resp == nil || len(resp.Content) == 0 {
			continue
		}

		media, ok := resp.Content[jsonMediaKey(resp.Content, false)]
		if !ok || media == nil || media.Schema == nil {
			continue
		}

		name := schemaCodecRef(media.Schema)
		if name == "" {
			return "", fmt.Sprintf(
				"endpoint %q: response status %d is application/json but its schema is not a direct $ref (or an array of one) to a named component schema -- the declared return type is still a renamed-shaped TypeScript type, but this response will never actually be decoded",
				endpointLabel(endpoint), code)
		}

		if !seen[name] {
			seen[name] = true

			refs = append(refs, name)
		}
	}

	return responseUnionCodecID(refs), ""
}

// responseUnionCodecID is the codec id for a response that is one of refs,
// in status order: the single ref itself, or a synthetic union id.
//
// "|" cannot appear in an OpenAPI component schema name, so the union id
// never collides with a real schema's own entry.
func responseUnionCodecID(refs []string) string {
	return strings.Join(refs, "|")
}

// generateParameters generates method parameters. Query and header parameters
// are always emitted as optional, so required parameters (path params and a
// required body) are grouped first to avoid an optional-before-required
// signature, which is a TypeScript error.
func (r *RESTGenerator) generateParameters(endpoint client.Endpoint, spec *client.APISpec) string {
	params := r.methodParams(endpoint, spec)
	parts := make([]string, 0, len(params))

	for _, p := range params {
		if p.Optional {
			parts = append(parts, p.Name+"?: "+p.TSType)

			continue
		}

		parts = append(parts, p.Name+": "+p.TSType)
	}

	return strings.Join(parts, ", ")
}

// MethodParam is one parameter of a generated method, in call order.
type MethodParam struct {
	// Name is the TypeScript identifier.
	Name string

	// TSType is the declared type, already carrying "| undefined" where the
	// spec made the parameter optional.
	TSType string

	// Optional marks the parameter as declared with "?".
	Optional bool
}

// methodParams returns a method's parameters in the order they are emitted.
//
// Extracted so that anything generating a *call* to these methods — the React
// Query hooks, in particular — derives the argument order from the same place
// the signature does. Two implementations of this ordering would drift, and
// the drift would be silent: passing a limit where an id is expected still
// compiles when both are strings.
//
// Query and header parameters are always emitted optional, so required
// parameters (path params and a required body) are grouped first to avoid an
// optional-before-required signature, which is a TypeScript error.
func (r *RESTGenerator) methodParams(endpoint client.Endpoint, spec *client.APISpec) []MethodParam {
	var required []MethodParam

	var optional []MethodParam

	for _, param := range endpoint.PathParams {
		required = append(required, MethodParam{
			Name:   r.toTSParamName(param.Name),
			TSType: r.schemaToTSType(param.Schema, spec),
		})
	}

	var optionalBody *MethodParam

	if r.hasBodyParam(&endpoint) {
		typeName := r.requestBodyParamType(&endpoint, spec)

		if endpoint.RequestBody.Required {
			required = append(required, MethodParam{Name: "body", TSType: typeName})
		} else {
			optionalBody = &MethodParam{Name: "body", TSType: typeName, Optional: true}
		}
	}

	appendOptional := func(params []client.Parameter) {
		for _, param := range params {
			tsType := r.schemaToTSType(param.Schema, spec)
			if !param.Required {
				tsType += " | undefined"
			}

			optional = append(optional, MethodParam{
				Name:     r.toTSParamName(param.Name),
				TSType:   tsType,
				Optional: true,
			})
		}
	}

	appendOptional(endpoint.QueryParams)
	appendOptional(endpoint.HeaderParams)

	if optionalBody != nil {
		optional = append(optional, *optionalBody)
	}

	return append(required, optional...)
}

// generateReturnType generates the return type for an endpoint by unioning
// the body type of every declared 2xx response (not just 200/201 JSON), and
// reports whether that union includes a "void" member (i.e. whether the
// endpoint declares at least one no-content 2xx response, or none at all).
//
// The second return value exists so callers that need to know "can a
// legitimate response for this endpoint have no body" don't have to
// re-derive it by substring-searching the joined type string for "void" —
// a schema legitimately named something containing "void" (e.g. a type
// called "Avoidance") would false-positive a naive `strings.Contains`. This
// drives generateMethodBody's `allowEmptyBody` flag: fetch_client.go's
// executeRequest only converts an empty body to `undefined` when the spec
// actually declared a no-content 2xx for that call; otherwise an empty body
// is parsed as the type normally would (e.g. "" for text/plain, a
// zero-byte Blob for a binary body, a thrown SyntaxError for JSON) — see
// executeRequest's own comment for why unconditional empty-to-undefined
// conversion was wrong.
//
// Responses is a map[int]*client.Response, so the status codes are collected
// and sorted before iterating — ranging the map directly would make the
// union's member order (and therefore the generated file's bytes)
// non-deterministic across runs.
//
// Non-2xx responses (including Endpoint.DefaultError) are deliberately
// excluded: they describe the shape of a thrown error, not a resolved
// value — handleErrorResponse in fetch_client.go throws before the "Parse
// response" step ever runs, so a 4xx/5xx/default body never flows through
// the Promise<T> this function types.
func (r *RESTGenerator) generateReturnType(endpoint client.Endpoint, spec *client.APISpec) (string, bool) {
	codes := make([]int, 0, len(endpoint.Responses))

	for code := range endpoint.Responses {
		if code >= 200 && code < 300 {
			codes = append(codes, code)
		}
	}

	sort.Ints(codes)

	var types []string

	seen := make(map[string]bool, len(codes))
	hasVoid := false

	for _, code := range codes {
		for _, t := range r.responseBodyTypes(endpoint.Responses[code], spec) {
			if t == "void" {
				hasVoid = true
			}

			if !seen[t] {
				seen[t] = true

				types = append(types, t)
			}
		}
	}

	if len(types) == 0 {
		// No 2xx responses declared at all (e.g. only a default error). The
		// success shape is entirely unspecified, so treat an empty body as
		// legitimate rather than as something to parse against a type nobody
		// declared.
		return "void", true
	}

	return strings.Join(types, " | "), hasVoid
}

// responseBodyType maps a single response's declared content to a TypeScript
// type, by the content-type rule fetch.ts decodes with: JSON first
// (application/json, text/json or any +json type, picked by jsonMediaKey; a
// schema resolves to a concrete type, or falls back through schemaToTSType —
// which is also where a "binary" format wins over a JSON content-type on a
// contradictory schema, matching the precedence formatTSType already
// establishes for object properties; a schemaless one is `any`), then any text
// type (isTextMediaType) -> string, then any other media type -> Blob (the DOM
// type for an opaque body such as a file download). A response with no Content
// at all contributes "void".
func (r *RESTGenerator) responseBodyType(resp *client.Response, spec *client.APISpec) string {
	if resp == nil || len(resp.Content) == 0 {
		return "void"
	}

	if key := jsonMediaKey(resp.Content, true); key != "" {
		return r.getSchemaTypeName(resp.Content[key].Schema, spec)
	}

	// A schemaless JSON entry is still parsed as JSON by fetch.ts, so Blob
	// would be a type the runtime never returns.
	if jsonMediaKey(resp.Content, false) != "" {
		return "any"
	}

	if slices.ContainsFunc(sortedKeys(resp.Content), isTextMediaType) {
		return "string"
	}

	return "Blob"
}

// responseBodyTypes is responseBodyType for a response that may declare file
// downloads under media types the content-type rule would otherwise read as
// JSON or text (binaryResponseKeys). Those entries resolve to the Blob
// executeRequest returns for them, beside whatever the remaining entries
// resolve to as before. A response that declares none has exactly the one
// member responseBodyType gives it, so its method is generated as it always
// was.
func (r *RESTGenerator) responseBodyTypes(resp *client.Response, spec *client.APISpec) []string {
	keys := binaryResponseKeys(resp, spec)
	if len(keys) == 0 {
		return []string{r.responseBodyType(resp, spec)}
	}

	rest := &client.Response{Content: make(map[string]*client.MediaType, len(resp.Content))}
	for contentType, media := range resp.Content {
		if !slices.Contains(keys, contentType) {
			rest.Content[contentType] = media
		}
	}

	if len(rest.Content) == 0 {
		return []string{"Blob"}
	}

	if t := r.responseBodyType(rest, spec); t != "Blob" {
		return []string{t, "Blob"}
	}

	return []string{"Blob"}
}

// binaryResponseKeys returns, sorted, the content-type keys of one response
// that declare a file download (isBinarySchema) under a media type fetch.ts's
// content-type rule would otherwise decode: JSON (isJSONMediaType) or text
// (isTextMediaType). An XLIFF or CSV export is the case this exists for. A
// download under an opaque type is not listed, since the rule already returns
// it as a Blob.
func binaryResponseKeys(resp *client.Response, spec *client.APISpec) []string {
	if resp == nil {
		return nil
	}

	var keys []string

	for _, contentType := range sortedKeys(resp.Content) {
		media := resp.Content[contentType]
		if media == nil || !isBinarySchema(media.Schema, spec) {
			continue
		}

		if isJSONMediaType(contentType) || isTextMediaType(contentType) {
			keys = append(keys, contentType)
		}
	}

	return keys
}

// binaryResponseMediaTypes is binaryResponseKeys across every 2xx response of
// an endpoint, as sorted, deduplicated media type essences: what the generated
// method and the operation manifest hand executeRequest as
// RequestConfig.binaryResponseTypes. executeRequest compares the essence of
// the response's Content-Type against it and returns the body as the Blob it
// read, before the JSON and text branches. Empty, and so never emitted, for an
// endpoint that declares no such download; every such client is generated
// byte for byte as it was before the field existed.
func binaryResponseMediaTypes(endpoint *client.Endpoint, spec *client.APISpec) []string {
	seen := map[string]bool{}

	for code, resp := range endpoint.Responses {
		if code < 200 || code >= 300 {
			continue
		}

		for _, contentType := range binaryResponseKeys(resp, spec) {
			seen[mediaEssence(contentType)] = true
		}
	}

	return sortedKeys(seen)
}

// anyBinaryResponse reports whether any operation declares a download
// binaryResponseMediaTypes lists, which is the only case fetch.ts and
// OperationMeta declare binaryResponseTypes.
func anyBinaryResponse(spec *client.APISpec) bool {
	for i := range spec.Endpoints {
		if len(binaryResponseMediaTypes(&spec.Endpoints[i], spec)) > 0 {
			return true
		}
	}

	return false
}

// isBinarySchema reports whether a schema is a binary string: format binary,
// with type string or no type, directly or through component references.
// OpenAPI 3.1's contentMediaType and contentEncoding would say the same, but
// the IR does not carry them.
func isBinarySchema(schema *client.Schema, spec *client.APISpec) bool {
	seen := map[string]bool{}

	for schema != nil && schema.Ref != "" {
		if seen[schema.Ref] || spec == nil {
			return false
		}

		seen[schema.Ref] = true
		schema = spec.ResolveSchemaRef(schema.Ref)
	}

	return schema != nil && schema.Format == "binary" && (schema.Type == "" || schema.Type == "string")
}

// generatePathExpression generates the path expression with parameters.
//
// The path is specification text placed inside a template literal, so its
// backticks, backslashes and "${" are escaped first: a path key containing
// "`+(globalThis.X=1)+`" otherwise closed the literal and ran on every call.
// Placeholders are escaped the same way before they are looked up, so they
// still match the escaped path.
func (r *RESTGenerator) generatePathExpression(endpoint client.Endpoint) string {
	path := escapeTemplateLiteral(endpoint.Path)

	// Replace path parameters with template literals
	for _, param := range endpoint.PathParams {
		paramName := r.toTSParamName(param.Name)
		placeholder := escapeTemplateLiteral(fmt.Sprintf("{%s}", param.Name))
		// Path segments must be escaped: an unencoded '/' or '?' in a value
		// silently changes which route the request reaches.
		path = strings.ReplaceAll(path, placeholder, "${encodeURIComponent(String("+paramName+"))}")
	}

	return fmt.Sprintf("`%s`", path)
}

// getSchemaTypeName gets the type name for a schema.
func (r *RESTGenerator) getSchemaTypeName(schema *client.Schema, spec *client.APISpec) string {
	if schema == nil {
		return "any"
	}

	if schema.Ref != "" {
		parts := strings.Split(schema.Ref, "/")

		// Types are imported under the `types` namespace (see the file header
		// `import * as types from './types'`), so referenced types must be
		// qualified to resolve.
		return "types." + parts[len(parts)-1]
	}

	return r.schemaToTSType(schema, spec)
}

// schemaToTSType converts a schema to TypeScript type.
func (r *RESTGenerator) schemaToTSType(schema *client.Schema, spec *client.APISpec) string {
	if schema == nil {
		return "any"
	}

	if schema.Ref != "" {
		parts := strings.Split(schema.Ref, "/")

		return "types." + parts[len(parts)-1]
	}

	// Enum wins over format for the same reason as generator.go's
	// schemaToTSType: the enum lists the exact permitted literal values,
	// which is more specific than a format hint on the base type.
	//
	// NOTE: unlike generator.go's schemaToTSType, this implementation does not
	// handle schema.Nullable anywhere (pre-existing behaviour, not addressed
	// here), so neither the enum branch below nor the format branch appends
	// " | null".
	if et := enumTSType(schema); et != "" {
		return et
	}

	if ft := formatTSType(schema); ft != "" {
		return ft
	}

	switch schema.Type {
	case "string":
		return "string"
	case "integer", "number":
		return "number"
	case "boolean":
		return "boolean"
	case "array":
		if schema.Items != nil {
			return tsArrayType(r.schemaToTSType(schema.Items, spec))
		}

		return "any[]"
	case "object":
		return "Record<string, any>"
	}

	return "any"
}

// toTSParamName converts a parameter name to TypeScript naming convention (camelCase).
//
// The camelCased name is reduced to identifier characters because it is
// printed as a function parameter: a query parameter named
// "q'] = (globalThis.X=1); y['z" otherwise reached the signature and the body
// as code. A name with nothing usable left becomes "param".
func (r *RESTGenerator) toTSParamName(name string) string {
	value := tsIdent(r.toCamelCase(name))
	if value == "" {
		return "param"
	}

	switch value {
	case "class", "default", "delete", "export", "extends", "function", "import", "new", "return", "super", "switch", "throw", "typeof", "var", "const", "let", "in", "instanceof", "for", "while", "if", "else", "try", "catch", "finally", "with", "yield", "await", "enum", "implements", "interface", "package", "private", "protected", "public", "static", "break", "case", "continue", "debugger", "do", "void", "null", "true", "false":
		return value + "Param"
	default:
		return value
	}
}

// toCamelCase converts a string to camelCase.
func (r *RESTGenerator) toCamelCase(s string) string {
	return toCamel(s)
}
