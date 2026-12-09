package discovery

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/xraph/farp"
	"github.com/xraph/forge"
)

func TestForgeRoutesToRouteDescriptors(t *testing.T) {
	routes := []forge.RouteInfo{
		{
			Name:        "getUsers",
			Method:      "GET",
			Path:        "/api/users",
			Summary:     "List users",
			Description: "Returns all users",
			Tags:        []string{"users"},
			Metadata:    map[string]any{"public": true},
		},
		{
			Name:        "getUser",
			OperationID: "getUserById",
			Method:      "GET",
			Path:        "/api/users/{id}",
			Summary:     "Get user by ID",
			Tags:        []string{"users"},
			Deprecated:  true,
			Timeout:     5 * time.Second,
		},
		{
			Name:   "wsConnect",
			Method: "GET",
			Path:   "/ws",
			Tags:   []string{"websocket"},
		},
		{
			Name:   "graphqlEndpoint",
			Method: "POST",
			Path:   "/graphql",
			Metadata: map[string]any{
				"protocol": "graphql",
			},
		},
		// Internal route — should be filtered out
		{
			Name:   "farpManifest",
			Method: "GET",
			Path:   "/_farp/manifest",
		},
	}

	descriptors := forgeRoutesToRouteDescriptors(routes, farp.InternalPathRules())

	if len(descriptors) != 4 {
		t.Fatalf("expected 4 descriptors (internal route filtered), got %d", len(descriptors))
	}

	// Check first route: basic REST
	d := descriptors[0]
	if d.Path != "/api/users" {
		t.Errorf("path = %q, want /api/users", d.Path)
	}

	if len(d.Methods) != 1 || d.Methods[0] != "GET" {
		t.Errorf("methods = %v, want [GET]", d.Methods)
	}

	if d.Protocol != "rest" {
		t.Errorf("protocol = %q, want rest", d.Protocol)
	}

	if d.OperationID != "getUsers" {
		t.Errorf("operationID = %q, want getUsers (fallback from Name)", d.OperationID)
	}

	if !d.Public {
		t.Error("expected public=true from metadata")
	}

	if d.Metadata["summary"] != "List users" {
		t.Errorf("metadata[summary] = %v, want List users", d.Metadata["summary"])
	}

	// Check second route: explicit OperationID, deprecated, timeout
	d = descriptors[1]
	if d.OperationID != "getUserById" {
		t.Errorf("operationID = %q, want getUserById", d.OperationID)
	}

	if !d.Deprecated {
		t.Error("expected deprecated=true")
	}

	if d.Timeout != "5s" {
		t.Errorf("timeout = %q, want 5s", d.Timeout)
	}

	// Check third route: protocol from tag
	d = descriptors[2]
	if d.Protocol != "websocket" {
		t.Errorf("protocol = %q, want websocket", d.Protocol)
	}

	// Check fourth route: protocol from metadata
	d = descriptors[3]
	if d.Protocol != "graphql" {
		t.Errorf("protocol = %q, want graphql", d.Protocol)
	}
}

func TestForgeRoutesToRouteDescriptors_Empty(t *testing.T) {
	if descriptors := forgeRoutesToRouteDescriptors(nil, nil); descriptors != nil {
		t.Errorf("expected nil for nil input, got %v", descriptors)
	}

	if descriptors := forgeRoutesToRouteDescriptors([]forge.RouteInfo{}, nil); descriptors != nil {
		t.Errorf("expected nil for empty input, got %v", descriptors)
	}
}

func TestForgeRoutesToRouteDescriptors_AllInternal(t *testing.T) {
	routes := []forge.RouteInfo{
		{Method: "GET", Path: "/_farp/manifest"},
		{Method: "GET", Path: "/_farp/health"},
		{Method: "GET", Path: "/_farp/schemas/openapi"},
	}
	if descriptors := forgeRoutesToRouteDescriptors(routes, farp.InternalPathRules()); descriptors != nil {
		t.Errorf("expected nil when all routes are internal, got %v", descriptors)
	}
}

