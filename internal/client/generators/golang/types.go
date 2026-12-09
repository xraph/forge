package golang

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/xraph/forge/internal/client"
)

// TypesGenerator generates Go type definitions.
type TypesGenerator struct{}

// NewTypesGenerator creates a new types generator.
func NewTypesGenerator() *TypesGenerator {
	return &TypesGenerator{}
}

// Generate generates the types.go file.
func (t *TypesGenerator) Generate(spec *client.APISpec, config client.GeneratorConfig) string {
	// Built before the import block so "time" can be gated on whether any
	// generated field actually ends up as time.Time (string schemas with
	// format date/date-time) -- importing it unconditionally left it unused,
	// and therefore a compile error, for any spec with no such field.
	var body strings.Builder

	// Generate types from schemas
	if len(spec.Schemas) > 0 {
		body.WriteString("// Generated types\n\n")

		// Sort schema names for consistent output
		names := make([]string, 0, len(spec.Schemas))
		for name := range spec.Schemas {
			names = append(names, name)
		}

		sort.Strings(names)

		for _, name := range names {
			schema := spec.Schemas[name]
			typeCode := t.generateType(name, schema, spec)
			body.WriteString(typeCode)
			body.WriteString("\n")
		}
	}

	// Generate request/response types from endpoints
	for _, endpoint := range spec.Endpoints {
		body.WriteString(t.generateRequestBodyType(endpoint, spec))

		// Ascending status code. Responses is a map, each iteration can append
		// a whole type declaration to the emitted file, and Go randomises map
		// iteration -- so an endpoint declaring 200/400/404 emitted its three
		// response types in a different order on every run.
		statusCodes := make([]int, 0, len(endpoint.Responses))
		for statusCode := range endpoint.Responses {
			statusCodes = append(statusCodes, statusCode)
		}

		sort.Ints(statusCodes)

		for _, statusCode := range statusCodes {
			resp := endpoint.Responses[statusCode]
			for contentType, media := range resp.Content {
				if contentType == "application/json" && media.Schema != nil {
					typeName := t.generateResponseTypeName(endpoint, statusCode)
					if !t.isSchemaRef(media.Schema) {
						typeCode := t.generateType(typeName, media.Schema, spec)
						body.WriteString(typeCode)
						body.WriteString("\n")
					}
				}
			}
		}
	}

	// A request stream's response is a stream of frames, so only its request
	// body can need a type of its own.
	for _, rs := range spec.RequestStreams {
		body.WriteString(t.generateRequestBodyType(rs.Endpoint, spec))
	}

	bodyStr := body.String()
	needsTime := strings.Contains(bodyStr, "time.Time")

	var buf strings.Builder

	fmt.Fprintf(&buf, "package %s\n\n", config.PackageName)

	if needsTime {
		buf.WriteString("import (\n")
		buf.WriteString("\t\"time\"\n")
		buf.WriteString(")\n\n")
	}

	buf.WriteString(bodyStr)

	return buf.String()
}

// generateRequestBodyType declares the type of an endpoint's inline JSON
// request body, or returns "" when it has none or the body is a $ref.
func (t *TypesGenerator) generateRequestBodyType(endpoint client.Endpoint, spec *client.APISpec) string {
	if endpoint.RequestBody == nil {
		return ""
	}

	media, ok := endpoint.RequestBody.Content["application/json"]
	if !ok || media.Schema == nil || t.isSchemaRef(media.Schema) {
		return ""
	}

	return t.generateType(t.generateRequestTypeName(endpoint), media.Schema, spec) + "\n"
}

