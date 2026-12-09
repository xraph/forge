package router

import (
	"encoding/json"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// openAPIGenerator generates OpenAPI 3.1.0 specifications from a router.
type openAPIGenerator struct {
	config      OpenAPIConfig
	router      Router
	container   any    // DI container (optional)
	httpAddress string // HTTP server address for automatic localhost server
	schemas     *schemaGenerator

	// mu serialises generation and guards the cache below.
	//
	// Building a document writes into the schema generator's maps -- the
	// component map, the $ref index, the name registry -- all of which are
	// shared across calls. Two callers at once therefore raced on plain Go
	// maps, and a concurrent map write is a fatal error, not a panic: no
	// recover() sees it and the process dies. The spec is served over HTTP, so
	// two simultaneous requests for it were enough to take a server down.
	mu sync.Mutex
	// cached is the last document built, and cachedRev the route-table
	// revision it was built from. The spec is a pure function of the routes and
	// the config, so while the revision holds, the same document is still
	// correct -- and regenerating it per request was pure waste besides.
	cached    *OpenAPISpec
	cachedRev uint64
	cachedOK  bool
}

// newOpenAPIGenerator creates a new OpenAPI generator.
func newOpenAPIGenerator(config OpenAPIConfig, router Router, container any, httpAddress string) *openAPIGenerator {
	// Set defaults
	if config.OpenAPIVersion == "" {
		config.OpenAPIVersion = "3.1.0"
	}

	if config.UIPath == "" {
		config.UIPath = "/swagger"
	}

	if config.SpecPath == "" {
		config.SpecPath = "/openapi.json"
	}

	// Create components map that will be shared with schema generator
	// This allows the generator to register nested struct types as components
	componentsSchemas := make(map[string]*Schema)

	return &openAPIGenerator{
		config:      config,
		router:      router,
		container:   container,
		httpAddress: httpAddress,
		schemas:     newSchemaGenerator(componentsSchemas, nil), // Logger will be set via setLogger if available
	}
}

// Generate returns the OpenAPI specification for the router's current routes.
//
// The returned document is shared between callers and must be treated as
// read-only; mutating it corrupts every other holder's copy.
func (g *openAPIGenerator) Generate() (*OpenAPISpec, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	// Read the revision before generating, not after. If a route is registered
	// while this call runs, the document may or may not include it, but it is
	// tagged with the older revision and so the next call rebuilds.
	rev, versioned := currentRouteRevision(g.router)

	if versioned && g.cachedOK && g.cachedRev == rev {
		return g.cached, nil
	}

	spec, err := g.generate()
	if err != nil {
		return nil, err
	}

	if versioned {
		g.cached, g.cachedRev, g.cachedOK = spec, rev, true
	}

	return spec, nil
}

// currentRouteRevision reports the router's route-table revision, and whether
// the router tracks one at all.
func currentRouteRevision(r Router) (uint64, bool) {
	if src, ok := r.(routeRevisionSource); ok {
		return src.routeRevision()
	}

	return 0, false
}

// generate builds the complete OpenAPI specification. The caller holds g.mu.
func (g *openAPIGenerator) generate() (*OpenAPISpec, error) {
	// Start a fresh document: drops the $ref bookkeeping from any previous
	// call while keeping the type registry, so names stay stable across calls.
	g.schemas.beginSpec()

	// Build servers list with automatic localhost server
	servers := g.buildServers()

	spec := &OpenAPISpec{
		OpenAPI: g.config.OpenAPIVersion,
		Info: Info{
			Title:       g.config.Title,
			Description: g.config.Description,
			Version:     g.config.Version,
			Contact:     g.config.Contact,
			License:     g.config.License,
		},
		Servers: servers,
		Paths:   make(map[string]*PathItem),
		Components: &Components{
			Schemas: g.schemas.components, // Use the shared components map
			// Cloned, never aliased. addAuthSecuritySchemes maps.Copy's the auth
			// extension's schemes into this map, so aliasing it wrote them into
			// the caller's config -- and into every document already returned,
			// since they all shared that one map.
			SecuritySchemes: maps.Clone(g.config.Security),
		},
		// Copied for the same reason: a returned document must not share
		// mutable state with the config it was built from.
		Tags:         slices.Clone(g.config.Tags),
		ExternalDocs: g.config.ExternalDocs,
	}

	// Add auth provider security schemes if auth extension is registered
	g.addAuthSecuritySchemes(spec)

	// Process all routes
	routes := g.router.Routes()
	for _, route := range routes {
		if err := g.processRoute(spec, route); err != nil {
			return nil, err
		}
	}

	// Process webhooks
	processWebhooks(spec, routes)

	// Every type is known now, so component names can be settled: types whose
	// bare name nobody else wants keep it, contested ones are qualified.
	g.schemas.finalizeComponentNames()

	// One contest cannot be settled by qualifying anybody: two types pinned to
	// the same explicit name. Shipping that document would hand one endpoint
	// the other type's schema, so it is an error rather than a warning.
	//
	// This runs before the detach below because there is no document to hand
	// back on this path -- cloning first would be work thrown away.
	if err := g.schemas.pinConflictError(); err != nil {
		return nil, err
	}

	// Detach the components map from the generator. Up to here the spec pointed
	// at g.schemas.components directly, so the next generation's beginSpec --
	// which clears that map in place -- would have emptied a document already
	// handed to a caller. The schemas themselves are rebuilt from scratch each
	// time, so a shallow copy is enough to make this document immutable.
	spec.Components.Schemas = maps.Clone(g.schemas.components)

	return spec, nil
}

// buildServers constructs the servers list with automatic localhost server if httpAddress is set.
func (g *openAPIGenerator) buildServers() []OpenAPIServer {
	servers := make([]OpenAPIServer, 0)

	// Add automatic localhost server if httpAddress is set
	if g.httpAddress != "" {
		port := extractPort(g.httpAddress)
		if port != "" {
			localhostServer := OpenAPIServer{
				URL:         "http://localhost:" + port,
				Description: "Development server",
			}
			servers = append(servers, localhostServer)
		}
	}

	// Add configured servers
	servers = append(servers, g.config.Servers...)

	return servers
}

// extractPort extracts the port from an HTTP address like ":8080" or "localhost:8080" or "0.0.0.0:8080".
func extractPort(address string) string {
	// Handle cases like ":8080"
	if len(address) > 0 && address[0] == ':' {
		return address[1:]
	}

	// Handle cases like "localhost:8080" or "0.0.0.0:8080"
	for i := len(address) - 1; i >= 0; i-- {
		if address[i] == ':' {
			return address[i+1:]
		}
	}

	return ""
}

// addAuthSecuritySchemes retrieves security schemes from the auth registry
// and adds them to the OpenAPI spec components.
func (g *openAPIGenerator) addAuthSecuritySchemes(spec *OpenAPISpec) {
	if g.container == nil {
		return
	}

	// Try to get the auth registry from the container
	// We use reflection to avoid direct import of auth extension
	type registryGetter interface {
		Get(name string) (any, error)
	}

	if getter, ok := g.container.(registryGetter); ok {
		// Try to get auth registry
		registryInterface, err := getter.Get("auth:registry")
		if err != nil {
			// Auth extension not registered, skip
			return
		}

		// Use type assertion to call OpenAPISchemes() method
		// The auth registry returns SecurityScheme types from shared package
		type authRegistry interface {
			OpenAPISchemes() map[string]SecurityScheme
		}

		if authReg, ok := registryInterface.(authRegistry); ok {
			schemes := authReg.OpenAPISchemes()

			if spec.Components == nil {
				spec.Components = &Components{
					SecuritySchemes: make(map[string]SecurityScheme),
				}
			}

			if spec.Components.SecuritySchemes == nil {
				spec.Components.SecuritySchemes = make(map[string]SecurityScheme)
			}

			// Merge auth provider security schemes
			maps.Copy(spec.Components.SecuritySchemes, schemes)
		}
	}
}

// processRoute converts a route to an OpenAPI operation.
func (g *openAPIGenerator) processRoute(spec *OpenAPISpec, route RouteInfo) error {
	// Check if route is excluded from OpenAPI
	if exclude, ok := route.Metadata["openapi.exclude"].(bool); ok && exclude {
		return nil // Skip this route
	}

	// Convert path to OpenAPI format (e.g., :param -> {param})
	openAPIPath := ConvertPathToOpenAPIFormat(route.Path)

	// Get or create path item
	pathItem := spec.Paths[openAPIPath]
	if pathItem == nil {
		pathItem = &PathItem{}
		spec.Paths[openAPIPath] = pathItem
	}

	// Create operation
	operation := &Operation{
		Summary:     route.Summary,
		Description: route.Description,
		OperationID: route.Name,
		Tags:        route.Tags,
		Responses:   make(map[string]*Response),
		Parameters:  []Parameter{},
	}

	// Check for unified request schema first
	if unifiedSchema, ok := g.unifiedRequestSchema(route); ok {
		// Use unified extraction
		components, err := extractUnifiedRequestComponents(g.schemas, unifiedSchema)
		if err != nil {
			return err
		}

		// Add parameters from the unified schema, unioned with the three
		// sources the legacy branch consults.
		//
		// Every parameter source is a UNION of the request struct's tags and the
		// route's own metadata, because each knows something the other does not.
		// The struct carries a real type and description for what it tags; the
		// URL template carries every {placeholder} the route has, including ones
		// the struct never mentions; WithQuerySchema and WithHeaderSchema carry
		// parameters declared on the route rather than on the handler's request
		// type. Taking only the struct's is what dropped {tenantId} from the
		// path template, and what dropped WithQuerySchema/WithHeaderSchema
		// entirely, once plain handlers were rerouted through this branch.
		//
		// mergeParameters keys on (in, name) and keeps the first occurrence, so
		// passing the struct's first makes its richer definition win any
		// overlap -- the same rule for all three locations, deliberately.
		operation.Parameters = append(operation.Parameters, mergeParameters(
			components.PathParams,
			g.extractPathParameters(route.Path, route.Metadata),
		)...)
		operation.Parameters = append(operation.Parameters, mergeParameters(
			components.QueryParams,
			g.extractQueryParameters(route.Metadata),
		)...)
		operation.Parameters = append(operation.Parameters, mergeParameters(
			components.HeaderParams,
			g.extractHeaderParameters(route.Metadata),
		)...)

		// Add body schema if present. A struct whose fields are all path, query
		// or header parameters contributes no body, and neither does one whose
		// body component turned out empty -- see requestBodyCarriesContent.
		if components.HasBody && requestBodyCarriesContent(components.BodySchema) {
			applyRequestDiscriminator(components.BodySchema, route.Metadata)

			// Registration happens after both calls above, deliberately. Each
			// reads the body's own properties, and a $ref has none: the content
			// check would fall through to its Ref arm by luck rather than by
			// meaning, and the discriminator would be written onto a reference
			// instead of onto the schema it points at.
			body := g.requestBodyComponent(unifiedSchema, components)

			operation.RequestBody = g.buildRequestBody(spec, body, route.Metadata, components.IsMultipart)
		}
	} else {
		// Legacy approach - separate extraction
		// Extract path parameters
		pathParams := g.extractPathParameters(route.Path, route.Metadata)
		operation.Parameters = append(operation.Parameters, pathParams...)

		// Extract query parameters
		queryParams := g.extractQueryParameters(route.Metadata)
		operation.Parameters = append(operation.Parameters, queryParams...)

		// Extract header parameters
		headerParams := g.extractHeaderParameters(route.Metadata)
		operation.Parameters = append(operation.Parameters, headerParams...)

		// Process request body schema
		requestBody, err := g.extractRequestSchema(spec, route)
		if err != nil {
			return err
		}

		if requestBody != nil {
			operation.RequestBody = requestBody
		}
	}

	// Parameters declared on the route with WithParameter fill in what the
	// schema-driven sources above did not describe. Both branches converge here
	// so a declaration behaves the same whether the handler takes a request
	// struct or not.
	//
	// The already-collected parameters go in first, so a name described by both
	// a Go type and a declaration keeps the type-derived definition. That is the
	// same precedence the three sources already follow among themselves, and it
	// is the right way round: the type knows the real shape, while a declaration
	// only knows what someone typed into the call.
	operation.Parameters = mergeParameters(
		operation.Parameters,
		g.extractRouteParameters(route.Metadata),
	)

	// Process response schemas
	if err := g.extractResponseSchemas(spec, operation, route); err != nil {
		return err
	}

	// Process security requirements
	g.processSecurityRequirements(operation, route.Metadata)
	g.processAuthzRequirements(operation, route.Metadata)

	// Process deprecation.
	//
	// RouteInfo.Deprecated is where WithDeprecated() actually lands: the option
	// sets RouteConfig.Deprecated, which the router copies onto RouteInfo. The
	// metadata key is read too, since a caller can set it directly, but on its
	// own it was reading a key no option in this package ever writes -- so
	// WithDeprecated() marked nothing at all in the emitted document. Found by
	// enumerating every source the two request branches consult; unlike the
	// others it is branch-independent, and was equally broken on both.
	if route.Deprecated {
		operation.Deprecated = true
	}

	if route.Metadata != nil {
		if deprecated, ok := route.Metadata["deprecated"].(bool); ok && deprecated {
			operation.Deprecated = true
		}
	}

	// Process client-generation declarations (forge.client.*) into x-forge-* extensions
	applyForgeExtensions(operation, route.Method, route.Metadata)

	// Process callbacks
	processCallbacks(operation, route.Metadata)

	// Add default 200 response if none specified
	if len(operation.Responses) == 0 {
		operation.Responses["200"] = &Response{
			Description: "Success",
		}
	}

	markStreamOperation(operation, route.Kind)

	// Set operation on path item based on method
	g.setOperation(pathItem, route.Method, operation)

	return nil
}

// unifiedRequestSchema reports the value to decompose into path, query, header
// and body components, and whether there is one.
//
// The obvious source is the openapi.requestSchema.unified metadata a route sets
// by declaring WithRequestSchema. The second source is the point of this
// function: a plain handler sets only openapi.requestType, which used to send
// the whole struct to GenerateSchema. GenerateSchema reads json tags and nothing
// else, so a `query:`, `path:` or `header:` field became a request BODY property
// named after the Go field, and the parameter it declared was never emitted at
// all -- a GET with a required body and no parameters, which is what
// GET /audit/events pinned in the golden.
//
// A request type carrying any of those tags therefore gets the same
// decomposition WithRequestSchema would have given it. hasUnifiedTags is the
// gate, so a request struct with only json tags still takes the legacy path and
// keeps its registered body component: this changes the routes that were wrong
// and leaves the rest byte-identical.
func (g *openAPIGenerator) unifiedRequestSchema(route RouteInfo) (any, bool) {
	if schema, ok := route.Metadata["openapi.requestSchema.unified"]; ok {
		return schema, true
	}

	rt, ok := route.Metadata["openapi.requestType"].(reflect.Type)
	if !ok {
		return nil, false
	}

	instance := reflect.New(rt).Interface()
	if !hasUnifiedTags(instance) {
		return nil, false
	}

	return instance, true
}

// setOperation sets an operation on a path item based on HTTP method.
func (g *openAPIGenerator) setOperation(pathItem *PathItem, method string, operation *Operation) {
	switch strings.ToUpper(method) {
	case "GET":
		pathItem.Get = operation
	case "POST":
		pathItem.Post = operation
	case "PUT":
		pathItem.Put = operation
	case "DELETE":
		pathItem.Delete = operation
	case "PATCH":
		pathItem.Patch = operation
	case "OPTIONS":
		pathItem.Options = operation
	case "HEAD":
		pathItem.Head = operation
	}
}

// applyForgeExtensions copies client-generation declarations from route
// metadata onto an operation as x-forge-* extensions.
//
// Routes that declared nothing get no extensions at all, so a spec generated by
// an application that never opts in is unchanged from today's output.
func applyForgeExtensions(op *Operation, method string, metadata map[string]any) {
	for key, value := range ClientExtensions(method, metadata) {
		if op.Extensions == nil {
			op.Extensions = make(map[string]any)
		}

		op.Extensions[key] = value
	}
}

// ClientExtensions translates the forge.client.* keys a route's options wrote
// into the x-forge-* extensions the client generator reads, keyed exactly as
// they appear on an OpenAPI operation. Nil when the route declared nothing.
//
// Exported because the client generator has a second way in: a router with no
// OpenAPI document is introspected from its raw route table, and that path
// used to copy the metadata verbatim and resolve none of it, so a route that
// declared WithInvalidates on a server without OpenAPI generated a client with
// an empty contract. One translation, used by both the document and the
// fallback, is what keeps the two from saying different things about the same
// route.
func ClientExtensions(method string, metadata map[string]any) map[string]any {
	if metadata == nil {
		return nil
	}

	var out map[string]any

	set := func(key string, value any) {
		if out == nil {
			out = make(map[string]any)
		}

		out[key] = value
	}

	if def, ok := metadata["forge.client.entity"].(EntityDef); ok {
		set("x-forge-entity", map[string]any{
			"type":    def.Type,
			"idField": def.IDField,
		})
	}

	if v, ok := metadata["forge.client.noEntity"].(bool); ok && v {
		set("x-forge-no-entity", true)
	}

	if tags, ok := metadata["forge.client.invalidates"].([]string); ok && len(tags) > 0 {
		set("x-forge-invalidates", tags)
	}

	if tags, ok := metadata["forge.client.noInvalidation"].([]string); ok && len(tags) > 0 {
		set("x-forge-no-invalidation", tags)
	}

	// Not gated on method here, deliberately: this block records what the
	// route declared, and every other extension above does the same
	// regardless of whether this toolchain's own client generator will honour
	// it. The document should faithfully reflect the declaration; it's the
	// client generator's job to decide what to do with a staleTime on a
	// write, not this generator's job to pre-empt that by omitting it. Do not
	// "fix" this into a GET/HEAD gate -- see resolveEndpointCacheMeta in
	// internal/client/introspector.go for where that judgment call actually
	// belongs.
	if ms, ok := metadata["forge.client.staleTime"].(int64); ok && ms > 0 {
		set("x-forge-stale-time", ms)
	}

	// The one declaration gated on the method, because it is the one a group
	// option writes onto every route without knowing which are writes. The
	// idempotency middleware passes GET, HEAD and OPTIONS straight through, so
	// a flag on a read would promise a replay guarantee nothing enforces.
	if v, ok := metadata["forge.client.idempotent"].(bool); ok && v && isMutatingMethod(method) {
		set("x-forge-idempotent", true)
	}

	if defs, ok := metadata["forge.client.sync"].([]SyncDef); ok {
		var decls []map[string]any

		for _, d := range defs {
			// A pull and a push are both POST: without a role the client
			// cannot place the route, so the declaration is dropped rather
			// than guessed.
			if d.Protocol == "" || d.Entity == "" || !validSyncRole(d.Role) {
				continue
			}

			decl := map[string]any{"protocol": d.Protocol, "entity": d.Entity, "role": d.Role}
			// An empty table means one table per dataset, supplied at runtime.
			if d.Table != "" {
				decl["table"] = d.Table
			}

			if d.Dataset != "" {
				decl["dataset"] = d.Dataset
			}

			decls = append(decls, decl)
		}

		switch len(decls) {
		case 0:
		case 1:
			set("x-forge-sync", decls[0])
		default:
			set("x-forge-sync", decls)
		}
	}

	return out
}

// isMutatingMethod reports whether method changes server state, the methods
// the idempotency middleware deduplicates.
func isMutatingMethod(method string) bool {
	switch strings.ToUpper(method) {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// RegisterEndpoints registers OpenAPI spec and Swagger UI endpoints.
func (g *openAPIGenerator) RegisterEndpoints() {
	// Register spec endpoint
	if g.config.SpecEnabled {
		_ = g.router.GET(g.config.SpecPath, g.specHandler())
	}

	// Register Swagger UI endpoint
	if g.config.UIEnabled {
		_ = g.router.GET(g.config.UIPath, g.uiHandler())
	}
}

// specHandler returns the OpenAPI spec as JSON.
func (g *openAPIGenerator) specHandler() any {
	return func(ctx Context) error {
		spec, err := g.Generate()
		if err != nil {
			return ctx.JSON(http.StatusInternalServerError, map[string]string{
				"error": err.Error(),
			})
		}

		if g.config.PrettyJSON {
			return ctx.JSON(http.StatusOK, spec)
		}

		// Compact JSON
		data, err := json.Marshal(spec)
		if err != nil {
			return err
		}

		ctx.Response().Header().Set("Content-Type", "application/json")
		_, _ = ctx.Response().Write(data)

		return nil
	}
}

// uiHandler returns the Swagger UI HTML.
func (g *openAPIGenerator) uiHandler() any {
	return func(ctx Context) error {
		html := g.generateSwaggerHTML()

		ctx.Response().Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = ctx.Response().Write([]byte(html))

		return nil
	}
}

// generateSwaggerHTML generates the Swagger UI HTML.
func (g *openAPIGenerator) generateSwaggerHTML() string {
	return `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <title>` + g.config.Title + ` - API Documentation</title>
    <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@latest/swagger-ui.css" />
    <style>
        body {
            margin: 0;
            padding: 0;
        }
    </style>
</head>
<body>
    <div id="swagger-ui"></div>
    <script src="https://unpkg.com/swagger-ui-dist@latest/swagger-ui-bundle.js"></script>
    <script src="https://unpkg.com/swagger-ui-dist@latest/swagger-ui-standalone-preset.js"></script>
    <script>
        window.onload = function() {
            window.ui = SwaggerUIBundle({
                url: "` + g.config.SpecPath + `",
                dom_id: '#swagger-ui',
                deepLinking: true,
                presets: [
                    SwaggerUIBundle.presets.apis,
                    SwaggerUIStandalonePreset
                ],
                plugins: [
                    SwaggerUIBundle.plugins.DownloadUrl
                ],
                layout: "StandaloneLayout",
                defaultModelsExpandDepth: 1,
                defaultModelExpandDepth: 1,
                displayRequestDuration: true,
                filter: true,
                tryItOutEnabled: true
            });
        };
    </script>
</body>
</html>`
}

// requestBodyCarriesContent reports whether a schema describes anything a
// client could actually put in a request body.
//
// The question this answers is "does this request have a body at all", and it
// is asked of both request paths -- the unified one and the legacy one -- so a
// route cannot acquire a body on one path that it would not have on the other.
// An object with no properties is the empty request struct handlers use to say
// "this endpoint takes nothing"; describing that as a body is what put a
// requestBody on every route that named a request type, GETs included.
//
// This is the whole of the "does a body exist" question, and it is deliberately
// the whole of the fix. requestBody.required is a separate question with a
// separate answer -- see buildRequestBody -- and conflating the two is an error
// in the opposite direction: schema.required lists which properties must be
// present IF a body is sent, and says nothing about whether one must be sent.
func requestBodyCarriesContent(schema *Schema) bool {
	if schema == nil {
		return false
	}

	switch {
	case schema.Ref != "":
		return true
	case len(schema.Properties) > 0:
		return true
	case schema.AdditionalProperties != nil:
		return true
	case schema.Items != nil:
		return true
	case len(schema.AllOf) > 0, len(schema.AnyOf) > 0, len(schema.OneOf) > 0:
		return true
	case schema.Type != "" && schema.Type != "object":
		// A scalar or array body: type: string, type: array and friends all
		// describe something to send even with no properties of their own.
		return true
	}

	return false
}

// requestBodyComponent registers a unified request's synthesized body under its
// own component name and returns a $ref to it.
//
// The body of a unified request struct is not a Go type anyone declared: it is
// whatever is left after the path, query and header fields are taken out, built
// as an anonymous object in extractUnifiedRequestComponents. Having no type, it
// was the one schema in the document that never entered components, so every
// JSON request body in a generated specification was written inline while every
// response beside it was a $ref.
//
// That asymmetry is invisible until something downstream keys off the name. A
// client generator builds its codec table per named schema, so an inline body
// gets no entry, and a client that renames fields (camelCase types over a
// snake_case wire) then decodes responses correctly and sends request bodies
// unrenamed -- one package contradicting its own types, on writes only.
func (g *openAPIGenerator) requestBodyComponent(unifiedSchema any, components *RequestComponents) *Schema {
	schema := components.BodySchema

	// Already a $ref: the body is a whole named type rather than a synthesized
	// subset, and it was registered where it was generated. Registering it
	// again under <Request>Body would mint a second component whose only
	// content is a reference to the first.
	if schema == nil || schema.Ref != "" {
		return schema
	}

	// multipart/form-data stays inline. A name earns its place for a JSON body
	// because a codec table is keyed by one; a form body is neither renamed nor
	// decoded, so naming it buys nothing and puts a binary-valued schema into
	// components for every upload endpoint.
	if components.IsMultipart {
		return schema
	}

	rt := reflect.TypeOf(unifiedSchema)
	if rt == nil {
		return schema
	}

	return g.schemas.registerComponent(rt, "Body", schema)
}

// applyRequestDiscriminator copies a route's WithDiscriminator declaration onto
// its request body schema.
//
// Shared by both request branches. It used to live inline on the legacy one
// only, so rerouting plain handlers with query tags to the unified branch
// silently dropped the declaration for them -- a regression introduced by that
// reroute rather than a pre-existing gap, and the reason this is a function
// instead of a second copy.
//
// A $ref carries no sibling keywords, so a schema that resolved to a component
// reference is left alone, exactly as before.
func applyRequestDiscriminator(schema *Schema, metadata map[string]any) {
	if schema == nil || schema.Ref != "" {
		return
	}

	discriminator, ok := metadata["openapi.discriminator"].(DiscriminatorConfig)
	if !ok {
		return
	}

	schema.Discriminator = &Discriminator{
		PropertyName: discriminator.PropertyName,
		Mapping:      discriminator.Mapping,
	}
}

// buildRequestBody builds a RequestBody from a schema.
func (g *openAPIGenerator) buildRequestBody(spec *OpenAPISpec, schema *Schema, metadata map[string]any, isMultipart bool) *RequestBody {
	// Get content types
	var contentTypes []string
	if types, ok := metadata["openapi.requestContentTypes"].([]string); ok {
		contentTypes = types
	} else {
		// Auto-detect content type based on schema
		if isMultipart {
			contentTypes = []string{"multipart/form-data"}
		} else {
			contentTypes = []string{"application/json"}
		}
	}

	// Build request body
	requestBody := &RequestBody{
		Description: "Request body",
		// An emitted body is required. requestBody.required and schema.required
		// are orthogonal in OpenAPI -- the first says a body must be sent, the
		// second says which properties must be present in one that is -- so a
		// body whose every property is optional must still be sent, even as {}.
		// Nothing in route metadata lets an author say otherwise today:
		// WithRequestBody's RequestBodyDef carries a Required field, but the
		// generator reads none of that option's three fields. Wiring it up is a
		// separate change; until then this is unconditional.
		Required: true,
		Content:  make(map[string]*MediaType),
	}

	// Get examples if specified
	var examples map[string]*Example
	if examplesData, ok := metadata["openapi.requestExamples"].(map[string]any); ok {
		examples = make(map[string]*Example)
		for name, exampleValue := range examplesData {
			examples[name] = &Example{
				Summary: name,
				Value:   exampleValue,
			}
		}
	}

	for _, contentType := range contentTypes {
		mediaType := &MediaType{
			Schema: schema,
		}
		if examples != nil {
			mediaType.Examples = examples
		}

		// Add encoding for multipart/form-data
		if contentType == "multipart/form-data" && schema != nil && schema.Properties != nil {
			encoding := make(map[string]*Encoding)

			for propName, propSchema := range schema.Properties {
				if propSchema.Format == "binary" {
					encoding[propName] = &Encoding{
						ContentType: "application/octet-stream",
					}
				}
			}

			if len(encoding) > 0 {
				mediaType.Encoding = encoding
			}
		}

		requestBody.Content[contentType] = mediaType
	}

	return requestBody
}

// extractRequestSchema extracts request schema from route metadata.
func (g *openAPIGenerator) extractRequestSchema(spec *OpenAPISpec, route RouteInfo) (*RequestBody, error) {
	if route.Metadata == nil {
		return nil, nil //nolint:nilnil // No request body for route without metadata
	}

	var (
		schema       *Schema
		componentFor reflect.Type // non-nil once the schema is worth registering
		contentTypes []string
	)

	// Check for manually specified schema

	if schemaVal, ok := route.Metadata["openapi.requestSchema"]; ok {
		if s, ok := schemaVal.(*Schema); ok {
			schema = s
		} else {
			// Generate from struct
			var err error

			schema, err = g.schemas.GenerateSchema(schemaVal)
			if err != nil {
				return nil, err // Return error
			}
		}
	} else if reqType, ok := route.Metadata["openapi.requestType"]; ok {
		// Check for auto-detected request type from opinionated handler
		if rt, ok := reqType.(reflect.Type); ok {
			// Create a zero value of the type for schema generation
			instance := reflect.New(rt).Interface()

			var err error

			schema, err = g.schemas.GenerateSchema(instance)
			if err != nil {
				return nil, err // Return error
			}

			componentFor = rt
		}
	}

	if schema == nil {
		return nil, nil //nolint:nilnil // No request schema for route without schema metadata
	}

	// A request type that describes no body -- the empty struct handlers use to
	// say "this endpoint takes nothing" -- gets no requestBody at all. Emitting
	// one put a body on every such route, GETs included, and the component
	// registration below would have left an unreferenced schema behind with it.
	if !requestBodyCarriesContent(schema) {
		return nil, nil //nolint:nilnil // Request type carries no body
	}

	// Store in components for reuse. Deliberately after the check above: a type
	// that contributes no body must not appear in components either.
	if componentFor != nil && spec.Components != nil {
		schema = g.schemas.registerComponent(componentFor, "", schema)
	}

	// Apply discriminator if specified
	applyRequestDiscriminator(schema, route.Metadata)

	// Get content types
	if types, ok := route.Metadata["openapi.requestContentTypes"].([]string); ok {
		contentTypes = types
	} else {
		contentTypes = []string{"application/json"}
	}

	// Build request body. Required is unconditional for the same reason it is
	// in buildRequestBody: a body that exists must be sent, whatever its
	// properties' own requiredness says.
	requestBody := &RequestBody{
		Description: "Request body",
		Required:    true,
		Content:     make(map[string]*MediaType),
	}

	// Get examples if specified
	var examples map[string]*Example
	if examplesData, ok := route.Metadata["openapi.requestExamples"].(map[string]any); ok {
		examples = make(map[string]*Example)
		for name, exampleValue := range examplesData {
			examples[name] = &Example{
				Summary: name,
				Value:   exampleValue,
			}
		}
	}

	for _, contentType := range contentTypes {
		mediaType := &MediaType{
			Schema: schema,
		}
		if examples != nil {
			mediaType.Examples = examples
		}

		requestBody.Content[contentType] = mediaType
	}

	return requestBody, nil
}

// extractResponseSchemas processes response schemas from route metadata: the
// responses WithResponseSchema (or the handler's return type) declares, then
// the per-media-type schemas WithResponseMediaType lays over them.
func (g *openAPIGenerator) extractResponseSchemas(spec *OpenAPISpec, operation *Operation, route RouteInfo) error {
	if route.Metadata == nil {
		return nil
	}

	if err := g.extractDeclaredResponses(spec, operation, route); err != nil {
		return err
	}

	return g.applyResponseMediaTypes(spec, operation, route.Metadata)
}

// applyResponseMediaTypes sets, for each status and media type
// WithResponseMediaType declared, that media type's entry of the response's
// content to its own schema. It replaces the entry WithResponseSchema and
// WithResponseContentTypes gave that media type, adds it when they gave none,
// and leaves the other media types alone. A status with no response yet gets
// one described by its status text.
func (g *openAPIGenerator) applyResponseMediaTypes(spec *OpenAPISpec, operation *Operation, metadata map[string]any) error {
	byStatus, ok := metadata["openapi.responseMediaTypes"].(map[int]map[string]any)
	if !ok {
		return nil
	}

	for statusCode, schemas := range byStatus {
		key := strconv.Itoa(statusCode)

		response := operation.Responses[key]
		if response == nil {
			description := http.StatusText(statusCode)
			if description == "" {
				description = "Response"
			}

			response = &Response{Description: description}
			operation.Responses[key] = response
		}

		if response.Content == nil {
			response.Content = make(map[string]*MediaType, len(schemas))
		}

		for mediaType, schemaOrType := range schemas {
			schema, err := g.responseBodySchema(spec, schemaOrType)
			if err != nil {
				return err
			}

			response.Content[mediaType] = &MediaType{Schema: schema}
		}
	}

	return nil
}

// responseBodySchema is the schema of a response body given as a *Schema, or
// as a value whose type is turned into one, a struct registered as a component
// and referenced.
func (g *openAPIGenerator) responseBodySchema(spec *OpenAPISpec, schemaOrType any) (*Schema, error) {
	if s, ok := schemaOrType.(*Schema); ok {
		return s, nil
	}

	schema, err := g.schemas.GenerateSchema(schemaOrType)
	if err != nil || schema == nil {
		return schema, err
	}

	if rt := reflect.TypeOf(schemaOrType); rt != nil {
		if rt.Kind() == reflect.Pointer {
			rt = rt.Elem()
		}

		if rt.Kind() == reflect.Struct && spec.Components != nil {
			schema = g.schemas.registerComponent(rt, "", schema)
		}
	}

	return schema, nil
}

// extractDeclaredResponses builds the responses WithResponseSchema declares,
// or, when it declares none, the 200 the handler's return type gives.
func (g *openAPIGenerator) extractDeclaredResponses(spec *OpenAPISpec, operation *Operation, route RouteInfo) error {
	// Get content types
	contentTypes := []string{"application/json"}
	if types, ok := route.Metadata["openapi.responseContentTypes"].([]string); ok {
		contentTypes = types
	}

	// Get response examples if specified
	var responseExamples map[int]map[string]*Example
	if examplesData, ok := route.Metadata["openapi.responseExamples"].(map[int]map[string]any); ok {
		responseExamples = make(map[int]map[string]*Example)
		for statusCode, examples := range examplesData {
			responseExamples[statusCode] = make(map[string]*Example)
			for name, exampleValue := range examples {
				responseExamples[statusCode][name] = &Example{
					Summary: name,
					Value:   exampleValue,
				}
			}
		}
	}

	// Check for manually specified response schemas
	if responseSchemas, ok := route.Metadata["openapi.responseSchemas"].(map[int]*ResponseSchemaDef); ok {
		for statusCode, respDef := range responseSchemas {
			var (
				schema  *Schema
				headers map[string]*Header
			)

			if s, ok := respDef.Schema.(*Schema); ok {
				schema = s
			} else if respDef.Schema != nil {
				// Check if this is a unified response schema with headers
				components, err := extractUnifiedResponseComponents(g.schemas, respDef.Schema)
				if err != nil {
					return err
				}

				// Use extracted headers if present
				if len(components.Headers) > 0 {
					headers = components.Headers
				}

				// Use extracted body schema if present
				if components.HasBody {
					schema = components.BodySchema

					// Try to store in components if it's a named struct type
					if rt := reflect.TypeOf(respDef.Schema); rt != nil {
						if rt.Kind() == reflect.Pointer {
							rt = rt.Elem()
						}

						if rt.Kind() == reflect.Struct {
							// Check if the body schema is already a reference (unwrapped body:"")
							// If so, use it directly without creating a wrapper component
							if schema != nil && schema.Ref != "" { //nolint:gocritic // ifElseChain: schema resolution logic clearer with if-else
								// Already a ref (unwrapped), use directly
								// Don't create a wrapper component
							} else if len(components.Headers) > 0 {
								// For unified responses with headers, register body schema as component
								// Use custom schema name if provided, otherwise default to TypeName + "Body"
								if spec.Components != nil {
									if name := components.BodySchemaName; name != "" {
										schema = g.schemas.registerPinnedComponent(name, rt, schema)
									} else {
										schema = g.schemas.registerComponent(rt, "Body", schema)
									}
								}
							} else {
								// No headers and no unwrapping, register full struct as component
								if spec.Components != nil {
									schema = g.schemas.registerComponent(rt, "", schema)
								}
							}
						}
					}
				} else if len(components.Headers) == 0 {
					// Fall back to generating schema normally ONLY if there are no headers
					// (If there are headers but no body, schema should remain nil - headers-only response)
					schema, err = g.schemas.GenerateSchema(respDef.Schema)
					if err != nil {
						return err
					}

					// Try to store in components
					if rt := reflect.TypeOf(respDef.Schema); rt != nil {
						if rt.Kind() == reflect.Pointer {
							rt = rt.Elem()
						}

						if rt.Kind() == reflect.Struct && spec.Components != nil {
							schema = g.schemas.registerComponent(rt, "", schema)
						}
					}
				}
				// else: headers but no body - schema remains nil (headers-only response)
			}

			response := &Response{
				Description: respDef.Description,
			}

			// Only add content if there's a schema (body)
			if schema != nil {
				content := make(map[string]*MediaType)

				for _, contentType := range contentTypes {
					mediaType := &MediaType{
						Schema: schema,
					}
					// Add examples if available for this status code
					if examples, ok := responseExamples[statusCode]; ok {
						mediaType.Examples = examples
					}

					content[contentType] = mediaType
				}

				response.Content = content
			}

			// Add headers if extracted
			if len(headers) > 0 {
				response.Headers = headers
			}

			operation.Responses[strconv.Itoa(statusCode)] = response
		}

		return nil
	}

	// Check for auto-detected response type from opinionated handler
	if respType, ok := route.Metadata["openapi.responseType"]; ok {
		if rt, ok := respType.(reflect.Type); ok {
			// Create a zero value of the type for schema generation
			instance := reflect.New(rt).Interface()

			schema, err := g.schemas.GenerateSchema(instance)
			if err != nil {
				return err // Return error
			}

			// Store in components for reuse
			if spec.Components != nil {
				schema = g.schemas.registerComponent(rt, "", schema)
			}

			content := make(map[string]*MediaType)

			for _, contentType := range contentTypes {
				mediaType := &MediaType{
					Schema: schema,
				}
				// Add examples if available for status 200
				if examples, ok := responseExamples[200]; ok {
					mediaType.Examples = examples
				}

				content[contentType] = mediaType
			}

			operation.Responses["200"] = &Response{
				Description: "Success",
				Content:     content,
			}
		}
	}

	return nil
}

// extractPathParameters parses path parameters from the path string.
func (g *openAPIGenerator) extractPathParameters(path string, metadata map[string]any) []Parameter {
	pathParams := extractPathParamsFromPath(path)

	return convertPathParamsToOpenAPIParams(pathParams)
}

// extractQueryParameters extracts query parameters from metadata.
func (g *openAPIGenerator) extractQueryParameters(metadata map[string]any) []Parameter {
	if metadata == nil {
		return nil
	}

	// Check for query schema
	querySchema, ok := metadata["openapi.querySchema"]
	if !ok {
		return nil
	}

	return generateQueryParamsFromStruct(g.schemas, querySchema)
}

// extractHeaderParameters extracts header parameters from metadata.
func (g *openAPIGenerator) extractHeaderParameters(metadata map[string]any) []Parameter {
	if metadata == nil {
		return nil
	}

	// Check for header schema
	headerSchema, ok := metadata["openapi.headerSchema"]
	if !ok {
		return nil
	}

	return generateHeaderParamsFromStruct(g.schemas, headerSchema)
}

// extractRouteParameters converts the parameters declared on the route itself
// with WithParameter.
//
// The three sources above all read a Go type: the path template, the query
// schema, the header schema. This one reads a hand-written declaration, which is
// what a route reaches for when the value never passes through the request
// struct at all -- a repeatable parameter the binder cannot decode, a header
// some middleware consumes, anything the handler pulls off the raw request.
// Without this the declaration went into route metadata and stopped there.
func (g *openAPIGenerator) extractRouteParameters(metadata map[string]any) []Parameter {
	if metadata == nil {
		return nil
	}

	defs, ok := metadata["parameters"].([]ParameterDef)
	if !ok {
		return nil
	}

	params := make([]Parameter, 0, len(defs))

	for _, def := range defs {
		params = append(params, Parameter{
			Name:        def.Name,
			In:          def.In,
			Description: def.Description,
			// A path parameter is required by definition, whatever the
			// declaration says, and OpenAPI rejects one that claims otherwise.
			Required: def.Required || def.In == "path",
			Schema:   schemaFromExample(def.Example),
			Example:  def.Example,
		})
	}

	return params
}

// schemaFromExample types a declared parameter from its example value.
//
// ParameterDef carries a name, a location, a description, a required flag and an
// example. The example is the only one of those that says anything about what
// the parameter holds, so it is what the schema is built from: an int example
// makes an integer, a []string example makes an array of string, which is how a
// repeatable parameter gets described.
//
// With no example there is nothing to read and the parameter falls back to
// string. That is a guess, but it is the useful guess -- most parameters are
// strings, and a parameter with no schema at all is one no client can type.
func schemaFromExample(example any) *Schema {
	stringSchema := &Schema{Type: "string"}

	if example == nil {
		return stringSchema
	}

	// A throwaway generator with no component registry, so typing a parameter
	// cannot register components or emit a $ref into them.
	schema, err := newSchemaGenerator(nil, nil).GenerateSchema(example)
	if err != nil || schema == nil {
		return stringSchema
	}

	return schema
}

// processSecurityRequirements adds security requirements to operation.
func (g *openAPIGenerator) processSecurityRequirements(operation *Operation, metadata map[string]any) {
	if metadata == nil {
		return
	}

	// Handle legacy "security" metadata (deprecated)
	if schemes, ok := metadata["security"].([]string); ok && len(schemes) > 0 {
		operation.Security = make([]SecurityRequirement, len(schemes))
		for i, scheme := range schemes {
			operation.Security[i] = SecurityRequirement{
				scheme: []string{},
			}
		}

		return
	}

	// Handle new auth.providers metadata
	providers, hasProviders := metadata["auth.providers"].([]string)
	if !hasProviders || len(providers) == 0 {
		return
	}

	scopes, _ := metadata["auth.scopes"].([]string)
	mode, _ := metadata["auth.mode"].(string)

	// Initialize security requirements
	operation.Security = []SecurityRequirement{}

	if mode == "and" {
		// AND mode: all providers in a single security requirement (rare in OpenAPI)
		// OpenAPI treats multiple schemes in one requirement as AND
		req := SecurityRequirement{}

		for _, provider := range providers {
			if len(scopes) > 0 {
				req[provider] = scopes
			} else {
				req[provider] = []string{}
			}
		}

		operation.Security = append(operation.Security, req)
	} else {
		// OR mode (default): each provider as separate security requirement
		// OpenAPI treats multiple security requirements as OR
		for _, provider := range providers {
			req := SecurityRequirement{}
			if len(scopes) > 0 {
				req[provider] = scopes
			} else {
				req[provider] = []string{}
			}

			operation.Security = append(operation.Security, req)
		}
	}
}

// processAuthzRequirements writes the x-forge-authz extension from a route's
// declared roles and permissions.
//
// Roles and permissions have no standard OpenAPI representation. Standard
// `security` keeps carrying providers and scopes, so third-party tooling still
// reads a valid document, and this extension carries what that vocabulary
// cannot express. It is operation level rather than per security requirement:
// per-provider roles would double the nesting in the IR and in both client
// generators, and nothing needs it.
//
// Sorted and deduplicated because route metadata order is not stable and the
// generated client capability files are byte-diffed by CI.
func (g *openAPIGenerator) processAuthzRequirements(operation *Operation, metadata map[string]any) {
	if metadata == nil {
		return
	}

	roles := sortedUniqueStrings(metadata["auth.roles"])
	permissions := sortedUniqueStrings(metadata["auth.permissions"])

	if len(roles) == 0 && len(permissions) == 0 {
		return
	}

	authz := make(map[string]any, 2)

	if len(roles) > 0 {
		authz["roles"] = roles
	}

	if len(permissions) > 0 {
		authz["permissions"] = permissions
	}

	if operation.Extensions == nil {
		operation.Extensions = make(map[string]any)
	}

	operation.Extensions["x-forge-authz"] = authz
}

// sortedUniqueStrings coerces a metadata value to a sorted, deduplicated
// string slice, dropping empties. Returns nil when nothing survives, so the
// caller can omit a key rather than emitting an empty list.
func sortedUniqueStrings(v any) []string {
	var in []string

	switch t := v.(type) {
	case []string:
		in = t
	case []any:
		for _, item := range t {
			if s, ok := item.(string); ok {
				in = append(in, s)
			}
		}
	default:
		return nil
	}

	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))

	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}

		seen[s] = true

		out = append(out, s)
	}

	if len(out) == 0 {
		return nil
	}

	slices.Sort(out)

	return out
}

