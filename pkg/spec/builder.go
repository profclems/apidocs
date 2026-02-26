package spec

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/bitnob/apidocs/internal/config"
	"github.com/bitnob/apidocs/pkg/analyzer"
	"gopkg.in/yaml.v3"
)

// OpenAPI represents an OpenAPI 3.1 document
type OpenAPI struct {
	OpenAPI    string                `json:"openapi" yaml:"openapi"`
	Info       Info                  `json:"info" yaml:"info"`
	Servers    []Server              `json:"servers,omitempty" yaml:"servers,omitempty"`
	Paths      map[string]PathItem   `json:"paths" yaml:"paths"`
	Components *Components           `json:"components,omitempty" yaml:"components,omitempty"`
	Security   []SecurityRequirement `json:"security,omitempty" yaml:"security,omitempty"`
	Tags       []Tag                 `json:"tags,omitempty" yaml:"tags,omitempty"`
}

// Info contains API metadata
type Info struct {
	Title          string   `json:"title" yaml:"title"`
	Description    string   `json:"description,omitempty" yaml:"description,omitempty"`
	TermsOfService string   `json:"termsOfService,omitempty" yaml:"termsOfService,omitempty"`
	Contact        *Contact `json:"contact,omitempty" yaml:"contact,omitempty"`
	License        *License `json:"license,omitempty" yaml:"license,omitempty"`
	Version        string   `json:"version" yaml:"version"`
}

// Contact contains contact information
type Contact struct {
	Name  string `json:"name,omitempty" yaml:"name,omitempty"`
	URL   string `json:"url,omitempty" yaml:"url,omitempty"`
	Email string `json:"email,omitempty" yaml:"email,omitempty"`
}

// License contains license information
type License struct {
	Name string `json:"name" yaml:"name"`
	URL  string `json:"url,omitempty" yaml:"url,omitempty"`
}

// Server contains server information
type Server struct {
	URL         string `json:"url" yaml:"url"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
}

// PathItem contains operations for a path
type PathItem struct {
	Get     *Operation `json:"get,omitempty" yaml:"get,omitempty"`
	Post    *Operation `json:"post,omitempty" yaml:"post,omitempty"`
	Put     *Operation `json:"put,omitempty" yaml:"put,omitempty"`
	Delete  *Operation `json:"delete,omitempty" yaml:"delete,omitempty"`
	Patch   *Operation `json:"patch,omitempty" yaml:"patch,omitempty"`
	Head    *Operation `json:"head,omitempty" yaml:"head,omitempty"`
	Options *Operation `json:"options,omitempty" yaml:"options,omitempty"`
}

// Operation represents an API operation
type Operation struct {
	Tags         []string              `json:"tags,omitempty" yaml:"tags,omitempty"`
	Summary      string                `json:"summary,omitempty" yaml:"summary,omitempty"`
	Description  string                `json:"description,omitempty" yaml:"description,omitempty"`
	OperationID  string                `json:"operationId,omitempty" yaml:"operationId,omitempty"`
	Parameters   []Parameter           `json:"parameters,omitempty" yaml:"parameters,omitempty"`
	RequestBody  *RequestBody          `json:"requestBody,omitempty" yaml:"requestBody,omitempty"`
	Responses    map[string]Response   `json:"responses" yaml:"responses"`
	Security     []SecurityRequirement `json:"security,omitempty" yaml:"security,omitempty"`
	Deprecated   bool                  `json:"deprecated,omitempty" yaml:"deprecated,omitempty"`
	ExternalDocs *ExternalDocs         `json:"externalDocs,omitempty" yaml:"externalDocs,omitempty"`
}

// Parameter represents an operation parameter
type Parameter struct {
	Name        string  `json:"name" yaml:"name"`
	In          string  `json:"in" yaml:"in"`
	Description string  `json:"description,omitempty" yaml:"description,omitempty"`
	Required    bool    `json:"required,omitempty" yaml:"required,omitempty"`
	Deprecated  bool    `json:"deprecated,omitempty" yaml:"deprecated,omitempty"`
	Schema      *Schema `json:"schema,omitempty" yaml:"schema,omitempty"`
	Example     any     `json:"example,omitempty" yaml:"example,omitempty"`
}

// RequestBody represents a request body
type RequestBody struct {
	Description string               `json:"description,omitempty" yaml:"description,omitempty"`
	Required    bool                 `json:"required,omitempty" yaml:"required,omitempty"`
	Content     map[string]MediaType `json:"content" yaml:"content"`
}

// Response represents an API response
type Response struct {
	Description string               `json:"description" yaml:"description"`
	Headers     map[string]Header    `json:"headers,omitempty" yaml:"headers,omitempty"`
	Content     map[string]MediaType `json:"content,omitempty" yaml:"content,omitempty"`
}

// Header represents a response header
type Header struct {
	Description string  `json:"description,omitempty" yaml:"description,omitempty"`
	Schema      *Schema `json:"schema,omitempty" yaml:"schema,omitempty"`
}

// MediaType represents content for a media type
type MediaType struct {
	Schema   *Schema            `json:"schema,omitempty" yaml:"schema,omitempty"`
	Example  any                `json:"example,omitempty" yaml:"example,omitempty"`
	Examples map[string]Example `json:"examples,omitempty" yaml:"examples,omitempty"`
}

// Example represents an example value
type Example struct {
	Summary     string `json:"summary,omitempty" yaml:"summary,omitempty"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	Value       any    `json:"value,omitempty" yaml:"value,omitempty"`
}