func TestForgeRoutesToRouteDescriptors_limits(t *testing.T) {
	const fiveGiB = int64(5) << 30

	tests := []struct {
		name            string
		route           forge.RouteInfo
		wantTimeout     string
		wantMaxBodySize int64
	}{
		{
			name:  "route without limits keeps the gateway defaults",
			route: forge.RouteInfo{Method: "GET", Path: "/api/files"},
		},
		{
			name: "route with its own limits",
			route: forge.RouteInfo{
				Method:      "POST",
				Path:        "/api/files",
				Timeout:     2 * time.Hour,
				MaxBodySize: fiveGiB,
			},
			wantTimeout:     "2h0m0s",
			wantMaxBodySize: fiveGiB,
		},
		{
			name:            "unlimited body is sent as the largest size",
			route:           forge.RouteInfo{Method: "PUT", Path: "/api/fs/upload", MaxBodySize: -1},
			wantMaxBodySize: math.MaxInt64,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			descriptors := forgeRoutesToRouteDescriptors([]forge.RouteInfo{tt.route}, nil)
			if len(descriptors) != 1 {
				t.Fatalf("got %d descriptors, want 1", len(descriptors))
			}

			d := descriptors[0]
			if d.Timeout != tt.wantTimeout {
				t.Errorf("Timeout = %q, want %q", d.Timeout, tt.wantTimeout)
			}

			if d.MaxBodySize != tt.wantMaxBodySize {
				t.Errorf("MaxBodySize = %d, want %d", d.MaxBodySize, tt.wantMaxBodySize)
			}
		})
	}
}

// Goes through a real router so the test fails if WithMaxBodySize or
// WithTimeout stop reaching RouteInfo, not just if the adapter drops them.
func TestForgeRoutesToRouteDescriptors_fromRouteOptions(t *testing.T) {
	const fiveGiB = int64(5) << 30

	handler := func(forge.Context) error { return nil }
	router := forge.NewRouter()

	if err := router.POST("/api/files", handler,
		forge.WithMaxBodySize(fiveGiB),
		forge.WithTimeout(time.Hour),
	); err != nil {
		t.Fatalf("register upload route: %v", err)
	}

	if err := router.GET("/api/files", handler); err != nil {
		t.Fatalf("register list route: %v", err)
	}

	got := make(map[string]farp.RouteDescriptor)
	for _, d := range forgeRoutesToRouteDescriptors(router.Routes(), farp.InternalPathRules()) {
		got[d.Methods[0]+" "+d.Path] = d
	}

	upload, ok := got["POST /api/files"]
	if !ok {
		t.Fatalf("no descriptor for POST /api/files in %v", got)
	}

	if upload.MaxBodySize != fiveGiB || upload.Timeout != "1h0m0s" {
		t.Errorf("upload route: MaxBodySize = %d, Timeout = %q; want %d, 1h0m0s",
			upload.MaxBodySize, upload.Timeout, fiveGiB)
	}

	list, ok := got["GET /api/files"]
	if !ok {
		t.Fatalf("no descriptor for GET /api/files in %v", got)
	}

	if list.MaxBodySize != 0 || list.Timeout != "" {
		t.Errorf("list route: MaxBodySize = %d, Timeout = %q; want no limits", list.MaxBodySize, list.Timeout)
	}
}

func TestForgeRoutesToRouteDescriptors_metadata(t *testing.T) {
	type uploadRequest struct {
		Name string `json:"name"`
	}

	routes := []forge.RouteInfo{{
		Name:   "upload",
		Method: "POST",
		Path:   "/files",
		Metadata: map[string]any{
			"openapi.requestType":   reflect.TypeFor[uploadRequest](),
			"openapi.requestSchema": uploadRequest{},
			"asyncapi.tags":         []string{"files"},
			"orpc.exclude":          true,
			"onUpload":              func() {}, // JSON can't encode a func
			"auth.mode":             "required",
			"region":                "east",
		},
	}}

	descriptors := forgeRoutesToRouteDescriptors(routes, nil)
	if len(descriptors) != 1 {
		t.Fatalf("expected 1 descriptor, got %d", len(descriptors))
	}

	got := descriptors[0].Metadata
	want := map[string]any{"auth.mode": "required", "region": "east"}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("metadata = %v, want %v", got, want)
	}

	// The manifest is encoded whole, so the route table must encode.
	if _, err := json.Marshal(descriptors); err != nil {
		t.Errorf("route table doesn't encode: %v", err)
	}
}
