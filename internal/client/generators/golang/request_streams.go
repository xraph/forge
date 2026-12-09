package golang

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/xraph/forge/internal/client"
)

// RequestStreamGenerator emits request_streams.go: one method per
// spec.RequestStreams entry, each sending its operation like a REST call and
// yielding the response body's server-sent events as an iter.Seq2.
//
// A request stream is neither a REST call (its body never finishes) nor an
// SSE channel client (an EventSource can only GET a fixed URL), so it gets
// its own file and its own small runtime, shared by every stream in the spec.
type RequestStreamGenerator struct {
	typesGen *TypesGenerator
	restGen  *RESTGenerator
}

// NewRequestStreamGenerator creates a new request stream generator.
func NewRequestStreamGenerator() *RequestStreamGenerator {
	return &RequestStreamGenerator{
		typesGen: NewTypesGenerator(),
		restGen:  NewRESTGenerator(),
	}
}

// Generate renders request_streams.go, returning warnings for event names
// that cannot be given a constant of their own.
func (g *RequestStreamGenerator) Generate(spec *client.APISpec, config client.GeneratorConfig) (string, []string) {
	var (
		body     strings.Builder
		warnings []string
	)

	body.WriteString(requestStreamRuntimeTemplate)

	needsOptionalBody := false

	for _, rs := range spec.RequestStreams {
		events, eventWarnings := g.generateEvents(rs, spec)
		warnings = append(warnings, eventWarnings...)

		body.WriteString(events)

		method, optionalBody := g.generateMethod(rs, spec)
		needsOptionalBody = needsOptionalBody || optionalBody

		body.WriteString(method)
		body.WriteString("\n")
	}

	if needsOptionalBody {
		body.WriteString(optionalStreamBodyTemplate)
	}

	bodyStr := body.String()

	var buf strings.Builder

	fmt.Fprintf(&buf, "package %s\n\n", config.PackageName)

	buf.WriteString("import (\n")
	buf.WriteString("\t\"bufio\"\n\t\"bytes\"\n\t\"context\"\n\t\"encoding/json\"\n\t\"fmt\"\n\t\"io\"\n\t\"iter\"\n\t\"mime\"\n\t\"net/http\"\n")

	// Only a stream with path or query parameters reaches net/url.
	if strings.Contains(bodyStr, "url.") {
		buf.WriteString("\t\"net/url\"\n")
	}

	buf.WriteString("\t\"strconv\"\n\t\"strings\"\n\t\"time\"\n")
	buf.WriteString(")\n\n")

	buf.WriteString(bodyStr)

	return buf.String(), warnings
}

