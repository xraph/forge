package router

import (
	"context"
	"fmt"
	"maps"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/quic-go/webtransport-go"

	"github.com/xraph/forge/internal/pathspec"
	"github.com/xraph/forge/internal/router/forgemux"
	"github.com/xraph/forge/internal/shared"
	forge_http "github.com/xraph/go-utils/http"
	"github.com/xraph/vessel"
)

// Context keys for internal use.
const (
	// ContextKeySensitiveFieldCleaning is the context key for sensitive field cleaning flag.
	ContextKeySensitiveFieldCleaning = "forge:sensitive_field_cleaning"
)

// router implements Router interface.
type router struct {
	adapter      RouterAdapter
	container    vessel.Vessel
	logger       Logger
	errorHandler ErrorHandler
	recovery     bool
	httpAddress  string // HTTP server address for automatic localhost server in OpenAPI

	routes      *[]*route // Pointer to shared slice for groups
	middleware  []Middleware
	prefix      string
	groupConfig *GroupConfig

	// routeRev counts every mutation of the shared route table. The spec
	// generators use it to tell whether a document they already built is still
	// current, so they can hand back the cached one instead of rebuilding it
	// per request. Shared with groups, exactly like routes and mu.
	//
	// Anything that ever adds to, removes from or edits *routes must bump this;
	// a mutation that does not is a stale spec.
	routeRev *atomic.Uint64

	// ext is the adapter's wide interface when it implements one, and nil
	// otherwise. caps is its self-report, read once so the hot path never
	// re-asserts.
	ext  ExtendedAdapter
	caps Capabilities

	// erased maps "METHOD erasedShape" to the route that claimed it, on a
	// backend that cannot express constraints. Shared with groups, exactly
	// like routes, so a collision across a group boundary is still caught.
	erased *map[string]string

	// warnedConstraints makes the degradation warning fire once per router
	// rather than once per route. Shared with groups for the same reason.
	warnedConstraints *bool

	// configErr holds a Configure failure. NewRouter returns a Router with no
	// error, so the failure is surfaced from the first register() call
	// instead of being swallowed.
	configErr error

	// OpenAPI support
	openAPIConfig    *OpenAPIConfig
	openAPIGenerator interface {
		Generate() (*OpenAPISpec, error)
		RegisterEndpoints()
	}

	// AsyncAPI support
	asyncAPIConfig    *AsyncAPIConfig
	asyncAPIGenerator interface {
		Generate() (*AsyncAPISpec, error)
		RegisterEndpoints()
	}

	// Observability support
	metrics       shared.Metrics
	healthManager shared.HealthManager
	metricsConfig *shared.MetricsConfig
	healthConfig  *shared.HealthConfig

	// WebTransport support
	webTransportEnabled bool
	webTransportConfig  WebTransportConfig
	webTransportServer  *webtransport.Server
	http3Conn           net.PacketConn

	// WebSocket origin allow-list. Empty means same-origin only; see origin.go.
	webSocketOrigins []string

	// streamObserver records stream connections. Nil means none.
	streamObserver shared.StreamObserver

	// maxBodySize caps request bodies for every route. 0 means use
	// DefaultMaxRequestBodySize; negative means unlimited.
	maxBodySize int64

	// globalChain carries the middleware registered through UseGlobal. It is a
	// pointer so groups share the parent's, matching UseGlobal's contract that
	// the middleware applies to every route regardless of where it was added.
	globalChain *globalChain

	// drain ends this router's streams at shutdown. Shared with groups, so
	// draining the root reaches every stream however it was registered.
	drain *streamDrain

	mu *sync.RWMutex // Pointer to shared mutex for groups
}

// route represents a registered route.
type route struct {
	method     string
	path       string
	handler    any
	config     RouteConfig
	converted  http.Handler
	middleware []Middleware
	kind       RouteKind
}