// Schema represents a JSON Schema
type Schema struct {
	Ref                  string             `json:"$ref,omitempty" yaml:"$ref,omitempty"`
	Type                 string             `json:"type,omitempty" yaml:"type,omitempty"`
	Format               string             `json:"format,omitempty" yaml:"format,omitempty"`
	Title                string             `json:"title,omitempty" yaml:"title,omitempty"`
	Description          string             `json:"description,omitempty" yaml:"description,omitempty"`
	Default              any                `json:"default,omitempty" yaml:"default,omitempty"`
	Example              any                `json:"example,omitempty" yaml:"example,omitempty"`
	Enum                 []any              `json:"enum,omitempty" yaml:"enum,omitempty"`
	MinLength            *int               `json:"minLength,omitempty" yaml:"minLength,omitempty"`
	MaxLength            *int               `json:"maxLength,omitempty" yaml:"maxLength,omitempty"`
	Pattern              string             `json:"pattern,omitempty" yaml:"pattern,omitempty"`
	Minimum              *float64           `json:"minimum,omitempty" yaml:"minimum,omitempty"`
	Maximum              *float64           `json:"maximum,omitempty" yaml:"maximum,omitempty"`
	Items                *Schema            `json:"items,omitempty" yaml:"items,omitempty"`
	MinItems             *int               `json:"minItems,omitempty" yaml:"minItems,omitempty"`
	MaxItems             *int               `json:"maxItems,omitempty" yaml:"maxItems,omitempty"`
	Properties           map[string]*Schema `json:"properties,omitempty" yaml:"properties,omitempty"`
	Required             []string           `json:"required,omitempty" yaml:"required,omitempty"`
	AdditionalProperties any                `json:"additionalProperties,omitempty" yaml:"additionalProperties,omitempty"`
	AllOf                []*Schema          `json:"allOf,omitempty" yaml:"allOf,omitempty"`
	OneOf                []*Schema          `json:"oneOf,omitempty" yaml:"oneOf,omitempty"`
	AnyOf                []*Schema          `json:"anyOf,omitempty" yaml:"anyOf,omitempty"`
	Nullable             bool               `json:"nullable,omitempty" yaml:"nullable,omitempty"`
	ReadOnly             bool               `json:"readOnly,omitempty" yaml:"readOnly,omitempty"`
	WriteOnly            bool               `json:"writeOnly,omitempty" yaml:"writeOnly,omitempty"`
	Deprecated           bool               `json:"deprecated,omitempty" yaml:"deprecated,omitempty"`

	// ResolvedItemSchema is populated by the template engine for array types
	// It contains the resolved schema of the array items (not serialized to output)
	ResolvedItemSchema *Schema `json:"-" yaml:"-"`

	// ResolvedRefSchema is populated by the template engine for $ref properties
	// It contains the resolved schema of the reference (not serialized to output)
	ResolvedRefSchema *Schema `json:"-" yaml:"-"`
}