// generateMethod renders one stream's method. It reports whether the method
// passes an optional body through optionalStreamBody.
func (g *RequestStreamGenerator) generateMethod(rs client.RequestStream, spec *client.APISpec) (string, bool) {
	var buf strings.Builder

	ep := rs.Endpoint
	methodName := g.restGen.generateMethodName(ep)
	method := strings.ToUpper(ep.Method)

	if method == "" {
		method = "GET"
	}

	buf.WriteString(goComment(strings.TrimRight(methodName+" "+ep.Summary, " ")))

	if ep.Description != "" {
		buf.WriteString("//\n")
		buf.WriteString(goComment(ep.Description))
	}

	buf.WriteString("//\n")
	buf.WriteString(goComment(fmt.Sprintf("It sends %s %s and yields the server-sent events of the response.\n"+
		"Each range over the result sends the request again. Break out of the\nloop or cancel ctx to end the stream.",
		method, ep.Path)))

	if ep.Deprecated {
		buf.WriteString("//\n// Deprecated: This endpoint is deprecated\n")
	}

	// The variadic options must not share a name with a parameter.
	optsName := "opts"

	for _, p := range slices.Concat(ep.PathParams, ep.QueryParams) {
		if g.restGen.toGoParamName(p.Name) == optsName {
			optsName = "streamOpts"
		}
	}

	params := g.restGen.generateParameters(ep, spec)

	fmt.Fprintf(&buf, "func (c *Client) %s(ctx context.Context", methodName)

	if params != "" {
		buf.WriteString(", " + params)
	}

	fmt.Fprintf(&buf, ", %s ...StreamOption) iter.Seq2[StreamFrame, error] {\n", optsName)
	fmt.Fprintf(&buf, "\tpath := %s\n", g.restGen.generatePathExpression(ep))

	if len(ep.QueryParams) > 0 {
		buf.WriteString("\tq := url.Values{}\n")

		for _, param := range ep.QueryParams {
			paramName := g.restGen.toGoParamName(param.Name)
			if param.Required {
				fmt.Fprintf(&buf, "\tq.Set(%s, fmt.Sprint(%s))\n", strconv.Quote(param.Name), paramName)
			} else {
				fmt.Fprintf(&buf, "\tif %s != nil {\n", paramName)
				fmt.Fprintf(&buf, "\t\tq.Set(%s, fmt.Sprint(*%s))\n", strconv.Quote(param.Name), paramName)
				buf.WriteString("\t}\n")
			}
		}

		buf.WriteString("\tif len(q) > 0 {\n")
		buf.WriteString("\t\tpath += \"?\" + q.Encode()\n")
		buf.WriteString("\t}\n")
	}

	// generateParameters declares req exactly when there is a JSON body.
	bodyExpr, optional := "nil", false

	if ep.RequestBody != nil {
		if media, ok := ep.RequestBody.Content["application/json"]; ok && media.Schema != nil {
			if ep.RequestBody.Required {
				bodyExpr = "req"
			} else {
				// A nil pointer in an interface is not a nil interface, and
				// would be sent as the JSON body "null".
				bodyExpr, optional = "optionalStreamBody(req)", true
			}
		}
	}

	fmt.Fprintf(&buf, "\n\treturn c.openRequestStream(ctx, %s, path, %s, %s)\n", strconv.Quote(method), bodyExpr, optsName)
	buf.WriteString("}\n")

	return buf.String(), optional
}

// generateEvents renders the stream's event names as untyped string
// constants, so they compare directly with StreamFrame.Event, and an alias
// naming the payload type of each event whose schema is a named component.
func (g *RequestStreamGenerator) generateEvents(rs client.RequestStream, spec *client.APISpec) (string, []string) {
	if len(rs.EventSchemas) == 0 {
		return "", nil
	}

	methodName := g.restGen.generateMethodName(rs.Endpoint)

	var (
		consts   strings.Builder
		aliases  strings.Builder
		warnings []string
		taken    = map[string]string{}
	)

	// Sorted: EventSchemas is a map and this text goes straight into the file.
	for _, name := range slices.Sorted(maps.Keys(rs.EventSchemas)) {
		suffix := g.typesGen.toGoFieldName(name)

		if owner, clash := taken[suffix]; clash {
			warnings = append(warnings, fmt.Sprintf(
				"request stream %s: events %q and %q both map to the Go name %s; %q has no constant",
				methodName, owner, name, suffix, name))

			continue
		}

		taken[suffix] = name

		fmt.Fprintf(&consts, "\t%sEvent%s = %s\n", methodName, suffix, strconv.Quote(name))

		schema := rs.EventSchemas[name]
		if schema == nil || schema.Ref == "" {
			continue
		}

		// Only a schema types.go declares can be aliased; pointing at any
		// other name would not compile.
		typeName := g.typesGen.extractRefName(schema.Ref)
		if _, ok := spec.Schemas[typeName]; !ok {
			continue
		}

		fmt.Fprintf(&aliases, "// %s%sPayload is the payload of a %s frame; decode it with DecodeStreamFrame.\n",
			methodName, suffix, goInlineComment(name))
		fmt.Fprintf(&aliases, "type %s%sPayload = %s\n\n", methodName, suffix, typeName)
	}

	var buf strings.Builder

	fmt.Fprintf(&buf, "// Events of the %s stream, as they appear in StreamFrame.Event.\n", methodName)
	buf.WriteString("const (\n")
	buf.WriteString(consts.String())
	buf.WriteString(")\n\n")
	buf.WriteString(aliases.String())

	return buf.String(), warnings
}

const optionalStreamBodyTemplate = `
// optionalStreamBody turns a nil optional body into no body at all.
func optionalStreamBody[T any](v *T) any {
	if v == nil {
		return nil
	}

	return v
}
`