// newRouteInfo projects an internal route onto the RouteInfo that inspection
// callers, interceptors and the spec generators all see.
//
// This is deliberately the only place that knows how to perform that
// projection. It used to be open-coded at every accessor, and the copies drifted:
// Routes() carried OperationID, Deprecated and Timeout while RouteByName(),
// RoutesByTag(), RoutesByMetadata() and the interceptor-facing info built during
// register() silently returned their zero values. Adding a field to RouteInfo
// without touching five constructors regenerates that bug, so there is one.
//
// Name intentionally reports OperationID in preference to the route's own name:
// openapi_generator.go reads RouteInfo.Name as the operation id. That
// conflation predates RouteInfo.OperationID and is preserved here so every
// constructor at least agrees on it — see the note on Name in RouteInfo.
func newRouteInfo(rt *route) RouteInfo {
	name := rt.config.Name
	if rt.config.OperationID != "" {
		name = rt.config.OperationID
	}

	return RouteInfo{
		Name:                   name,
		Method:                 rt.method,
		Path:                   rt.path,
		Pattern:                rt.path,
		Handler:                rt.handler,
		Middleware:             rt.middleware,
		Tags:                   rt.config.Tags,
		Metadata:               rt.config.Metadata,
		Extensions:             rt.config.Extensions,
		Summary:                rt.config.Summary,
		Description:            rt.config.Description,
		Kind:                   rt.kind,
		Interceptors:           rt.config.Interceptors,
		SkipInterceptors:       rt.config.SkipInterceptors,
		SensitiveFieldCleaning: rt.config.SensitiveFieldCleaning,
		OperationID:            rt.config.OperationID,
		Deprecated:             rt.config.Deprecated,
		Timeout:                rt.config.Timeout,
		MaxBodySize:            rt.config.MaxBodySize,
	}
}

// newRouter creates a new router instance.
func newRouter(opts ...RouterOption) *router {
	cfg := &routerConfig{
		recovery: false,
	}

	for _, opt := range opts {
		opt.Apply(cfg)
	}

	routes := make([]*route, 0)
	mu := &sync.RWMutex{} // Shared mutex for all groups
	r := &router{
		adapter:        cfg.adapter,
		container:      cfg.container,
		logger:         cfg.logger,
		errorHandler:   wrapSpanErrors(cfg.errorHandler),
		recovery:       cfg.recovery,
		httpAddress:    cfg.httpAddress,
		routes:         &routes, // Pointer to slice for sharing with groups
		routeRev:       &atomic.Uint64{},
		middleware:     make([]Middleware, 0),
		openAPIConfig:  cfg.openAPIConfig,
		asyncAPIConfig: cfg.asyncAPIConfig,
		metricsConfig:  cfg.metricsConfig,
		healthConfig:   cfg.healthConfig,

		webSocketOrigins: cfg.webSocketOrigins,
		streamObserver:   cfg.streamObserver,
		maxBodySize:      cfg.maxBodySize,

		globalChain: &globalChain{},
		drain:       newStreamDrain(),

		mu: mu, // Initialize shared mutex
	}

	// Create default BunRouter adapter if none provided
	if r.adapter == nil {
		r.adapter = newDefaultAdapter()
	}

	// Detect the wide interface once, here, so no call site ever re-asserts.
	if ext, ok := r.adapter.(ExtendedAdapter); ok {
		r.ext = ext
		r.caps = ext.Capabilities()

		if err := ext.Configure(MatcherConfig{}); err != nil {
			r.configErr = fmt.Errorf("router: adapter configuration failed: %w", err)
		}

		if !r.caps.MethodNotAllowed && r.logger != nil {
			r.logger.Warn("router: adapter implements ExtendedAdapter but does not report 405; wrong-method requests will return 404")
		}
	}

	// A backend that cannot express constraints receives them erased, so two
	// routes distinguished only by a constraint collapse into one. Track the
	// erased shapes so that collapse is caught at registration.
	if !r.caps.Constraints {
		shapes := make(map[string]string)
		warned := false
		r.erased, r.warnedConstraints = &shapes, &warned
	}

	// Setup OpenAPI if configured
	r.setupOpenAPI()

	// Setup AsyncAPI if configured
	r.setupAsyncAPI()

	// // Setup observability
	// r.setupObservability()

	return r
}

// GET registers a GET route.
func (r *router) GET(path string, handler any, opts ...RouteOption) error {
	return r.register(http.MethodGet, path, handler, opts...)
}

// POST registers a POST route.
func (r *router) POST(path string, handler any, opts ...RouteOption) error {
	return r.register(http.MethodPost, path, handler, opts...)
}

// PUT registers a PUT route.
func (r *router) PUT(path string, handler any, opts ...RouteOption) error {
	return r.register(http.MethodPut, path, handler, opts...)
}

// DELETE registers a DELETE route.
func (r *router) DELETE(path string, handler any, opts ...RouteOption) error {
	return r.register(http.MethodDelete, path, handler, opts...)
}

// PATCH registers a PATCH route.
func (r *router) PATCH(path string, handler any, opts ...RouteOption) error {
	return r.register(http.MethodPatch, path, handler, opts...)
}

// OPTIONS registers an OPTIONS route.
func (r *router) OPTIONS(path string, handler any, opts ...RouteOption) error {
	return r.register(http.MethodOptions, path, handler, opts...)
}

