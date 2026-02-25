package analyzer

import (
	"encoding/json"
)

// Endpoint represents an API endpoint extracted from source code
type Endpoint struct {
	// HTTP method (GET, POST, PUT, DELETE, PATCH)
	Method string `json:"method"`

	// URL path with parameters (e.g., /users/{id})
	Path string `json:"path"`

	// Handler function name (e.g., "CreateUser")
	Handler string `json:"handler"`

	// Package path containing the handler
	Package string `json:"package"`

	// File path where handler is defined
	File string `json:"file"`

	// Line number of handler definition
	Line int `json:"line"`

	// Short summary of the endpoint
	Summary string `json:"summary,omitempty"`

	// Detailed description
	Description string `json:"description,omitempty"`

	// Operation ID (unique identifier)
	OperationID string `json:"operationId,omitempty"`

	// Tags for grouping endpoints
	Tags []string `json:"tags,omitempty"`

	// Path, query, header, and cookie parameters
	Parameters []Parameter `json:"parameters,omitempty"`

	// Request body specification
	RequestBody *RequestBody `json:"requestBody,omitempty"`

	// Response specifications by status code
	Responses map[int]Response `json:"responses,omitempty"`

	// Security requirements
	Security []SecurityRequirement `json:"security,omitempty"`

	// Whether endpoint is deprecated
	Deprecated bool `json:"deprecated,omitempty"`

	// External documentation
	ExternalDocs *ExternalDocs `json:"externalDocs,omitempty"`
}

// Parameter represents a request parameter
type Parameter struct {
	// Parameter name
	Name string `json:"name"`

	// Location: path, query, header, cookie
	In string `json:"in"`

	// Description
	Description string `json:"description,omitempty"`

	// Whether parameter is required
	Required bool `json:"required,omitempty"`

	// Whether parameter is deprecated
	Deprecated bool `json:"deprecated,omitempty"`

	// Schema of the parameter
	Schema *Schema `json:"schema,omitempty"`

	// Example value
	Example any `json:"example,omitempty"`
}

// RequestBody represents a request body
type RequestBody struct {
	// Description of the request body
	Description string `json:"description,omitempty"`

	// Whether request body is required
	Required bool `json:"required,omitempty"`

	// Content by media type
	Content map[string]MediaType `json:"content,omitempty"`
}

// Response represents an API response
type Response struct {
	// Description of the response
	Description string `json:"description"`

	// Content by media type
	Content map[string]MediaType `json:"content,omitempty"`

	// Response headers
	Headers map[string]Header `json:"headers,omitempty"`
}

// MediaType represents content for a specific media type
type MediaType struct {
	// Schema of the content
	Schema *Schema `json:"schema,omitempty"`

	// Example value
	Example any `json:"example,omitempty"`

	// Multiple examples
	Examples map[string]Example `json:"examples,omitempty"`
}

// Header represents a response header
type Header struct {
	Description string  `json:"description,omitempty"`
	Schema      *Schema `json:"schema,omitempty"`
}

// Example represents an example value
type Example struct {
	Summary     string `json:"summary,omitempty"`
	Description string `json:"description,omitempty"`
	Value       any    `json:"value,omitempty"`
}