// requestStreamRuntimeTemplate is the runtime every request stream method
// calls into. It reuses client.go's buildURL, addAuth and configuration
// error, and errors.go's APIError, so auth and failures look exactly like a
// REST call's.
const requestStreamRuntimeTemplate = `// StreamFrame is one server-sent event read from a request stream.
//
// Data is the frame's raw data, several data lines joined by "\n"; it is
// never JSON-decoded (see DecodeStreamFrame). Event and ID are empty when the
// frame carried no such field. Retry is the reconnection delay the frame
// asked for, in milliseconds, or zero when it asked for none.
type StreamFrame struct {
	Event string
	Data  string
	ID    string
	Retry int
}

// StreamOption configures one request stream call.
type StreamOption func(*streamOptions)

type streamOptions struct {
	lastEventID string
}

// WithLastEventID sends Last-Event-ID, so the server can resume the stream
// after the frame with that id. The runtime never reconnects on its own: to
// resume, call the method again with the last ID you saw.
func WithLastEventID(id string) StreamOption {
	return func(o *streamOptions) { o.lastEventID = id }
}

// DecodeStreamFrame decodes a frame's data as JSON into T.
func DecodeStreamFrame[T any](frame StreamFrame) (T, error) {
	var v T
	if err := json.Unmarshal([]byte(frame.Data), &v); err != nil {
		return v, fmt.Errorf("decode %q frame: %w", frame.Event, err)
	}

	return v, nil
}

// maxStreamLineBytes bounds one line of a stream, so a server that never
// ends a line cannot grow the buffer without limit.
const maxStreamLineBytes = 16 << 20

// openRequestStream sends one request stream call each time the result is
// ranged over and yields the response's frames. A failure to start the
// stream, or to read it, is yielded once as the error and ends the sequence.
func (c *Client) openRequestStream(ctx context.Context, method, path string, body any, opts []StreamOption) iter.Seq2[StreamFrame, error] {
	return func(yield func(StreamFrame, error) bool) {
		var o streamOptions

		for _, opt := range opts {
			if opt != nil {
				opt(&o)
			}
		}

		streamCtx, cancel := context.WithCancel(ctx)
		defer cancel()

		resp, err := c.startRequestStream(streamCtx, cancel, method, path, body, o)
		if err != nil {
			yield(StreamFrame{}, err)

			return
		}

		defer resp.Body.Close()

		stopped, err := readStreamFrames(resp.Body, yield)
		if stopped || err == nil {
			return
		}

		if ctxErr := ctx.Err(); ctxErr != nil {
			yield(StreamFrame{}, ctxErr)

			return
		}

		yield(StreamFrame{}, fmt.Errorf("read stream: %w", err))
	}
}

// startRequestStream sends the request and checks the response is a stream.
//
// The client's timeout bounds the wait for the response headers only.
// http.Client.Timeout covers reading the whole body as well, which would cut
// an open stream off part way through, so the request is sent without it and
// ctx is canceled instead if the headers do not arrive in time. Requests are
// never retried: a stream is not safe to replay.
func (c *Client) startRequestStream(ctx context.Context, cancel context.CancelFunc, method, path string, body any, o streamOptions) (*http.Response, error) {
	if c.configurationError != nil {
		return nil, c.configurationError
	}

	var reqBody io.Reader

	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal request body: %w", err)
		}

		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.buildURL(path), reqBody)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Cache-Control", "no-cache")

	if o.lastEventID != "" {
		req.Header.Set("Last-Event-ID", o.lastEventID)
	}

	c.addAuth(req)

	opPath, _, _ := strings.Cut(path, "?")

	httpClient := *c.httpClient
	httpClient.Timeout = 0

	var timer *time.Timer
	if timeout := c.httpClient.Timeout; timeout > 0 {
		timer = time.AfterFunc(timeout, cancel)
	}

	resp, err := httpClient.Do(req)
	if timer != nil && !timer.Stop() {
		if err == nil {
			resp.Body.Close()
		}

		return nil, fmt.Errorf("%s %s: no response within %s: %w", method, opPath, c.httpClient.Timeout, context.DeadlineExceeded)
	}

	if err != nil {
		return nil, fmt.Errorf("do request: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()

		return nil, streamStatusError(resp, method, opPath)
	}

	contentType := resp.Header.Get("Content-Type")
	if mediaType, _, _ := mime.ParseMediaType(contentType); mediaType != "text/event-stream" {
		resp.Body.Close()

		return nil, fmt.Errorf("%s %s: expected a text/event-stream response, got %q", method, opPath, contentType)
	}

	return resp, nil
}

// streamStatusError builds the APIError for a stream that was refused. Its
// message is the body's JSON "message", else its JSON "error", else the body
// text, else the method, path and status.
func streamStatusError(resp *http.Response, method, path string) error {
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))

	apiErr := &APIError{StatusCode: resp.StatusCode}

	var payload map[string]any
	if json.Unmarshal(data, &payload) == nil {
		apiErr.Details = payload

		if code, ok := payload["code"].(string); ok {
			apiErr.Code = code
		}

		for _, key := range []string{"message", "error"} {
			if text, ok := payload[key].(string); ok && text != "" {
				apiErr.Message = text

				return apiErr
			}
		}
	}

	if text := strings.TrimSpace(string(data)); text != "" {
		apiErr.Message = text

		return apiErr
	}

	apiErr.Message = fmt.Sprintf("%s %s: %d", method, path, resp.StatusCode)

	return apiErr
}

// readStreamFrames parses r as server-sent events, as the HTML standard
// specifies them, and yields each frame. Lines end with "\n", "\r\n" or "\r";
// a line starting with ":" is a comment; a blank line dispatches the frame,
// but only when it has a data line; an unfinished frame at the end of the
// stream is dropped. It reports whether yield stopped the stream, and any
// read error other than the end of the stream.
func readStreamFrames(r io.Reader, yield func(StreamFrame, error) bool) (bool, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 4096), maxStreamLineBytes)
	scanner.Split(splitStreamLines())

	var (
		frame   StreamFrame
		data    strings.Builder
		hasData bool
		first   = true
	)

	for scanner.Scan() {
		line := scanner.Text()

		if first {
			first = false
			line = strings.TrimPrefix(line, "\ufeff")
		}

		if line == "" {
			if hasData {
				frame.Data = data.String()
				if !yield(frame, nil) {
					return true, nil
				}
			}

			frame = StreamFrame{}
			data.Reset()
			hasData = false

			continue
		}

		if line[0] == ':' {
			continue
		}

		field, value, found := strings.Cut(line, ":")
		if found {
			value = strings.TrimPrefix(value, " ")
		}

		switch field {
		case "event":
			frame.Event = value
		case "data":
			if hasData {
				data.WriteByte('\n')
			}

			data.WriteString(value)
			hasData = true
		case "id":
			if !strings.ContainsRune(value, 0) {
				frame.ID = value
			}
		case "retry":
			if value != "" && strings.Trim(value, "0123456789") == "" {
				if ms, err := strconv.Atoi(value); err == nil {
					frame.Retry = ms
				}
			}
		}
	}

	return false, scanner.Err()
}

// splitStreamLines splits on "\n", "\r\n" and a lone "\r". A "\r" ends its
// line at once, so a stream that uses bare carriage returns is not held back
// waiting for the next byte; a "\n" arriving right after it is then skipped.
func splitStreamLines() bufio.SplitFunc {
	afterCR := false

	// The skipped "\n" is consumed together with the line after it: at the
	// end of the input a Scanner stops at the first call that yields no
	// token, so skipping it on its own would lose every line still buffered.
	// State changes only when input is consumed, because a call that asks
	// for more data is repeated on the same bytes.
	return func(data []byte, atEOF bool) (int, []byte, error) {
		start := 0
		if afterCR && len(data) > 0 && data[0] == '\n' {
			start = 1
		}

		for i := start; i < len(data); i++ {
			switch data[i] {
			case '\n':
				afterCR = false

				return i + 1, data[start:i], nil
			case '\r':
				afterCR = true

				return i + 1, data[start:i], nil
			}
		}

		if start == 1 {
			afterCR = false

			return 1, nil, nil
		}

		if atEOF {
			// An unterminated last line cannot complete a frame.
			return len(data), nil, nil
		}

		return 0, nil, nil
	}
}

`
