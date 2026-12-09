package router

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mediaTypeReport struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func mediaTypeSpec(t *testing.T, register func(r Router)) *OpenAPISpec {
	t.Helper()

	r := NewRouter(WithOpenAPI(OpenAPIConfig{Title: "Media types", Version: "1.0.0"}))
	register(r)

	spec := r.OpenAPISpec()
	require.NotNil(t, spec)

	return spec
}

func assertBinary(t *testing.T, media *MediaType) {
	t.Helper()

	require.NotNil(t, media)
	require.NotNil(t, media.Schema)
	assert.Equal(t, "string", media.Schema.Type)
	assert.Equal(t, "binary", media.Schema.Format)
}

// One status, three media types, three schemas: a JSON object of strings and
// two file downloads. WithResponseSchema(..., nil) gives the description and
// no body of its own.
func TestWithResponseMediaType_DistinctSchemaPerMediaType(t *testing.T) {
	stringMap := &Schema{Type: "object", AdditionalProperties: &Schema{Type: "string"}}

	spec := mediaTypeSpec(t, func(r Router) {
		require.NoError(t, r.GET("/export", func(ctx Context) error { return nil },
			WithResponseSchema(200, "Translations in the requested format", nil),
			WithResponseMediaType(200, "application/json", stringMap),
			WithResponseMediaType(200, "application/xliff+xml", BinarySchema()),
			WithResponseMediaType(200, "text/csv", BinarySchema()),
		))
	})

	resp := spec.Paths["/export"].Get.Responses["200"]
	require.NotNil(t, resp)
	assert.Equal(t, "Translations in the requested format", resp.Description)
	require.Len(t, resp.Content, 3)

	require.NotNil(t, resp.Content["application/json"])
	jsonSchema := resp.Content["application/json"].Schema
	require.NotNil(t, jsonSchema)
	assert.Equal(t, "object", jsonSchema.Type)
	assert.Equal(t, &Schema{Type: "string"}, jsonSchema.AdditionalProperties)

	assertBinary(t, resp.Content["application/xliff+xml"])
	assertBinary(t, resp.Content["text/csv"])
}

// Without a WithResponseSchema for the status, the response still appears,
// described by its status text, and carries only the declared media types.
func TestWithResponseMediaType_AloneUsesStatusText(t *testing.T) {
	spec := mediaTypeSpec(t, func(r Router) {
		require.NoError(t, r.GET("/download", func(ctx Context) error { return nil },
			WithResponseMediaType(200, "application/pdf", BinarySchema()),
		))
	})

	resp := spec.Paths["/download"].Get.Responses["200"]
	require.NotNil(t, resp)
	assert.Equal(t, "OK", resp.Description)
	require.Len(t, resp.Content, 1)
	assertBinary(t, resp.Content["application/pdf"])
}

// A media type also listed by WithResponseContentTypes takes the per-media
// type schema; the others keep WithResponseSchema's.
func TestWithResponseMediaType_OverridesOneContentType(t *testing.T) {
	spec := mediaTypeSpec(t, func(r Router) {
		require.NoError(t, r.GET("/reports/{id}", func(ctx Context) error { return nil },
			WithResponseContentTypes("application/json", "text/csv"),
			WithResponseSchema(200, "Report", mediaTypeReport{}),
			WithResponseMediaType(200, "text/csv", BinarySchema()),
		))
	})

	resp := spec.Paths["/reports/{id}"].Get.Responses["200"]
	require.NotNil(t, resp)
	assert.Equal(t, "Report", resp.Description)
	require.Len(t, resp.Content, 2)
	require.NotNil(t, resp.Content["application/json"])

	jsonSchema := resp.Content["application/json"].Schema
	require.NotNil(t, jsonSchema)
	assert.Contains(t, jsonSchema.Ref, "mediaTypeReport")

	assertBinary(t, resp.Content["text/csv"])
}

// A struct given per media type is registered as a component and referenced,
// as WithResponseSchema does.
func TestWithResponseMediaType_StructBecomesComponentRef(t *testing.T) {
	spec := mediaTypeSpec(t, func(r Router) {
		require.NoError(t, r.GET("/reports", func(ctx Context) error { return nil },
			WithResponseMediaType(200, "application/json", mediaTypeReport{}),
			WithResponseMediaType(200, "text/csv", BinarySchema()),
		))
	})

	resp := spec.Paths["/reports"].Get.Responses["200"]
	require.NotNil(t, resp)

	require.NotNil(t, resp.Content["application/json"])
	jsonSchema := resp.Content["application/json"].Schema
	require.NotNil(t, jsonSchema)
	assert.Contains(t, jsonSchema.Ref, "mediaTypeReport")
	require.NotNil(t, spec.Components)

	found := false

	for name := range spec.Components.Schemas {
		if jsonSchema.Ref == "#/components/schemas/"+name {
			found = true
		}
	}

	assert.True(t, found, "component for %s", jsonSchema.Ref)

	assertBinary(t, resp.Content["text/csv"])
}

// The response an opinionated handler's return type declares keeps its JSON
// entry and gains the per-media-type one.
func TestWithResponseMediaType_AddsToHandlerResponse(t *testing.T) {
	spec := mediaTypeSpec(t, func(r Router) {
		require.NoError(t, r.GET("/typed",
			func(ctx Context, req *struct{}) (*mediaTypeReport, error) { return &mediaTypeReport{}, nil },
			WithResponseMediaType(200, "text/csv", BinarySchema()),
		))
	})

	resp := spec.Paths["/typed"].Get.Responses["200"]
	require.NotNil(t, resp)
	require.Len(t, resp.Content, 2)
	require.NotNil(t, resp.Content["application/json"])
	assert.Contains(t, resp.Content["application/json"].Schema.Ref, "mediaTypeReport")
	assertBinary(t, resp.Content["text/csv"])
}

// Each call returns its own schema, so changing one route's copy cannot
// change another's.
func TestBinarySchema_IsFresh(t *testing.T) {
	a, b := BinarySchema(), BinarySchema()
	require.NotSame(t, a, b)

	a.Description = "changed"

	assert.Empty(t, b.Description)
}
