package forge_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xraph/forge"
)

// The forge-level option and helper reach the router's: one status, a JSON
// object of strings and a CSV download side by side.
func TestWithResponseMediaType_Forge(t *testing.T) {
	r := forge.NewRouter(forge.WithOpenAPI(forge.OpenAPIConfig{Title: "Export", Version: "1.0.0"}))

	require.NoError(t, r.GET("/export", func(ctx forge.Context) error { return nil },
		forge.WithResponseSchema(200, "Translations", nil),
		forge.WithResponseMediaType(200, "application/json", &forge.Schema{Type: "object", AdditionalProperties: &forge.Schema{Type: "string"}}),
		forge.WithResponseMediaType(200, "text/csv", forge.BinarySchema()),
	))

	resp := r.OpenAPISpec().Paths["/export"].Get.Responses["200"]
	require.NotNil(t, resp)
	require.Len(t, resp.Content, 2)
	require.NotNil(t, resp.Content["application/json"])
	require.NotNil(t, resp.Content["text/csv"])
	assert.Equal(t, "object", resp.Content["application/json"].Schema.Type)
	assert.Equal(t, &forge.Schema{Type: "string", Format: "binary"}, resp.Content["text/csv"].Schema)
}