// HEAD registers a HEAD route.
func (r *router) HEAD(path string, handler any, opts ...RouteOption) error {
	return r.register(http.MethodHead, path, handler, opts...)
}

// Any registers a route for all HTTP methods.
// This is useful for handlers that need to handle multiple methods,
// including pure Go http.Handler implementations.
func (r *router) Any(path string, handler any, opts ...RouteOption) error {
	methods := []string{
		http.MethodGet,
		http.MethodPost,
		http.MethodPut,
		http.MethodDelete,
		http.MethodPatch,
		http.MethodOptions,
		http.MethodHead,
	}

	var errs []error

	for _, method := range methods {
		if err := r.register(method, path, handler, opts...); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", method, err))
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("failed to register some methods: %v", errs)
	}

	return nil
}

// Handle mounts an http.Handler at the given path, handling all HTTP methods.
// This behaves like http.Handle() - the handler is directly mounted and receives
// all requests to the path regardless of HTTP method.
//
// This is the most direct way to integrate existing http.Handlers, file servers,
// or other routers. Unlike Any(), Handle() bypasses the forge handler conversion
// and middleware system - the handler receives requests directly.
//
// The router-wide body cap (WithMaxRequestBodySize) still applies, since a
// mounted handler has no route options to set its own. A mounted upload
// endpoint that needs more calls SetRequestBodyLimit before reading.
//
// Example:
//
//	// Mount a file server
//	fs := http.FileServer(http.Dir("./static"))
//	router.Handle("/static/*", http.StripPrefix("/static/", fs))
//
//	// Mount another router/mux
//	router.Handle("/api/*", apiRouter)
func (r *router) Handle(path string, handler http.Handler) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	fullPath := r.prefix + path

	if r.adapter != nil {
		r.adapter.Mount(fullPath, handler)
	}

	return nil
}

// Group creates a route group.
func (r *router) Group(prefix string, opts ...GroupOption) Router {
	cfg := &GroupConfig{}

	// The child's chain starts as everything that wraps the parent's routes:
	// the parent's Use middleware, then the parent's group middleware. The
	// group middleware has to be folded in here. Leaving it in the parent's
	// GroupConfig only would protect routes registered on the parent and
	// silently skip every nested group, so WithGroupMiddleware(auth) on
	// "/admin" would not guard "/admin/v1".
	//
	// It goes into the chain rather than into cfg.Middleware so that it runs
	// before anything the child adds, Use included, and so that it is applied
	// once: register combines r.middleware with r.groupConfig.Middleware, and
	// copying it into both would run it twice.
	middleware := slices.Clone(r.middleware)

	// Inherit parent group config if this is a nested group
	if r.groupConfig != nil {
		middleware = append(middleware, r.groupConfig.Middleware...)

		// Copy parent's tags
		cfg.Tags = append([]string{}, r.groupConfig.Tags...)

		// Copy parent's metadata. Middleware is not copied into cfg; it was
		// folded into the child's chain above.
		if len(r.groupConfig.Metadata) > 0 {
			cfg.Metadata = make(map[string]any)
			maps.Copy(cfg.Metadata, r.groupConfig.Metadata)
		}

		// Copy parent's interceptors
		cfg.Interceptors = append([]Interceptor{}, r.groupConfig.Interceptors...)

		// Copy parent's skip interceptors
		if len(r.groupConfig.SkipInterceptors) > 0 {
			cfg.SkipInterceptors = make(map[string]bool)
			maps.Copy(cfg.SkipInterceptors, r.groupConfig.SkipInterceptors)
		}
	}

	// Apply new options (can override/extend parent config)
	for _, opt := range opts {
		opt.Apply(cfg)
	}

	return &router{
		adapter:      r.adapter,
		container:    r.container,
		logger:       r.logger,
		errorHandler: r.errorHandler,
		recovery:     r.recovery,
		routes:       r.routes,   // Share routes pointer (all groups use same slice)
		routeRev:     r.routeRev, // Share the revision counter with the same slice
		middleware:   middleware,
		prefix:       r.prefix + prefix,
		groupConfig:  cfg,

		// Groups inherit the parent's WebSocket origin policy; otherwise a
		// group-registered socket would silently fall back to same-origin only.
		webSocketOrigins: r.webSocketOrigins,
		streamObserver:   r.streamObserver,
		maxBodySize:      r.maxBodySize,
		drain:            r.drain,

		// Groups share the parent's adapter, so they must share what forge
		// learned about it. Without this a group-registered route would fall
		// back to the narrow Handle path.
		ext:               r.ext,
		caps:              r.caps,
		configErr:         r.configErr,
		erased:            r.erased,
		warnedConstraints: r.warnedConstraints,

		// UseGlobal on a group still applies to every route, so the group must
		// append to the parent's chain rather than start its own.
		globalChain: r.globalChain,

		mu: r.mu, // Share mutex with parent (CRITICAL for thread safety)
	}
}