// Components contains reusable components
type Components struct {
	Schemas         map[string]*Schema         `json:"schemas,omitempty" yaml:"schemas,omitempty"`
	SecuritySchemes map[string]*SecurityScheme `json:"securitySchemes,omitempty" yaml:"securitySchemes,omitempty"`
	Parameters      map[string]*Parameter      `json:"parameters,omitempty" yaml:"parameters,omitempty"`
	RequestBodies   map[string]*RequestBody    `json:"requestBodies,omitempty" yaml:"requestBodies,omitempty"`
	Responses       map[string]*Response       `json:"responses,omitempty" yaml:"responses,omitempty"`
	Headers         map[string]*Header         `json:"headers,omitempty" yaml:"headers,omitempty"`
}

// SecurityScheme represents a security scheme
type SecurityScheme struct {
	Type         string `json:"type" yaml:"type"`
	Scheme       string `json:"scheme,omitempty" yaml:"scheme,omitempty"`
	BearerFormat string `json:"bearerFormat,omitempty" yaml:"bearerFormat,omitempty"`
	In           string `json:"in,omitempty" yaml:"in,omitempty"`
	Name         string `json:"name,omitempty" yaml:"name,omitempty"`
	Description  string `json:"description,omitempty" yaml:"description,omitempty"`
}

// SecurityRequirement represents a security requirement
type SecurityRequirement map[string][]string

// Tag represents an API tag
type Tag struct {
	Name         string        `json:"name" yaml:"name"`
	Description  string        `json:"description,omitempty" yaml:"description,omitempty"`
	ExternalDocs *ExternalDocs `json:"externalDocs,omitempty" yaml:"externalDocs,omitempty"`
}

// ExternalDocs represents external documentation
type ExternalDocs struct {
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	URL         string `json:"url" yaml:"url"`
}

// Builder constructs an OpenAPI document from analysis results
type Builder struct {
	cfg    *config.Config
	result *analyzer.AnalysisResult
	doc    *OpenAPI
}

// NewBuilder creates a new spec builder
func NewBuilder(cfg *config.Config, result *analyzer.AnalysisResult) *Builder {
	return &Builder{
		cfg:    cfg,
		result: result,
	}
}

// Build constructs the OpenAPI document
func (b *Builder) Build() *OpenAPI {
	b.doc = &OpenAPI{
		OpenAPI: "3.1.0",
		Paths:   make(map[string]PathItem),
		Components: &Components{
			Schemas:         make(map[string]*Schema),
			SecuritySchemes: make(map[string]*SecurityScheme),
		},
	}

	b.buildInfo()
	b.buildServers()
	b.buildSecuritySchemes()
	b.buildPaths()
	b.buildSchemas()
	b.buildTags()

	return b.doc
}

// buildInfo populates the Info section
func (b *Builder) buildInfo() {
	b.doc.Info = Info{
		Title:       b.cfg.Info.Title,
		Description: b.cfg.Info.Description,
		Version:     b.cfg.Info.Version,
	}

	if b.cfg.Info.Contact.Name != "" || b.cfg.Info.Contact.Email != "" {
		b.doc.Info.Contact = &Contact{
			Name:  b.cfg.Info.Contact.Name,
			Email: b.cfg.Info.Contact.Email,
			URL:   b.cfg.Info.Contact.URL,
		}
	}

	if b.cfg.Info.License.Name != "" {
		b.doc.Info.License = &License{
			Name: b.cfg.Info.License.Name,
			URL:  b.cfg.Info.License.URL,
		}
	}
}

// buildServers populates the Servers section
func (b *Builder) buildServers() {
	for _, s := range b.cfg.Servers {
		b.doc.Servers = append(b.doc.Servers, Server{
			URL:         s.URL,
			Description: s.Description,
		})
	}
}

