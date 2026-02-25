package templates

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bitnob/gospec/internal/config"
	"github.com/bitnob/gospec/pkg/spec"
)

//go:embed template.html
var templateFS embed.FS

// Engine generates documentation from OpenAPI specs
type Engine struct {
	cfg  *config.Config
	spec *spec.OpenAPI
}

// NewEngine creates a new template engine
func NewEngine(cfg *config.Config, s *spec.OpenAPI) *Engine {
	return &Engine{
		cfg:  cfg,
		spec: s,
	}
}

// TemplateData holds all data passed to the template
type TemplateData struct {
	Title        string
	Description  string
	Version      string
	BaseURL      string
	Servers      []spec.Server
	Groups       []EndpointGroup
	Schemas      map[string]*spec.Schema
	SpecJSON     template.JS
	Logo         string
	PrimaryColor string
}

// EndpointGroup groups endpoints by tag
type EndpointGroup struct {
	Name        string
	Description string
	Endpoints   []EndpointView
}

// EndpointView represents an endpoint for display
type EndpointView struct {
	Method      string
	Path        string
	Summary     string
	Description string
	OperationID string
	Deprecated  bool
	Parameters  []spec.Parameter
	RequestBody *RequestBodyView
	Responses   []ResponseView
	Tags        []string
}

// RequestBodyView represents a request body for display
type RequestBodyView struct {
	Description string
	Required    bool
	ContentType string
	Schema      *spec.Schema
	Example     string
}

// ResponseView represents a response for display
type ResponseView struct {
	StatusCode  string
	Description string
	ContentType string
	Schema      *spec.Schema
	Example     string
}

// Generate creates the documentation HTML
func (e *Engine) Generate(w io.Writer) error {
	tmplContent, err := templateFS.ReadFile("template.html")
	if err != nil {
		return fmt.Errorf("failed to read template: %w", err)
	}

	tmpl, err := template.New("docs").Funcs(template.FuncMap{
		"methodColor":  methodColor,
		"lower":        strings.ToLower,
		"schemaToJSON": schemaToJSON,
		"hasContent": func(r ResponseView) bool {
			return r.Schema != nil
		},
	}).Parse(string(tmplContent))
	if err != nil {
		return fmt.Errorf("failed to parse template: %w", err)
	}

	data := e.buildTemplateData()

	return tmpl.Execute(w, data)
}

// GenerateToFile writes documentation to a file
func (e *Engine) GenerateToFile(path string) error {
	// Ensure directory exists
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	var buf bytes.Buffer
	if err := e.Generate(&buf); err != nil {
		return err
	}

	return os.WriteFile(path, buf.Bytes(), 0644)
}

// buildTemplateData converts the OpenAPI spec to template data
func (e *Engine) buildTemplateData() TemplateData {
	// Determine base URL from servers
	baseURL := "http://localhost:8080"
	if len(e.spec.Servers) > 0 {
		baseURL = strings.TrimSuffix(e.spec.Servers[0].URL, "/")
	}

	data := TemplateData{
		Title:        e.spec.Info.Title,
		Description:  e.spec.Info.Description,
		Version:      e.spec.Info.Version,
		BaseURL:      baseURL,
		Servers:      e.spec.Servers,
		Schemas:      e.spec.Components.Schemas,
		PrimaryColor: "#6366f1", // Default indigo
	}

	// Apply config overrides
	if e.cfg.Docs.Logo != "" {
		data.Logo = e.cfg.Docs.Logo
	}
	if e.cfg.Docs.Colors.Primary != "" {
		data.PrimaryColor = e.cfg.Docs.Colors.Primary
	}

	// Convert spec to JSON for client-side use
	specJSON, _ := json.Marshal(e.spec)
	data.SpecJSON = template.JS(specJSON)

	// Group endpoints by tag
	groups := make(map[string]*EndpointGroup)

	for path, pathItem := range e.spec.Paths {
		e.addOperationToGroups(groups, path, "GET", pathItem.Get)
		e.addOperationToGroups(groups, path, "POST", pathItem.Post)
		e.addOperationToGroups(groups, path, "PUT", pathItem.Put)
		e.addOperationToGroups(groups, path, "DELETE", pathItem.Delete)
		e.addOperationToGroups(groups, path, "PATCH", pathItem.Patch)
		e.addOperationToGroups(groups, path, "HEAD", pathItem.Head)
		e.addOperationToGroups(groups, path, "OPTIONS", pathItem.Options)
	}

	// Sort groups
	var sortedGroups []EndpointGroup
	for _, g := range groups {
		// Sort endpoints within group
		sort.Slice(g.Endpoints, func(i, j int) bool {
			return g.Endpoints[i].Path < g.Endpoints[j].Path
		})
		sortedGroups = append(sortedGroups, *g)
	}
	sort.Slice(sortedGroups, func(i, j int) bool {
		return sortedGroups[i].Name < sortedGroups[j].Name
	})

	data.Groups = sortedGroups

	return data
}