// Use adds middleware.
func (r *router) Use(middleware ...Middleware) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.middleware = append(r.middleware, middleware...)

	// Note: Middleware is applied during route registration (see register() method)
	// This ensures proper scoping - router/group middleware only applies to routes
	// registered through that router/group instance
}

// UseGlobal adds middleware globally to ALL routes.
// This middleware will be applied to every route in the application,
// regardless of which router or group it was registered through.
// This is useful for extensions and cross-cutting concerns like CORS, logging, security.
//
// When called on a group, the middleware still applies globally to all routes,
// not just routes in that group. This ensures consistent behavior regardless of
// where UseGlobal is called from.
func (r *router) UseGlobal(middleware ...Middleware) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.adapter == nil || len(middleware) == 0 {
		return
	}

	// UseGlobal has no error to return, and a nil entry would otherwise
	// panic deep inside the adapter while it composes the chain. Fail here,
	// at the caller, with a message that says what went wrong.
	if err := checkMiddleware(middleware); err != nil {
		panic(fmt.Sprintf("router: UseGlobal: %v", err))
	}

	// A router built by hand rather than through newRouter has no chain; give
	// it one so UseGlobal still works.
	if r.globalChain == nil {
		r.globalChain = &globalChain{}
	}

	// The whole set is installed as one adapter wrapper, so the adapter is
	// told about it once. See globalChain for why this is not one wrapper per
	// middleware.
	if r.globalChain.add(middleware) {
		r.adapter.UseGlobal(r.globalChain.httpMiddleware(r.container, r.errorHandler))
	}
}

// useOuter adds http.Handler middleware outside every UseGlobal middleware.
// See globalChain.outer.
func (r *router) useOuter(middleware ...func(http.Handler) http.Handler) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.adapter == nil || len(middleware) == 0 {
		return
	}

	for i, mw := range middleware {
		if mw == nil {
			panic(fmt.Sprintf("router: UseOuterMiddleware: middleware %d is nil", i))
		}
	}

	if r.globalChain == nil {
		r.globalChain = &globalChain{}
	}

	if r.globalChain.addOuter(middleware) {
		r.adapter.UseGlobal(r.globalChain.httpMiddleware(r.container, r.errorHandler))
	}
}

// UseOuterMiddleware installs http.Handler middleware that runs before every
// global middleware, whichever order the two were registered in, and before
// route matching, so it sees 404s and 405s too. forge.New installs tracing
// and HTTP metrics this way: they must observe a request before any extension
// can reject it, and as plain http.Handler middleware they cost no forge
// Context per request.
//
// A Router that forge did not build falls back to UseGlobal through
// PureMiddleware, which keeps the order of registration and pays for a
// Context per middleware.
func UseOuterMiddleware(r Router, middleware ...func(http.Handler) http.Handler) {
	if fr, ok := r.(*router); ok {
		fr.useOuter(middleware...)

		return
	}

	for _, mw := range middleware {
		r.UseGlobal(PureMiddleware(mw).ToMiddleware())
	}
}

// RegisterController registers a controller.
func (r *router) RegisterController(controller Controller) error {
	// The controller always gets its own group, even without a prefix. Use on
	// r itself would put the controller's middleware on every route registered
	// through r afterwards, and the group also orders r's group middleware
	// before the controller's, the same as for a prefixed controller.
	prefix := ""
	if pc, ok := controller.(ControllerWithPrefix); ok {
		prefix = pc.Prefix()
	}

	cr := r.Group(prefix).(*router)

	// Apply middleware if controller implements ControllerWithMiddleware
	if mc, ok := controller.(ControllerWithMiddleware); ok {
		cr.Use(mc.Middleware()...)
	}

	// Register routes
	return controller.Routes(cr)
}

// Start initializes the router.
func (r *router) Start(ctx context.Context) error {
	// TODO: Implement lifecycle
	return nil
}

// Stop shuts down the router.
func (r *router) Stop(ctx context.Context) error {
	// TODO: Implement lifecycle
	if r.adapter != nil {
		return r.adapter.Close()
	}

	return nil
}