// generateType generates a Go type definition from a schema.
func (t *TypesGenerator) generateType(name string, schema *client.Schema, spec *client.APISpec) string {
	if schema == nil {
		return ""
	}

	// Handle schema references
	if schema.Ref != "" {
		refSchema := spec.ResolveSchemaRef(schema.Ref)
		if refSchema != nil {
			return t.generateType(name, refSchema, spec)
		}
	}

	var buf strings.Builder

	// Add description as comment
	if schema.Description != "" {
		buf.WriteString(goComment(name + " " + schema.Description))
	} else {
		fmt.Fprintf(&buf, "// %s represents a %s\n", name, name)
	}

	// Handle polymorphic types
	if len(schema.OneOf) > 0 {
		return t.generateOneOfType(name, schema, spec)
	}

	if len(schema.AnyOf) > 0 {
		return t.generateAnyOfType(name, schema, spec)
	}

	if len(schema.AllOf) > 0 {
		return t.generateAllOfType(name, schema, spec)
	}

	switch schema.Type {
	case "object":
		fmt.Fprintf(&buf, "type %s struct {\n", name)

		// Sort properties for consistent output
		propNames := make([]string, 0, len(schema.Properties))
		for propName := range schema.Properties {
			propNames = append(propNames, propName)
		}

		sort.Strings(propNames)

		for _, propName := range propNames {
			prop := schema.Properties[propName]
			fieldName := t.toGoFieldName(propName)
			goType := t.schemaToGoType(prop, spec)
			required := t.isRequired(propName, schema.Required)

			// Add JSON tag
			jsonTag := propName
			if prop.Nullable || !required {
				jsonTag += ",omitempty"
			}

			// Add description as comment
			comment := ""
			if prop.Description != "" {
				comment = " // " + goInlineComment(prop.Description)
			}

			fmt.Fprintf(&buf, "\t%s %s %s%s\n",
				fieldName, goType, goJSONTag(jsonTag), comment)
		}

		buf.WriteString("}\n")

	case "array":
		// For top-level arrays, create a type alias
		if schema.Items != nil {
			itemType := t.schemaToGoType(schema.Items, spec)
			fmt.Fprintf(&buf, "type %s []%s\n", name, itemType)
		}

	default:
		// For primitive types, create a type alias
		goType := t.schemaToGoType(schema, spec)
		fmt.Fprintf(&buf, "type %s %s\n", name, goType)
	}

	return buf.String()
}

// schemaToGoType converts a schema to a Go type string.
func (t *TypesGenerator) schemaToGoType(schema *client.Schema, spec *client.APISpec) string {
	if schema == nil {
		return "interface{}"
	}

	// Handle references
	if schema.Ref != "" {
		refName := t.extractRefName(schema.Ref)

		return refName
	}

	// Handle nullable types with pointer
	needsPointer := schema.Nullable

	var baseType string

	switch schema.Type {
	case "string":
		switch schema.Format {
		case "date-time":
			baseType = "time.Time"
		case "date":
			baseType = "time.Time"
		case "byte", "binary":
			baseType = "[]byte"
		default:
			baseType = "string"
		}

	case "integer":
		switch schema.Format {
		case "int32":
			baseType = "int32"
		case "int64":
			baseType = "int64"
		default:
			baseType = "int"
		}

	case "number":
		switch schema.Format {
		case "float":
			baseType = "float32"
		case "double":
			baseType = "float64"
		default:
			baseType = "float64"
		}

	case "boolean":
		baseType = "bool"

	case "array":
		if schema.Items != nil {
			itemType := t.schemaToGoType(schema.Items, spec)
			baseType = "[]" + itemType
			needsPointer = false // Arrays are already reference types
		} else {
			baseType = "[]interface{}"
			needsPointer = false
		}

	case "object":
		if len(schema.Properties) > 0 {
			// Anonymous struct
			baseType = t.generateAnonymousStruct(schema, spec)
			needsPointer = false
		} else {
			baseType = "map[string]interface{}"
			needsPointer = false
		}

	default:
		baseType = "interface{}"
		needsPointer = false
	}

	if needsPointer {
		return "*" + baseType
	}

	return baseType
}