// addOperationToGroups adds an operation to the appropriate group
func (e *Engine) addOperationToGroups(groups map[string]*EndpointGroup, path, method string, op *spec.Operation) {
	if op == nil {
		return
	}

	// Determine tag
	tag := "default"
	if len(op.Tags) > 0 {
		tag = op.Tags[0]
	}

	// Get or create group
	group, ok := groups[tag]
	if !ok {
		group = &EndpointGroup{Name: tag}
		// Find tag description
		for _, t := range e.spec.Tags {
			if t.Name == tag {
				group.Description = t.Description
				break
			}
		}
		groups[tag] = group
	}

	// Build endpoint view
	ep := EndpointView{
		Method:      method,
		Path:        path,
		Summary:     op.Summary,
		Description: op.Description,
		OperationID: op.OperationID,
		Deprecated:  op.Deprecated,
		Parameters:  op.Parameters,
		Tags:        op.Tags,
	}

	// Convert request body
	if op.RequestBody != nil {
		ep.RequestBody = &RequestBodyView{
			Description: op.RequestBody.Description,
			Required:    op.RequestBody.Required,
		}
		for ct, mt := range op.RequestBody.Content {
			ep.RequestBody.ContentType = ct
			ep.RequestBody.Schema = mt.Schema
			if mt.Example != nil {
				exampleJSON, _ := json.MarshalIndent(mt.Example, "", "  ")
				ep.RequestBody.Example = string(exampleJSON)
			} else if mt.Schema != nil {
				ep.RequestBody.Example = generateExampleFromSchema(mt.Schema)
			}
			break
		}
	}

	// Convert responses
	for code, resp := range op.Responses {
		rv := ResponseView{
			StatusCode:  code,
			Description: resp.Description,
		}
		for ct, mt := range resp.Content {
			rv.ContentType = ct
			rv.Schema = mt.Schema
			if mt.Example != nil {
				exampleJSON, _ := json.MarshalIndent(mt.Example, "", "  ")
				rv.Example = string(exampleJSON)
			} else if mt.Schema != nil {
				rv.Example = generateExampleFromSchema(mt.Schema)
			}
			break
		}
		ep.Responses = append(ep.Responses, rv)
	}

	// Sort responses by status code
	sort.Slice(ep.Responses, func(i, j int) bool {
		return ep.Responses[i].StatusCode < ep.Responses[j].StatusCode
	})

	group.Endpoints = append(group.Endpoints, ep)
}

// methodColor returns a CSS color class for HTTP methods
func methodColor(method string) string {
	switch strings.ToUpper(method) {
	case "GET":
		return "method-get"
	case "POST":
		return "method-post"
	case "PUT":
		return "method-put"
	case "DELETE":
		return "method-delete"
	case "PATCH":
		return "method-patch"
	default:
		return "method-default"
	}
}

// schemaToJSON converts a schema to a JSON representation
func schemaToJSON(s *spec.Schema) string {
	if s == nil {
		return "{}"
	}
	data, _ := json.MarshalIndent(s, "", "  ")
	return string(data)
}

// generateExampleFromSchema creates an example JSON from a schema
func generateExampleFromSchema(s *spec.Schema) string {
	if s == nil {
		return "{}"
	}

	example := buildExampleValue(s, 0)
	data, _ := json.MarshalIndent(example, "", "  ")
	return string(data)
}

// buildExampleValue recursively builds an example value
func buildExampleValue(s *spec.Schema, depth int) any {
	if depth > 5 {
		return nil
	}

	if s.Example != nil {
		return s.Example
	}

	if s.Ref != "" {
		return map[string]any{"$ref": s.Ref}
	}

	switch s.Type {
	case "string":
		if s.Format == "date-time" {
			return "2024-01-15T09:30:00Z"
		}
		if s.Format == "email" {
			return "user@example.com"
		}
		if s.Format == "uuid" {
			return "550e8400-e29b-41d4-a716-446655440000"
		}
		if s.Format == "uri" {
			return "https://example.com"
		}
		if len(s.Enum) > 0 {
			return s.Enum[0]
		}
		return "string"

	case "integer":
		return 0

	case "number":
		return 0.0

	case "boolean":
		return true

	case "array":
		if s.Items != nil {
			return []any{buildExampleValue(s.Items, depth+1)}
		}
		return []any{}

	case "object":
		obj := make(map[string]any)
		for name, prop := range s.Properties {
			obj[name] = buildExampleValue(prop, depth+1)
		}
		return obj

	default:
		return nil
	}
}