// ServeHTTP implements http.Handler.
func (r *router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	// Cap the body here, before global middleware, route matching, 404 and
	// 405 handling or a mounted handler can read it. A route raises or
	// lowers this cap in its own wrapper. See limitedBody.
	if req.Body != nil && req.Body != http.NoBody {
		if _, wrapped := req.Body.(*limitedBody); !wrapped {
			if limit := r.resolveMaxBodySize(0); limit > 0 {
				req.Body = newLimitedBody(w, req.Body, limit)
			}
		}
	}

	// Middleware is applied during route registration (see register() method),
	// so we just delegate to the adapter which has routes with middleware already applied.
	// This prevents double-wrapping of middleware.
	if r.adapter != nil {
		r.adapter.ServeHTTP(w, req)
	} else {
		http.NotFound(w, req)
	}
}

// Handler returns the router as http.Handler.
func (r *router) Handler() http.Handler {
	return r
}

// Routes returns all registered routes.
func (r *router) Routes() []RouteInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	routes := *r.routes // Dereference pointer

	infos := make([]RouteInfo, len(routes))
	for i, route := range routes {
		infos[i] = newRouteInfo(route)
	}

	return infos
}

// routeRevisionSource is a router that can say whether its route table has
// changed since it was last asked. The spec generators use it to cache a
// generated document; a router that does not implement it simply never gets a
// cache hit, so the optimisation is opt-in and cannot produce a stale spec.
type routeRevisionSource interface {
	routeRevision() (uint64, bool)
}

// routeRevision returns the current revision of the shared route table, and
// whether it is being tracked at all. A router assembled without the counter
// reports false, which keeps its spec uncached rather than frozen.
func (r *router) routeRevision() (uint64, bool) {
	if r.routeRev == nil {
		return 0, false
	}

	return r.routeRev.Load(), true
}

// bumpRouteRevision records that the shared route table changed.
func (r *router) bumpRouteRevision() {
	if r.routeRev != nil {
		r.routeRev.Add(1)
	}
}

// RouteByName returns a route by name.
func (r *router) RouteByName(name string) (RouteInfo, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	for _, route := range *r.routes {
		if route.config.Name == name {
			return newRouteInfo(route), true
		}
	}

	return RouteInfo{}, false
}

// RoutesByTag returns routes with a specific tag.
func (r *router) RoutesByTag(tag string) []RouteInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var infos []RouteInfo

	for _, route := range *r.routes {
		if slices.Contains(route.config.Tags, tag) {
			infos = append(infos, newRouteInfo(route))
		}
	}

	return infos
}

// RoutesByMetadata returns routes with specific metadata.
func (r *router) RoutesByMetadata(key string, value any) []RouteInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var infos []RouteInfo

	for _, route := range *r.routes {
		if v, ok := route.config.Metadata[key]; ok && v == value {
			infos = append(infos, newRouteInfo(route))
		}
	}

	return infos
}