// buildSecuritySchemes populates security schemes
func (b *Builder) buildSecuritySchemes() {
	for name, scheme := range b.cfg.Security {
		b.doc.Components.SecuritySchemes[name] = &SecurityScheme{
			Type:         scheme.Type,
			Scheme:       scheme.Scheme,
			BearerFormat: scheme.BearerFormat,
			In:           scheme.In,
			Name:         scheme.Name,
		}
	}
}

// buildPaths populates the Paths section from endpoints
func (b *Builder) buildPaths() {
	for _, ep := range b.result.Endpoints {
		pathItem, ok := b.doc.Paths[ep.Path]
		if !ok {
			pathItem = PathItem{}
		}

		op := b.endpointToOperation(ep)

		switch ep.Method {
		case "GET":
			pathItem.Get = op
		case "POST":
			pathItem.Post = op
		case "PUT":
			pathItem.Put = op
		case "DELETE":
			pathItem.Delete = op
		case "PATCH":
			pathItem.Patch = op
		case "HEAD":
			pathItem.Head = op
		case "OPTIONS":
			pathItem.Options = op
		}

		b.doc.Paths[ep.Path] = pathItem
	}
}

// endpointToOperation converts an endpoint to an operation
func (b *Builder) endpointToOperation(ep analyzer.Endpoint) *Operation {
	op := &Operation{
		Tags:        ep.Tags,
		Summary:     ep.Summary,
		Description: ep.Description,
		OperationID: ep.OperationID,
		Deprecated:  ep.Deprecated,
		Responses:   make(map[string]Response),
	}

	// Convert parameters (filter out "body" params - those become requestBody in OpenAPI 3.x)
	for _, p := range ep.Parameters {
		if p.In == "body" {
			// Convert body parameter to requestBody
			if op.RequestBody == nil {
				op.RequestBody = &RequestBody{
					Required:    p.Required,
					Description: p.Description,
					Content:     make(map[string]MediaType),
				}
				if p.Schema != nil {
					op.RequestBody.Content["application/json"] = MediaType{
						Schema: b.convertSchema(p.Schema),
					}
				}
			}
			continue
		}
		op.Parameters = append(op.Parameters, b.convertParameter(p))
	}

	// Convert request body from endpoint (takes precedence over body params)
	if ep.RequestBody != nil {
		op.RequestBody = b.convertRequestBody(ep.RequestBody)
	}

	// Convert responses
	for status, resp := range ep.Responses {
		op.Responses[fmt.Sprintf("%d", status)] = b.convertResponse(resp)
	}

	// Ensure at least one response
	if len(op.Responses) == 0 {
		op.Responses["200"] = Response{Description: "OK"}
	}

	// Convert security
	for _, sec := range ep.Security {
		op.Security = append(op.Security, SecurityRequirement(sec))
	}

	// Extract path parameters from path
	pathParams := extractPathParams(ep.Path)
	for _, name := range pathParams {
		found := false
		for _, p := range op.Parameters {
			if p.Name == name && p.In == "path" {
				found = true
				break
			}
		}
		if !found {
			op.Parameters = append(op.Parameters, Parameter{
				Name:     name,
				In:       "path",
				Required: true,
				Schema:   &Schema{Type: "string"},
			})
		}
	}

	return op
}

// convertParameter converts an analyzer parameter to spec parameter
func (b *Builder) convertParameter(p analyzer.Parameter) Parameter {
	param := Parameter{
		Name:        p.Name,
		In:          p.In,
		Description: p.Description,
		Required:    p.Required,
		Deprecated:  p.Deprecated,
		Example:     p.Example,
	}

	if p.Schema != nil {
		param.Schema = b.convertSchema(p.Schema)
	}

	return param
}

// convertRequestBody converts an analyzer request body
func (b *Builder) convertRequestBody(rb *analyzer.RequestBody) *RequestBody {
	body := &RequestBody{
		Description: rb.Description,
		Required:    rb.Required,
		Content:     make(map[string]MediaType),
	}

	for mt, content := range rb.Content {
		body.Content[mt] = MediaType{
			Schema:  b.convertSchema(content.Schema),
			Example: content.Example,
		}
	}

	return body
}