// markStreamOperation says, in the document, that a route holds its connection
// open.
//
// SSE, EventStream, WebSocket and WebTransport routes are registered as
// ordinary GETs, and the AsyncAPI document is where their messages live. In
// OpenAPI they used to come out as `GET -> 200 Success`, which no reader can
// tell apart from a REST read: the client generator bound each one as a query,
// and any other OpenAPI tool would have generated a plain request for it.
//
// x-forge-protocol carries the kind in the vocabulary the AsyncAPI channel
// already uses for WebTransport. The responses are corrected too, for readers
// that know nothing of x-forge-*: an SSE route answers text/event-stream, and a
// WebSocket route whose responses are only the generated default answers 101.
func markStreamOperation(op *Operation, kind RouteKind) {
	if !kind.LongLived() {
		return
	}

	if op.Extensions == nil {
		op.Extensions = make(map[string]any)
	}

	op.Extensions["x-forge-protocol"] = kind.String()

	switch kind {
	case KindSSE:
		resp := op.Responses["200"]
		if resp == nil {
			resp = &Response{Description: "Event stream"}
			op.Responses["200"] = resp
		}

		// A schema a route declared for its 200 describes the events, not a
		// JSON document, so it moves under the stream's media type rather than
		// being thrown away. Content types are visited in sorted order so the
		// choice between several is stable.
		var schema *Schema

		for _, ct := range slices.Sorted(maps.Keys(resp.Content)) {
			if media := resp.Content[ct]; media != nil && media.Schema != nil {
				schema = media.Schema

				break
			}
		}

		if schema == nil {
			schema = &Schema{Type: "string"}
		}

		if resp.Description == "" || resp.Description == "Success" {
			resp.Description = "Event stream"
		}

		resp.Content = map[string]*MediaType{"text/event-stream": {Schema: schema}}

	case KindWebSocket:
		if def, only := op.Responses["200"]; only && len(op.Responses) == 1 &&
			def.Description == "Success" && len(def.Content) == 0 {
			delete(op.Responses, "200")
			op.Responses["101"] = &Response{Description: "Switching Protocols"}
		}
	}
}