// register registers a route (internal).
func (r *router) register(method, path string, handler any, opts ...RouteOption) error {
	if r.configErr != nil {
		return r.configErr
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Build route config
	cfg := &RouteConfig{}
	for _, opt := range opts {
		opt.Apply(cfg)
	}

	// Inherit group config
	if r.groupConfig != nil {
		cfg.Tags = append(cfg.Tags, r.groupConfig.Tags...)

		// Clone the group slice before appending. Appending straight onto
		// r.groupConfig.Middleware writes into the group's backing array
		// whenever it has spare capacity, so every route in the group would
		// overwrite the previous route's entries.
		cfg.Middleware = append(slices.Clone(r.groupConfig.Middleware), cfg.Middleware...)

		for k, v := range r.groupConfig.Metadata {
			if cfg.Metadata == nil {
				cfg.Metadata = make(map[string]any)
			}

			if _, exists := cfg.Metadata[k]; !exists {
				cfg.Metadata[k] = v
			}
		}

		// Inherit group interceptors (group interceptors run before route
		// interceptors). Cloned for the same reason as Middleware above —
		// cfg is shallow-copied into route.config and closed over by
		// applyMiddlewareAndInterceptors, so an aliased slice would let one
		// route silently inherit a sibling's interceptors.
		cfg.Interceptors = append(slices.Clone(r.groupConfig.Interceptors), cfg.Interceptors...)

		// Merge skip interceptors from group
		if len(r.groupConfig.SkipInterceptors) > 0 {
			if cfg.SkipInterceptors == nil {
				cfg.SkipInterceptors = make(map[string]bool)
			}

			for k, v := range r.groupConfig.SkipInterceptors {
				if _, exists := cfg.SkipInterceptors[k]; !exists {
					cfg.SkipInterceptors[k] = v
				}
			}
		}
	}

	// Combine router middleware with route-specific middleware
	// Router middleware (from Use()) runs first, then route middleware (from WithMiddleware())
	// This ensures proper scoping - middleware from groups only applies to routes in that group
	combinedMiddleware := append([]Middleware{}, r.middleware...)
	combinedMiddleware = append(combinedMiddleware, cfg.Middleware...)

	fullPath := r.prefix + path

	if err := checkMiddleware(combinedMiddleware); err != nil {
		return fmt.Errorf("route %s %s: %w", method, fullPath, err)
	}

	if err := validateSyncDefs(method, fullPath, cfg); err != nil {
		return err
	}

	// Detect handler pattern to extract type information for OpenAPI
	handlerInfo, err := detectHandlerPattern(handler)
	if err != nil {
		return fmt.Errorf("failed to detect handler pattern: %w", err)
	}

	// Convert handler to http.Handler
	converted, err := convertHandler(handler, r.container, r.errorHandler)
	if err != nil {
		return fmt.Errorf("failed to convert handler: %w", err)
	}

	// Store handler type info in metadata for OpenAPI generation
	if cfg.Metadata == nil {
		cfg.Metadata = make(map[string]any)
	}

	// Only store if not already manually specified
	if handlerInfo != nil {
		if _, hasRequestSchema := cfg.Metadata["openapi.requestSchema"]; !hasRequestSchema && handlerInfo.requestType != nil {
			cfg.Metadata["openapi.requestType"] = handlerInfo.requestType
		}

		if _, hasResponseSchema := cfg.Metadata["openapi.responseSchema"]; !hasResponseSchema && handlerInfo.responseType != nil {
			cfg.Metadata["openapi.responseType"] = handlerInfo.responseType
		}

		cfg.Metadata["openapi.handlerPattern"] = handlerInfo.pattern
	}

	// Create route
	rt := &route{
		method:     method,
		path:       fullPath,
		handler:    handler,
		config:     *cfg,
		converted:  converted,
		middleware: combinedMiddleware,
		kind:       cfg.Kind,
	}

	// Append to shared routes slice (dereference, append, update)
	*r.routes = append(*r.routes, rt)

	// Bump after the append, never before: a reader that sees the new revision
	// must be able to see the route it accounts for.
	r.bumpRouteRevision()

	// Build RouteInfo for interceptors (they need access to route metadata).
	// Same projection the inspection accessors use, so an interceptor and a
	// Routes() caller never disagree about the route they are looking at.
	routeInfo := newRouteInfo(rt)

	// Parse the path once, here. It validates (a route that could never match
	// fails at startup with a legible error instead of 404ing silently or
	// panicking inside a backend), it feeds erasure detection below, and it is
	// the value a wide backend receives.
	pattern, err := pathspec.Parse(fullPath)
	if err != nil {
		return err
	}

	// On a backend that erases constraints, two routes distinguished only by a
	// constraint become one and half the traffic reaches the wrong handler.
	// The backend cannot see this; forge can, because it holds both Patterns.
	if r.erased != nil {
		key := method + " " + erasedShape(pattern)

		if prev, taken := (*r.erased)[key]; taken && prev != fullPath {
			return fmt.Errorf(
				"router: routes %q and %q collide on this adapter; constraints are what distinguish them, and this backend does not support them",
				prev, fullPath,
			)
		}

		(*r.erased)[key] = fullPath

		if hasConstraint(pattern) && r.logger != nil && r.warnedConstraints != nil && !*r.warnedConstraints {
			*r.warnedConstraints = true

			r.logger.Warn("router: adapter does not support path constraints; they are erased when the route is rendered, and only affect validation, not matching")
		}
	}

	// Register with adapter
	if r.adapter != nil {
		// Apply all middleware and interceptors
		// Execution order: middleware -> interceptors -> handler
		finalHandler := applyMiddlewareAndInterceptors(
			converted,
			combinedMiddleware,
			cfg.Interceptors,
			cfg.SkipInterceptors,
			routeInfo,
			r.container,
			r.errorHandler,
			r.resolveMaxBodySize(cfg.MaxBodySize),
		)

		// Wrap with panic recovery if enabled
		if r.recovery {
			inner := finalHandler
			logger := r.logger
			finalHandler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				defer func() {
					if rec := recover(); rec != nil {
						if logger != nil {
							logger.Error(fmt.Sprintf("panic recovered: %v", rec))
						}

						recordSpanPanic(req.Context(), rec)
						http.Error(w, "Internal Server Error", http.StatusInternalServerError)
					}
				}()

				inner.ServeHTTP(w, req)
			})
		}

		// Tell outer middleware which route matched. Global middleware runs
		// before matching, so it leaves a RouteMatch on the context and reads
		// it back after the handler returns.
		{
			inner := finalHandler
			routePattern := fullPath
			routeKind := routeInfo.Kind
			finalHandler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				shared.RouteMatchFromContext(req.Context()).Match(routePattern, routeKind)

				inner.ServeHTTP(w, req)
			})
		}

		if r.ext != nil {
			if err := r.ext.HandleRoute(RouteSpec{
				Method:  method,
				Pattern: pattern,
				Handler: finalHandler,
				Kind:    routeInfo.Kind,
			}); err != nil {
				return err
			}
		} else {
			r.adapter.Handle(method, fullPath, finalHandler)
		}
	}

	return nil
}