// Schema represents a JSON Schema for request/response bodies
type Schema struct {
	// Reference to another schema
	Ref string `json:"$ref,omitempty"`

	// Type: string, number, integer, boolean, array, object
	Type string `json:"type,omitempty"`

	// Format: date-time, email, uri, uuid, etc.
	Format string `json:"format,omitempty"`

	// Title of the schema
	Title string `json:"title,omitempty"`

	// Description
	Description string `json:"description,omitempty"`

	// Default value
	Default any `json:"default,omitempty"`

	// Example value
	Example any `json:"example,omitempty"`

	// Enum values
	Enum []any `json:"enum,omitempty"`

	// String constraints
	MinLength *int   `json:"minLength,omitempty"`
	MaxLength *int   `json:"maxLength,omitempty"`
	Pattern   string `json:"pattern,omitempty"`

	// Number constraints
	Minimum          *float64 `json:"minimum,omitempty"`
	Maximum          *float64 `json:"maximum,omitempty"`
	ExclusiveMinimum *float64 `json:"exclusiveMinimum,omitempty"`
	ExclusiveMaximum *float64 `json:"exclusiveMaximum,omitempty"`
	MultipleOf       *float64 `json:"multipleOf,omitempty"`

	// Array constraints
	Items    *Schema `json:"items,omitempty"`
	MinItems *int    `json:"minItems,omitempty"`
	MaxItems *int    `json:"maxItems,omitempty"`

	// Object properties
	Properties           map[string]*Schema `json:"properties,omitempty"`
	Required             []string           `json:"required,omitempty"`
	AdditionalProperties any                `json:"additionalProperties,omitempty"`

	// Composition
	AllOf []*Schema `json:"allOf,omitempty"`
	OneOf []*Schema `json:"oneOf,omitempty"`
	AnyOf []*Schema `json:"anyOf,omitempty"`
	Not   *Schema   `json:"not,omitempty"`

	// Nullable (OpenAPI 3.0 style)
	Nullable bool `json:"nullable,omitempty"`

	// Read/write only
	ReadOnly  bool `json:"readOnly,omitempty"`
	WriteOnly bool `json:"writeOnly,omitempty"`

	// Deprecated
	Deprecated bool `json:"deprecated,omitempty"`

	// Go type information (internal use)
	GoType    string `json:"-"`
	GoPackage string `json:"-"`
}

// SecurityRequirement represents security requirements for an operation
type SecurityRequirement map[string][]string

// ExternalDocs represents external documentation
type ExternalDocs struct {
	Description string `json:"description,omitempty"`
	URL         string `json:"url"`
}

// AnalysisResult contains the complete analysis output
type AnalysisResult struct {
	// All discovered endpoints
	Endpoints []Endpoint `json:"endpoints"`

	// All schemas (components/schemas)
	Schemas map[string]*Schema `json:"schemas"`

	// Security schemes discovered
	SecuritySchemes map[string]SecurityScheme `json:"securitySchemes,omitempty"`

	// Tags with descriptions
	Tags []Tag `json:"tags,omitempty"`

	// Errors encountered during analysis
	Errors []AnalysisError `json:"errors,omitempty"`

	// Analysis statistics
	Stats AnalysisStats `json:"stats"`
}

// SecurityScheme represents an OpenAPI security scheme
type SecurityScheme struct {
	Type         string `json:"type"`
	Scheme       string `json:"scheme,omitempty"`
	BearerFormat string `json:"bearerFormat,omitempty"`
	In           string `json:"in,omitempty"`
	Name         string `json:"name,omitempty"`
	Description  string `json:"description,omitempty"`
}

// Tag represents an OpenAPI tag
type Tag struct {
	Name         string        `json:"name"`
	Description  string        `json:"description,omitempty"`
	ExternalDocs *ExternalDocs `json:"externalDocs,omitempty"`
}

// AnalysisError represents an error during analysis
type AnalysisError struct {
	File    string `json:"file"`
	Line    int    `json:"line"`
	Message string `json:"message"`
	Type    string `json:"type"` // warning, error
}

// AnalysisStats contains statistics about the analysis
type AnalysisStats struct {
	PackagesAnalyzed int           `json:"packagesAnalyzed"`
	FilesAnalyzed    int           `json:"filesAnalyzed"`
	EndpointsFound   int           `json:"endpointsFound"`
	SchemasGenerated int           `json:"schemasGenerated"`
	Duration         string        `json:"duration"`
	CacheHits        int           `json:"cacheHits"`
	CacheMisses      int           `json:"cacheMisses"`
}

// String returns a JSON representation of the result
func (r *AnalysisResult) String() string {
	data, _ := json.MarshalIndent(r, "", "  ")
	return string(data)
}
