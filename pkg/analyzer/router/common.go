// Package router provides framework-specific route detection and extraction.
package router

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"github.com/bitnob/apidocs/pkg/analyzer"
	"golang.org/x/tools/go/packages"
)

// extractStringLiteral extracts string value from ast expression.
// Returns empty string for non-string literals.
func extractStringLiteral(expr ast.Expr) string {
	if e, ok := expr.(*ast.BasicLit); ok && e.Kind == token.STRING {
		return strings.Trim(e.Value, `"'`+"`")
	}
	return ""
}

// extractStringLiteralOrEmpty extracts string value including empty strings.
// Returns the string value and true if it's a valid string literal.
func extractStringLiteralOrEmpty(expr ast.Expr) (string, bool) {
	if e, ok := expr.(*ast.BasicLit); ok && e.Kind == token.STRING {
		return strings.Trim(e.Value, `"'`+"`"), true
	}
	return "", false
}

// extractCommentsToEndpoint parses doc comments into endpoint
func extractCommentsToEndpoint(ep *analyzer.Endpoint, doc *ast.CommentGroup) {
	for _, comment := range doc.List {
		text := strings.TrimPrefix(comment.Text, "//")
		text = strings.TrimPrefix(text, "/*")
		text = strings.TrimSuffix(text, "*/")
		text = strings.TrimSpace(text)

		// Parse swaggo-style annotations
		if strings.HasPrefix(text, "@") {
			parseSwaggoAnnotation(ep, text)
			continue
		}

		// First non-annotation comment becomes summary
		if ep.Summary == "" && text != "" {
			ep.Summary = text
		} else if ep.Description == "" && text != "" {
			ep.Description = text
		}
	}
}

// parseSwaggoAnnotation parses swaggo-style annotations
func parseSwaggoAnnotation(ep *analyzer.Endpoint, text string) {
	parts := strings.SplitN(text, " ", 2)
	if len(parts) < 1 {
		return
	}

	annotation := strings.ToLower(parts[0])
	value := ""
	if len(parts) > 1 {
		value = strings.TrimSpace(parts[1])
	}

	switch annotation {
	case "@summary":
		ep.Summary = value
	case "@description":
		ep.Description = value
	case "@tags":
		ep.Tags = splitAndTrim(value, ",")
	case "@param":
		if param := parseParam(value); param != nil {
			ep.Parameters = append(ep.Parameters, *param)
		}
	case "@success", "@failure":
		if status, resp := parseResponse(value); status > 0 {
			ep.Responses[status] = resp
		}
	case "@security":
		if sec := parseSecurity(value); sec != nil {
			ep.Security = append(ep.Security, sec)
		}
	case "@deprecated":
		ep.Deprecated = true
	case "@id":
		ep.OperationID = value
	}
}