// defaultAdapterFactory builds the adapter used when none is configured.
//
// It is a var so tests can run the entire suite against a second backend
// without touching 207 NewRouter call sites. Production uses the forgemux
// default assigned here.
var defaultAdapterFactory = func() RouterAdapter { return forgemux.New() }

// erasedShape is a pattern's shape after constraints are removed, which is
// what a backend without Capabilities.Constraints actually receives.
//
// Two routes with the same erased shape become one route on such a backend.
// Only forge can detect that: it holds both parsed Patterns, and by the time
// the backend sees a path the constraint is already gone.
func erasedShape(p pathspec.Pattern) string {
	var out strings.Builder

	for _, seg := range p.Segments {
		switch seg.Kind {
		case pathspec.KindStatic:
			out.WriteString("/" + seg.Literal)
		case pathspec.KindParam:
			out.WriteString("/:")
		case pathspec.KindWildcard:
			out.WriteString("/*")
		}
	}

	if out.String() == "" {
		return "/"
	}

	return out.String()
}

// hasConstraint reports whether any segment carries one, which is what makes
// erasure lossy for this route.
func hasConstraint(p pathspec.Pattern) bool {
	for _, seg := range p.Segments {
		if seg.Kind == pathspec.KindParam && seg.Constraint != pathspec.ConstraintNone {
			return true
		}
	}

	return false
}

// newDefaultAdapter creates the default adapter.
//
// forgemux is the default. It implements ExtendedAdapter, so path constraints,
// 405 with an Allow header and registration-time conflict detection all work
// without opting in. To go back to the previous backend:
//
//	forge.NewRouter(forge.WithAdapter(extras.NewBunRouterAdapter()))
func newDefaultAdapter() RouterAdapter {
	return defaultAdapterFactory()
}

// checkMiddleware reports the first nil entry in a middleware chain.
//
// A nil middleware is usually one that was read before whatever builds it had
// run, such as a library that creates its middleware only once it starts.
// Calling it panics while the chain is composed, far from the code that
// registered it, so registration refuses it instead.
func checkMiddleware(middleware []Middleware) error {
	for i, mw := range middleware {
		if mw == nil {
			return fmt.Errorf("middleware %d of %d is nil; make sure it is built before you register it", i+1, len(middleware))
		}
	}

	return nil
}

func applyMiddleware(h http.Handler, middleware []Middleware, container vessel.Vessel, errorHandler ErrorHandler) http.Handler {
	serve := terminal(h)

	// Convert http.Handler to forge Handler
	forgeHandler := func(ctx Context) error {
		serve(ctx)

		return nil
	}

	// Apply middleware chain
	for _, v := range slices.Backward(middleware) {
		forgeHandler = v(forgeHandler)
	}

	// Convert back to http.Handler
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Create forge context
		ctx := newContext(w, r, container)
		defer ctx.(forge_http.ContextWithClean).Cleanup()

		// Execute the forge handler
		if err := forgeHandler(ctx); err != nil {
			// Error handling
			if errorHandler != nil {
				_ = errorHandler.HandleError(ctx.Context(), err)
			} else {
				// Same mapping the typed-handler path uses, so an error
				// carries its status and envelope whether it was returned
				// from a handler or from middleware. Falling back to
				// http.Error here turned every middleware error into a
				// 500 with a plain-text body — a middleware returning
				// Unauthorized produced a 500, which pushed callers into
				// hand-writing ctx.JSON responses instead.
				handleError(ctx, err)
			}
		}
	})
}

// DefaultMaxRequestBodySize is the request body cap applied when neither the
// router nor the route specifies one. Chosen to be generous for JSON APIs while
// still bounding a single request's allocation; raise it per route for upload
// endpoints via WithMaxBodySize, or set a negative value for no limit.
const DefaultMaxRequestBodySize int64 = 10 << 20 // 10 MiB