// generateAnonymousStruct generates an anonymous struct for inline objects.
func (t *TypesGenerator) generateAnonymousStruct(schema *client.Schema, spec *client.APISpec) string {
	var buf strings.Builder

	buf.WriteString("struct {\n")

	// Sort properties
	propNames := make([]string, 0, len(schema.Properties))
	for propName := range schema.Properties {
		propNames = append(propNames, propName)
	}

	sort.Strings(propNames)

	for _, propName := range propNames {
		prop := schema.Properties[propName]
		fieldName := t.toGoFieldName(propName)
		goType := t.schemaToGoType(prop, spec)
		required := t.isRequired(propName, schema.Required)

		jsonTag := propName
		if prop.Nullable || !required {
			jsonTag += ",omitempty"
		}

		fmt.Fprintf(&buf, "\t\t%s %s %s\n", fieldName, goType, goJSONTag(jsonTag))
	}

	buf.WriteString("\t}")

	return buf.String()
}

// toGoFieldName converts a field name to Go naming convention.
func (t *TypesGenerator) toGoFieldName(name string) string {
	// Split by underscore or dash
	parts := strings.FieldsFunc(name, func(r rune) bool {
		return r == '_' || r == '-'
	})

	var words strings.Builder

	for _, part := range parts {
		if len(part) > 0 {
			words.WriteString(strings.ToUpper(part[:1]) + part[1:])
		}
	}

	// Field, method and type names all come through here, from property
	// names and operationIds that are free text in the specification, so only
	// identifier characters survive.
	result := goIdent(words.String())

	// If empty, return the original name capitalized
	if result == "" {
		if cleaned := goIdent(name); cleaned != "" {
			return strings.ToUpper(cleaned[:1]) + cleaned[1:]
		}

		return "Field"
	}

	return result
}

// isRequired checks if a property is required.
func (t *TypesGenerator) isRequired(propName string, required []string) bool {
	return slices.Contains(required, propName)
}

// isSchemaRef checks if a schema is a reference.
func (t *TypesGenerator) isSchemaRef(schema *client.Schema) bool {
	return schema != nil && schema.Ref != ""
}