// splitAndTrim splits a string and trims each part
func splitAndTrim(s, sep string) []string {
	parts := strings.Split(s, sep)
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// parseParam parses a @Param annotation
func parseParam(value string) *analyzer.Parameter {
	// Format: name location type required "description"
	parts := strings.Fields(value)
	if len(parts) < 4 {
		return nil
	}

	param := &analyzer.Parameter{
		Name:     parts[0],
		In:       parts[1],
		Required: parts[3] == "true",
		Schema: &analyzer.Schema{
			Type: goTypeToJSONType(parts[2]),
		},
	}

	// Extract description from quotes
	if idx := strings.Index(value, `"`); idx > 0 {
		if end := strings.LastIndex(value, `"`); end > idx {
			param.Description = value[idx+1 : end]
		}
	}

	return param
}

// parseResponse parses a @Success/@Failure annotation
// Format: @Success 200 {object} TypeName "description"
// Format: @Success 200 {array} TypeName "description"
// Format: @Success 204 "No Content"
func parseResponse(value string) (int, analyzer.Response) {
	parts := strings.Fields(value)
	if len(parts) < 1 {
		return 0, analyzer.Response{}
	}

	status, err := strconv.Atoi(parts[0])
	if err != nil || status == 0 {
		return 0, analyzer.Response{}
	}

	resp := analyzer.Response{
		Content: make(map[string]analyzer.MediaType),
	}

	// Extract description from quotes
	if idx := strings.Index(value, `"`); idx > 0 {
		if end := strings.LastIndex(value, `"`); end > idx {
			resp.Description = value[idx+1 : end]
		}
	}

	if resp.Description == "" {
		resp.Description = httpStatusText(status)
	}

	// Parse type info: {object} TypeName or {array} TypeName
	if len(parts) >= 3 {
		typeIndicator := parts[1]
		typeName := parts[2]

		// Clean up type indicator
		typeIndicator = strings.Trim(typeIndicator, "{}")

		// Skip if typeName is a quoted description
		if !strings.HasPrefix(typeName, `"`) {
			var schema *analyzer.Schema

			switch typeIndicator {
			case "object":
				schema = &analyzer.Schema{
					Ref: "#/components/schemas/" + typeName,
				}
			case "array":
				schema = &analyzer.Schema{
					Type: "array",
					Items: &analyzer.Schema{
						Ref: "#/components/schemas/" + typeName,
					},
				}
			case "string", "integer", "number", "boolean":
				schema = &analyzer.Schema{
					Type: typeIndicator,
				}
			}

			if schema != nil {
				resp.Content["application/json"] = analyzer.MediaType{
					Schema: schema,
				}
			}
		}
	}

	return status, resp
}

// parseSecurity parses a @Security annotation
func parseSecurity(value string) analyzer.SecurityRequirement {
	parts := strings.Fields(value)
	if len(parts) == 0 {
		return nil
	}

	name := parts[0]
	var scopes []string
	if len(parts) > 1 {
		scopes = parts[1:]
	}

	return analyzer.SecurityRequirement{name: scopes}
}

// goTypeToJSONType converts Go type to JSON Schema type
func goTypeToJSONType(goType string) string {
	switch goType {
	case "int", "int8", "int16", "int32", "int64",
		"uint", "uint8", "uint16", "uint32", "uint64":
		return "integer"
	case "float32", "float64":
		return "number"
	case "bool":
		return "boolean"
	case "string":
		return "string"
	default:
		if strings.HasPrefix(goType, "[]") {
			return "array"
		}
		return "object"
	}
}

// generateOperationID generates an operation ID from method and path
func generateOperationID(method, path string) string {
	// Track if path ends with slash (for differentiation)
	hasTrailingSlash := strings.HasSuffix(path, "/") && path != "/"

	// Convert /users/{id}/posts to usersIdPosts
	parts := strings.Split(path, "/")
	var result strings.Builder

	result.WriteString(strings.ToLower(method))

	for _, part := range parts {
		if part == "" {
			continue
		}

		// Remove braces from path params and colons from path params
		part = strings.Trim(part, "{}")
		part = strings.TrimPrefix(part, ":")

		// Capitalize first letter
		if len(part) > 0 {
			result.WriteString(strings.ToUpper(part[:1]))
			if len(part) > 1 {
				result.WriteString(part[1:])
			}
		}
	}

	opID := result.String()

	// For root path, add "Root" suffix
	if opID == strings.ToLower(method) {
		opID += "Root"
	}

	// Add suffix for paths ending with / to differentiate from non-trailing slash
	if hasTrailingSlash {
		opID += "ById"
	}

	return opID
}

// handlerToSummary converts handler name to summary
func handlerToSummary(handler string) string {
	// Split by dots and take last part
	parts := strings.Split(handler, ".")
	name := parts[len(parts)-1]

	// Convert camelCase to words
	var result strings.Builder
	for i, r := range name {
		if i > 0 && r >= 'A' && r <= 'Z' {
			result.WriteByte(' ')
		}
		result.WriteRune(r)
	}

	return result.String()
}

// httpStatusText returns the text for an HTTP status code
func httpStatusText(code int) string {
	switch code {
	case 200:
		return "OK"
	case 201:
		return "Created"
	case 204:
		return "No Content"
	case 400:
		return "Bad Request"
	case 401:
		return "Unauthorized"
	case 403:
		return "Forbidden"
	case 404:
		return "Not Found"
	case 409:
		return "Conflict"
	case 422:
		return "Unprocessable Entity"
	case 500:
		return "Internal Server Error"
	default:
		return "Response"
	}
}

// linkTypesToEndpoint adds request/response type references to the endpoint
func linkTypesToEndpoint(ep *analyzer.Endpoint, extracted *analyzer.ExtractedTypes, pkg *packages.Package) {
	if extracted == nil {
		return
	}

	// Link request types to RequestBody
	if len(extracted.RequestTypes) > 0 && ep.RequestBody == nil {
		t := extracted.RequestTypes[0]
		schemaRef := typeToSchemaRef(t)
		if schemaRef != nil {
			ep.RequestBody = &analyzer.RequestBody{
				Required: true,
				Content: map[string]analyzer.MediaType{
					"application/json": {
						Schema: schemaRef,
					},
				},
			}
		}
	}

	// Link response types to Responses
	if len(extracted.ResponseTypes) > 0 {
		t := extracted.ResponseTypes[0]
		schemaRef := typeToSchemaRef(t)
		if schemaRef != nil {
			if ep.Responses == nil {
				ep.Responses = make(map[int]analyzer.Response)
			}
			// Only add if not already set from comments with schema content
			existing, exists := ep.Responses[200]
			if !exists || len(existing.Content) == 0 {
				ep.Responses[200] = analyzer.Response{
					Description: "OK",
					Content: map[string]analyzer.MediaType{
						"application/json": {
							Schema: schemaRef,
						},
					},
				}
			}
		}
	}
}

// typeToSchemaRef converts a Go type to a schema reference
func typeToSchemaRef(t types.Type) *analyzer.Schema {
	if t == nil {
		return nil
	}

	switch typ := t.(type) {
	case *types.Named:
		typeName := typ.Obj().Name()
		pkgPath := ""
		if typ.Obj().Pkg() != nil {
			pkgPath = typ.Obj().Pkg().Path()
		}

		// Handle well-known stdlib types inline instead of as refs
		if isStdlibType(pkgPath) {
			return stdlibTypeToSchema(pkgPath, typeName, typ.Underlying())
		}

		// Return a reference to the schema for user-defined types
		return &analyzer.Schema{
			Ref: "#/components/schemas/" + typeName,
		}

	case *types.Pointer:
		schema := typeToSchemaRef(typ.Elem())
		if schema != nil {
			schema.Nullable = true
		}
		return schema

	case *types.Slice:
		elemSchema := typeToSchemaRef(typ.Elem())
		if elemSchema != nil {
			return &analyzer.Schema{
				Type:  "array",
				Items: elemSchema,
			}
		}
		return &analyzer.Schema{Type: "array"}

	case *types.Map:
		valueSchema := typeToSchemaRef(typ.Elem())
		return &analyzer.Schema{
			Type:                 "object",
			AdditionalProperties: valueSchema,
		}

	case *types.Struct:
		return &analyzer.Schema{Type: "object"}

	case *types.Basic:
		return basicTypeToSchema(typ)

	case *types.Interface:
		return &analyzer.Schema{Type: "object"}

	default:
		return &analyzer.Schema{Type: "object"}
	}
}

// isStdlibType checks if a package path is from the standard library
func isStdlibType(pkgPath string) bool {
	if pkgPath == "" {
		return false
	}
	stdlibPrefixes := []string{
		"net/", "time", "io", "os", "fmt", "strings", "bytes",
		"encoding/", "crypto/", "context", "sync", "database/",
	}
	for _, prefix := range stdlibPrefixes {
		if pkgPath == prefix || (len(pkgPath) > len(prefix) && pkgPath[:len(prefix)] == prefix) {
			return true
		}
	}
	// If no dots in path, it's likely stdlib
	return !strings.Contains(pkgPath, ".")
}

// stdlibTypeToSchema handles stdlib types
func stdlibTypeToSchema(pkgPath, typeName string, underlying types.Type) *analyzer.Schema {
	fullName := pkgPath + "." + typeName

	switch fullName {
	case "time.Time":
		return &analyzer.Schema{Type: "string", Format: "date-time"}
	case "time.Duration":
		return &analyzer.Schema{Type: "integer", Format: "int64"}
	case "net/http.Header":
		return &analyzer.Schema{
			Type: "object",
			AdditionalProperties: &analyzer.Schema{
				Type:  "array",
				Items: &analyzer.Schema{Type: "string"},
			},
		}
	case "net/url.URL":
		return &analyzer.Schema{Type: "string", Format: "uri"}
	}

	// For other stdlib types, try to use the underlying type
	if underlying != nil {
		return typeToSchemaRef(underlying)
	}

	return &analyzer.Schema{Type: "object"}
}

// basicTypeToSchema converts basic Go types to schema
func basicTypeToSchema(t *types.Basic) *analyzer.Schema {
	switch t.Kind() {
	case types.Bool:
		return &analyzer.Schema{Type: "boolean"}
	case types.Int, types.Int8, types.Int16, types.Int32,
		types.Uint, types.Uint8, types.Uint16, types.Uint32:
		return &analyzer.Schema{Type: "integer", Format: "int32"}
	case types.Int64, types.Uint64:
		return &analyzer.Schema{Type: "integer", Format: "int64"}
	case types.Float32:
		return &analyzer.Schema{Type: "number", Format: "float"}
	case types.Float64:
		return &analyzer.Schema{Type: "number", Format: "double"}
	case types.String:
		return &analyzer.Schema{Type: "string"}
	default:
		return &analyzer.Schema{Type: "string"}
	}
}