// resolveMaxBodySize picks the effective body cap for a route: the route's own
// value if set, otherwise the router's, otherwise the default. A negative value
// at either level means unlimited and is returned as 0 (no limiter installed).
func (r *router) resolveMaxBodySize(routeMax int64) int64 {
	size := routeMax
	if size == 0 {
		size = r.maxBodySize
	}

	if size == 0 {
		size = DefaultMaxRequestBodySize
	}

	if size < 0 {
		return 0 // unlimited
	}

	return size
}

// applyMiddlewareAndInterceptors applies middleware chain and interceptors to a handler.
// Execution order: middleware -> interceptors -> handler
// If any interceptor blocks, the handler is not executed.
func applyMiddlewareAndInterceptors(
	h http.Handler,
	middleware []Middleware,
	interceptors []Interceptor,
	skipInterceptors map[string]bool,
	routeInfo RouteInfo,
	container vessel.Vessel,
	errorHandler ErrorHandler,
	maxBodySize int64,
) http.Handler {
	serve := terminal(h)

	// Convert http.Handler to forge Handler that includes interceptor execution
	forgeHandler := func(ctx Context) error {
		// Execute interceptors before the handler
		if len(interceptors) > 0 {
			if err := executeInterceptors(ctx, routeInfo, interceptors, skipInterceptors); err != nil {
				return err
			}
		}

		// All interceptors passed, execute the handler on the same Context
		// the middleware ran on.
		serve(ctx)

		return nil
	}

	// Apply middleware chain (middleware wraps the handler + interceptors)
	for _, v := range slices.Backward(middleware) {
		forgeHandler = v(forgeHandler)
	}

	// A long-lived route bypasses the per-handler timeout. The string
	// comparison this replaces omitted "webtransport", so WebTransport
	// sessions were given a deadline they could not survive.
	isStreaming := routeInfo.Kind.LongLived()

	// Convert back to http.Handler
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Set sensitive field cleaning flag in request context if route has it enabled
		// This allows nested handlers to access the flag even when they create new forge contexts
		if routeInfo.SensitiveFieldCleaning {
			r = r.WithContext(context.WithValue(r.Context(), forge_http.ContextKeyForSensitiveCleaning, true))
		}

		// Cap the request body before any route handler, binder or route
		// middleware can read it. Without this, decoding is bounded only by
		// what the client chooses to send, so a single unauthenticated
		// request can drive arbitrary allocation. The router has usually
		// capped the body already, in ServeHTTP; this replaces that cap with
		// the route's own, which may be higher or lower. A maxBodySize of 0
		// means the route has no limit.
		applyRouteBodyLimit(w, r, maxBodySize)

		// Apply per-route timeout for non-streaming handlers. The server-level
		// WriteTimeout is 0 (disabled) to support SSE/WebSocket, so regular
		// REST handlers use a context deadline instead.
		if !isStreaming && routeInfo.Timeout > 0 {
			timeoutCtx, cancel := context.WithTimeout(r.Context(), routeInfo.Timeout)
			defer cancel()

			r = r.WithContext(timeoutCtx)
		}

		// Create forge context
		ctx := newContext(w, r, container)
		defer ctx.(forge_http.ContextWithClean).Cleanup()

		// Also set in forge context for direct access
		if routeInfo.SensitiveFieldCleaning {
			ctx.Set(ContextKeySensitiveFieldCleaning, true)
		}

		// Execute the forge handler (middleware -> interceptors -> handler)
		if err := forgeHandler(ctx); err != nil {
			// Error handling
			if errorHandler != nil {
				_ = errorHandler.HandleError(ctx.Context(), err)
			} else {
				// Same mapping the typed-handler path uses, so an error
				// carries its status and envelope whether it was returned
				// from a handler or from middleware. Falling back to
				// http.Error here turned every middleware error into a
				// 500 with a plain-text body — a middleware returning
				// Unauthorized produced a 500, which pushed callers into
				// hand-writing ctx.JSON responses instead.
				handleError(ctx, err)
			}
		}
	})
}

// openStream starts observing a stream, or returns a no-op handle when no
// observer is configured or the observer returns none.
func (r *router) openStream(kind shared.RouteKind, route string) shared.StreamHandle {
	if r.streamObserver == nil || route == "" {
		return shared.NoopStreamHandle
	}

	if h := r.streamObserver.Opened(kind, route); h != nil {
		return h
	}

	return shared.NoopStreamHandle
}
