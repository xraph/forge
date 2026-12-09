package typescript

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/xraph/forge/internal/client"
	"github.com/xraph/forge/internal/router"
)

// A route that declares, per media type, a JSON object of strings and two file
// downloads for one 200 (router.WithResponseMediaType) comes out of the
// router's document as a client method that hands executeRequest the two
// download media types and promises the object or a Blob.
func TestRouterPerMediaTypeResponseReachesTheClient(t *testing.T) {
	r := router.NewRouter(router.WithOpenAPI(router.OpenAPIConfig{Title: "I18n", Version: "1.0.0"}))

	require.NoError(t, r.GET("/i18n/export", func(ctx router.Context) error { return nil },
		router.WithName("i18n.export"),
		router.WithResponseSchema(200, "Translations in the requested format", nil),
		router.WithResponseMediaType(200, "application/json", &router.Schema{Type: "object", AdditionalProperties: &router.Schema{Type: "string"}}),
		router.WithResponseMediaType(200, "application/xliff+xml", router.BinarySchema()),
		router.WithResponseMediaType(200, "text/csv", router.BinarySchema()),
	))

	doc, err := json.Marshal(r.OpenAPISpec())
	require.NoError(t, err)

	spec, err := client.NewSpecParser().ParseFile(context.Background(), writeSpecFile(t, "openapi.json", string(doc)))
	require.NoError(t, err)

	files := generateThroughEntryPoint(t, spec, true)
	rest := files["src/rest.ts"]

	assert.Contains(t, rest, "binaryResponseTypes: ['application/xliff+xml', 'text/csv'],\n")
	assert.Equal(t, 1, strings.Count(rest, "binaryResponseTypes"), rest)
	// An inline object return type is a Record<string, any> in this
	// generator whatever its additionalProperties; the Blob beside it is what
	// the per-media-type declaration adds.
	assert.Contains(t, rest, "Promise<Record<string, any> | Blob>")
}