// extractRefName extracts the type name from a schema reference.
func (t *TypesGenerator) extractRefName(ref string) string {
	parts := strings.Split(ref, "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}

	return "Unknown"
}

// generateRequestTypeName generates a name for a request type.
func (t *TypesGenerator) generateRequestTypeName(endpoint client.Endpoint) string {
	if endpoint.OperationID != "" {
		return t.toGoFieldName(endpoint.OperationID) + "Request"
	}
	// Fallback: generate from path and method
	path := strings.ReplaceAll(endpoint.Path, "/", "_")
	path = strings.ReplaceAll(path, "{", "")
	path = strings.ReplaceAll(path, "}", "")

	return t.toGoFieldName(endpoint.Method + path + "Request")
}

// generateResponseTypeName generates a name for a response type.
func (t *TypesGenerator) generateResponseTypeName(endpoint client.Endpoint, statusCode int) string {
	if endpoint.OperationID != "" {
		return t.toGoFieldName(endpoint.OperationID) + "Response"
	}
	// Fallback
	path := strings.ReplaceAll(endpoint.Path, "/", "_")
	path = strings.ReplaceAll(path, "{", "")
	path = strings.ReplaceAll(path, "}", "")

	return t.toGoFieldName(fmt.Sprintf("%s%sResponse%d", endpoint.Method, path, statusCode))
}

// generateOneOfType generates a Go interface for oneOf schemas.
func (t *TypesGenerator) generateOneOfType(name string, schema *client.Schema, spec *client.APISpec) string {
	var buf strings.Builder

	// Generate interface
	if schema.Description != "" {
		buf.WriteString(goComment(name + " " + schema.Description))
	} else {
		fmt.Fprintf(&buf, "// %s is a union type (oneOf)\n", name)
	}

	fmt.Fprintf(&buf, "type %s interface {\n", name)
	fmt.Fprintf(&buf, "\tis%s()\n", name)
	buf.WriteString("}\n\n")

	// Generate concrete types for each option
	for i, option := range schema.OneOf {
		typeName := fmt.Sprintf("%sOption%d", name, i+1)

		// If the option has a ref, use that name instead
		if option.Ref != "" {
			refName := t.extractRefName(option.Ref)
			fmt.Fprintf(&buf, "func (%s) is%s() {}\n\n", refName, name)
		} else {
			// Generate a concrete struct for inline schemas
			typeCode := t.generateType(typeName, option, spec)
			buf.WriteString(typeCode)
			fmt.Fprintf(&buf, "func (%s) is%s() {}\n\n", typeName, name)
		}
	}

	// Add discriminator support if present
	if schema.Discriminator != nil && schema.Discriminator.PropertyName != "" {
		fmt.Fprintf(&buf, "// Discriminator field: %s\n", goInlineComment(schema.Discriminator.PropertyName))
	}

	return buf.String()
}

// generateAnyOfType generates a Go interface for anyOf schemas.
func (t *TypesGenerator) generateAnyOfType(name string, schema *client.Schema, spec *client.APISpec) string {
	var buf strings.Builder

	// AnyOf is similar to oneOf in Go - use interface
	if schema.Description != "" {
		buf.WriteString(goComment(name + " " + schema.Description))
	} else {
		fmt.Fprintf(&buf, "// %s is a union type (anyOf)\n", name)
	}

	fmt.Fprintf(&buf, "type %s interface {\n", name)
	fmt.Fprintf(&buf, "\tis%s()\n", name)
	buf.WriteString("}\n\n")

	// Generate concrete types for each option
	for i, option := range schema.AnyOf {
		typeName := fmt.Sprintf("%sVariant%d", name, i+1)

		if option.Ref != "" {
			refName := t.extractRefName(option.Ref)
			fmt.Fprintf(&buf, "func (%s) is%s() {}\n\n", refName, name)
		} else {
			typeCode := t.generateType(typeName, option, spec)
			buf.WriteString(typeCode)
			fmt.Fprintf(&buf, "func (%s) is%s() {}\n\n", typeName, name)
		}
	}

	return buf.String()
}

// generateAllOfType generates a Go struct with embedded types for allOf schemas.
func (t *TypesGenerator) generateAllOfType(name string, schema *client.Schema, spec *client.APISpec) string {
	var buf strings.Builder

	if schema.Description != "" {
		buf.WriteString(goComment(name + " " + schema.Description))
	} else {
		fmt.Fprintf(&buf, "// %s is a composition type (allOf)\n", name)
	}

	fmt.Fprintf(&buf, "type %s struct {\n", name)

	// Embed all schemas
	for i, allOfSchema := range schema.AllOf {
		if allOfSchema.Ref != "" { //nolint:gocritic // ifElseChain: schema type handling clearer with if-else
			// Embed the referenced type
			refName := t.extractRefName(allOfSchema.Ref)
			fmt.Fprintf(&buf, "\t%s\n", refName)
		} else if allOfSchema.Type == "object" && len(allOfSchema.Properties) > 0 {
			// Inline properties
			propNames := make([]string, 0, len(allOfSchema.Properties))
			for propName := range allOfSchema.Properties {
				propNames = append(propNames, propName)
			}

			sort.Strings(propNames)

			for _, propName := range propNames {
				prop := allOfSchema.Properties[propName]
				fieldName := t.toGoFieldName(propName)
				goType := t.schemaToGoType(prop, spec)
				required := t.isRequired(propName, allOfSchema.Required)

				jsonTag := propName
				if prop.Nullable || !required {
					jsonTag += ",omitempty"
				}

				comment := ""
				if prop.Description != "" {
					comment = " // " + goInlineComment(prop.Description)
				}

				fmt.Fprintf(&buf, "\t%s %s %s%s\n",
					fieldName, goType, goJSONTag(jsonTag), comment)
			}
		} else {
			// Create an embedded inline struct
			inlineName := fmt.Sprintf("%sComposed%d", name, i+1)
			typeCode := t.generateType(inlineName, allOfSchema, spec)
			buf.WriteString(typeCode)
			fmt.Fprintf(&buf, "\t%s\n", inlineName)
		}
	}

	buf.WriteString("}\n")

	return buf.String()
}