// convertResponse converts an analyzer response
func (b *Builder) convertResponse(r analyzer.Response) Response {
	resp := Response{
		Description: r.Description,
		Content:     make(map[string]MediaType),
		Headers:     make(map[string]Header),
	}

	for mt, content := range r.Content {
		resp.Content[mt] = MediaType{
			Schema:  b.convertSchema(content.Schema),
			Example: content.Example,
		}
	}

	for name, h := range r.Headers {
		resp.Headers[name] = Header{
			Description: h.Description,
			Schema:      b.convertSchema(h.Schema),
		}
	}

	return resp
}

// convertSchema converts an analyzer schema
func (b *Builder) convertSchema(s *analyzer.Schema) *Schema {
	if s == nil {
		return nil
	}

	schema := &Schema{
		Ref:         s.Ref,
		Type:        s.Type,
		Format:      s.Format,
		Title:       s.Title,
		Description: s.Description,
		Default:     s.Default,
		Example:     s.Example,
		Enum:        s.Enum,
		MinLength:   s.MinLength,
		MaxLength:   s.MaxLength,
		Pattern:     s.Pattern,
		Minimum:     s.Minimum,
		Maximum:     s.Maximum,
		MinItems:    s.MinItems,
		MaxItems:    s.MaxItems,
		Required:    s.Required,
		Nullable:    s.Nullable,
		ReadOnly:    s.ReadOnly,
		WriteOnly:   s.WriteOnly,
		Deprecated:  s.Deprecated,
	}

	// Handle AdditionalProperties - it can be a boolean or a schema
	if s.AdditionalProperties != nil {
		switch ap := s.AdditionalProperties.(type) {
		case *analyzer.Schema:
			schema.AdditionalProperties = b.convertSchema(ap)
		case bool:
			schema.AdditionalProperties = ap
		default:
			schema.AdditionalProperties = ap
		}
	}

	if s.Items != nil {
		schema.Items = b.convertSchema(s.Items)
	}

	if len(s.Properties) > 0 {
		schema.Properties = make(map[string]*Schema)
		for name, prop := range s.Properties {
			schema.Properties[name] = b.convertSchema(prop)
		}
	}

	for _, a := range s.AllOf {
		schema.AllOf = append(schema.AllOf, b.convertSchema(a))
	}

	for _, a := range s.OneOf {
		schema.OneOf = append(schema.OneOf, b.convertSchema(a))
	}

	for _, a := range s.AnyOf {
		schema.AnyOf = append(schema.AnyOf, b.convertSchema(a))
	}

	return schema
}

// buildSchemas adds component schemas
func (b *Builder) buildSchemas() {
	for name, s := range b.result.Schemas {
		b.doc.Components.Schemas[name] = b.convertSchema(s)
	}
}

// buildTags collects and sorts tags
func (b *Builder) buildTags() {
	tagSet := make(map[string]bool)

	for _, ep := range b.result.Endpoints {
		for _, tag := range ep.Tags {
			tagSet[tag] = true
		}
	}

	// Add tags from result
	for _, t := range b.result.Tags {
		b.doc.Tags = append(b.doc.Tags, Tag{
			Name:        t.Name,
			Description: t.Description,
		})
		delete(tagSet, t.Name)
	}

	// Add remaining tags
	var remaining []string
	for tag := range tagSet {
		remaining = append(remaining, tag)
	}
	sort.Strings(remaining)

	for _, tag := range remaining {
		b.doc.Tags = append(b.doc.Tags, Tag{Name: tag})
	}
}

// extractPathParams extracts parameter names from a path
func extractPathParams(path string) []string {
	var params []string
	for _, part := range strings.Split(path, "/") {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			params = append(params, part[1:len(part)-1])
		}
	}
	return params
}

// ToJSON returns the spec as JSON
func (doc *OpenAPI) ToJSON() ([]byte, error) {
	return json.MarshalIndent(doc, "", "  ")
}

// ToYAML returns the spec as YAML
func (doc *OpenAPI) ToYAML() ([]byte, error) {
	return yaml.Marshal(doc)
}
