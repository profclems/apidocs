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
	"regexp"
	"sort"
	"strings"

	"github.com/bitnob/apidocs/internal/config"
	"github.com/bitnob/apidocs/pkg/spec"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"gopkg.in/yaml.v3"
)

//go:embed template.html
var templateFS embed.FS

// Engine generates documentation from OpenAPI specs
type Engine struct {
	cfg    *config.Config
	spec   *spec.OpenAPI
	guides []Guide
	md     goldmark.Markdown
}

// GuideFrontmatter represents YAML frontmatter in guide markdown files
type GuideFrontmatter struct {
	Title       string `yaml:"title"`       // Override title from CLI
	Description string `yaml:"description"` // Subtitle/description
	Order       int    `yaml:"order"`       // Sort order (lower = first)
	Icon        string `yaml:"icon"`        // Icon name (optional)
	TOC         *bool  `yaml:"toc"`         // Show table of contents (default: true)
	TOCDepth    int    `yaml:"toc_depth"`   // Heading depth for TOC (default: 3)
}

// TOCItem represents a table of contents entry
type TOCItem struct {
	ID       string
	Text     string
	Level    int
	Children []TOCItem
}

// Guide represents a documentation guide
type Guide struct {
	Title       string
	Slug        string
	Path        string
	Content     template.HTML
	Description string
	Order       int
	Icon        string
	ShowTOC     bool
	TOC         []TOCItem
}

// NewEngine creates a new template engine
func NewEngine(cfg *config.Config, s *spec.OpenAPI) *Engine {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.Table),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(html.WithUnsafe()),
	)

	return &Engine{
		cfg:  cfg,
		spec: s,
		md:   md,
	}
}

// frontmatterRegex matches YAML frontmatter at the start of a file
var frontmatterRegex = regexp.MustCompile(`(?s)^---\n(.+?)\n---\n?`)

// AddGuide adds a guide from a markdown file
func (e *Engine) AddGuide(title, path string) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read guide %s: %w", path, err)
	}

	// Parse frontmatter if present
	var frontmatter GuideFrontmatter
	markdownContent := content

	if matches := frontmatterRegex.FindSubmatch(content); matches != nil {
		if err := yaml.Unmarshal(matches[1], &frontmatter); err != nil {
			return fmt.Errorf("failed to parse frontmatter in %s: %w", path, err)
		}
		// Remove frontmatter from content
		markdownContent = content[len(matches[0]):]
	}

	// Use frontmatter title if provided, otherwise use CLI title
	if frontmatter.Title != "" {
		title = frontmatter.Title
	}

	// Default TOC settings
	showTOC := true
	if frontmatter.TOC != nil {
		showTOC = *frontmatter.TOC
	}
	tocDepth := 3
	if frontmatter.TOCDepth > 0 {
		tocDepth = frontmatter.TOCDepth
	}

	// Extract TOC from markdown
	var toc []TOCItem
	if showTOC {
		toc = e.extractTOC(markdownContent, tocDepth)
	}

	// Render markdown to HTML
	var buf bytes.Buffer
	if err := e.md.Convert(markdownContent, &buf); err != nil {
		return fmt.Errorf("failed to render guide %s: %w", path, err)
	}

	slug := strings.ToLower(strings.ReplaceAll(title, " ", "-"))

	e.guides = append(e.guides, Guide{
		Title:       title,
		Slug:        slug,
		Path:        path,
		Content:     template.HTML(buf.String()),
		Description: frontmatter.Description,
		Order:       frontmatter.Order,
		Icon:        frontmatter.Icon,
		ShowTOC:     showTOC,
		TOC:         toc,
	})

	return nil
}

// extractTOC parses markdown and extracts headings for table of contents
func (e *Engine) extractTOC(content []byte, maxDepth int) []TOCItem {
	reader := text.NewReader(content)
	doc := e.md.Parser().Parse(reader)

	var items []TOCItem

	ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		heading, ok := node.(*ast.Heading)
		if !ok || heading.Level > maxDepth {
			return ast.WalkContinue, nil
		}

		// Extract heading text
		var textBuf bytes.Buffer
		for child := heading.FirstChild(); child != nil; child = child.NextSibling() {
			if textNode, ok := child.(*ast.Text); ok {
				textBuf.Write(textNode.Segment.Value(content))
			}
		}

		text := textBuf.String()
		id := strings.ToLower(strings.ReplaceAll(text, " ", "-"))
		// Remove special characters from ID
		id = regexp.MustCompile(`[^a-z0-9-]`).ReplaceAllString(id, "")

		items = append(items, TOCItem{
			ID:    id,
			Text:  text,
			Level: heading.Level,
		})

		return ast.WalkContinue, nil
	})

	return items
}

// TemplateData holds all data passed to the template
// LanguageConfig holds display info for a language
type LanguageConfig struct {
	ID          string // e.g., "go", "curl"
	Name        string // e.g., "Go", "cURL"
	PrismLang   string // e.g., "go", "bash"
	IsDefault   bool
}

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
	Guides       []Guide
	HasGuides    bool
	Languages    []LanguageConfig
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

// languageInfo maps language identifiers to their display config
var languageInfo = map[string]LanguageConfig{
	"curl":       {ID: "curl", Name: "cURL", PrismLang: "bash"},
	"go":         {ID: "go", Name: "Go", PrismLang: "go"},
	"javascript": {ID: "javascript", Name: "JavaScript", PrismLang: "javascript"},
	"js":         {ID: "javascript", Name: "JavaScript", PrismLang: "javascript"},
	"python":     {ID: "python", Name: "Python", PrismLang: "python"},
	"ruby":       {ID: "ruby", Name: "Ruby", PrismLang: "ruby"},
	"php":        {ID: "php", Name: "PHP", PrismLang: "php"},
	"java":       {ID: "java", Name: "Java", PrismLang: "java"},
	"csharp":     {ID: "csharp", Name: "C#", PrismLang: "csharp"},
	"rust":       {ID: "rust", Name: "Rust", PrismLang: "rust"},
	"swift":      {ID: "swift", Name: "Swift", PrismLang: "swift"},
	"kotlin":     {ID: "kotlin", Name: "Kotlin", PrismLang: "kotlin"},
}

// buildTemplateData converts the OpenAPI spec to template data
func (e *Engine) buildTemplateData() TemplateData {
	// Determine base URL from servers
	baseURL := "http://localhost:8080"
	if len(e.spec.Servers) > 0 {
		baseURL = strings.TrimSuffix(e.spec.Servers[0].URL, "/")
	}

	// Build language configs from settings
	var languages []LanguageConfig
	for i, lang := range e.cfg.Samples.Languages {
		if info, ok := languageInfo[strings.ToLower(lang)]; ok {
			info.IsDefault = (i == 0)
			languages = append(languages, info)
		}
	}
	// Default to curl if no languages configured
	if len(languages) == 0 {
		languages = []LanguageConfig{{ID: "curl", Name: "cURL", PrismLang: "bash", IsDefault: true}}
	}

	// Resolve nested arrays in component schemas for the Models section
	resolvedSchemas := make(map[string]*spec.Schema, len(e.spec.Components.Schemas))
	for name, schema := range e.spec.Components.Schemas {
		resolvedSchemas[name] = e.resolveSchemaProperties(schema)
	}

	data := TemplateData{
		Title:        e.spec.Info.Title,
		Description:  e.spec.Info.Description,
		Version:      e.spec.Info.Version,
		BaseURL:      baseURL,
		Servers:      e.spec.Servers,
		Schemas:      resolvedSchemas,
		PrimaryColor: "#6366f1", // Default indigo
		Languages:    languages,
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

	// Add guides (sorted by order, then by title)
	guides := make([]Guide, len(e.guides))
	copy(guides, e.guides)
	sort.Slice(guides, func(i, j int) bool {
		if guides[i].Order != guides[j].Order {
			return guides[i].Order < guides[j].Order
		}
		return guides[i].Title < guides[j].Title
	})
	data.Guides = guides
	data.HasGuides = len(guides) > 0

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
			// Resolve schema if it's a $ref
			ep.RequestBody.Schema = e.resolveSchema(mt.Schema)
			if mt.Example != nil {
				exampleJSON, _ := json.MarshalIndent(mt.Example, "", "  ")
				ep.RequestBody.Example = string(exampleJSON)
			} else if mt.Schema != nil {
				ep.RequestBody.Example = e.generateExampleFromSchema(mt.Schema)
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
			// Resolve schema if it's a $ref
			rv.Schema = e.resolveSchema(mt.Schema)
			if mt.Example != nil {
				exampleJSON, _ := json.MarshalIndent(mt.Example, "", "  ")
				rv.Example = string(exampleJSON)
			} else if mt.Schema != nil {
				rv.Example = e.generateExampleFromSchema(mt.Schema)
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

// schemaResolver holds schemas for resolving $ref references
type schemaResolver struct {
	schemas map[string]*spec.Schema
}

// resolveSchema follows $ref references and returns the resolved schema
func (e *Engine) resolveSchema(s *spec.Schema) *spec.Schema {
	if s == nil {
		return nil
	}

	// If it's a direct ref, resolve it and then recursively resolve nested schemas
	if s.Ref != "" {
		refName := extractRefName(s.Ref)
		if refSchema, ok := e.spec.Components.Schemas[refName]; ok {
			// Recursively resolve the referenced schema's properties
			return e.resolveSchemaProperties(refSchema)
		}
		return s
	}

	// If it's an array type, resolve the items schema and attach resolved properties
	if s.Type == "array" && s.Items != nil {
		resolvedItems := e.resolveSchema(s.Items)
		if resolvedItems != nil {
			// Create a new schema with resolved items to avoid mutating the original
			resolved := *s
			resolved.Items = resolvedItems
			// Copy items properties to a special field for template access
			if resolvedItems.Properties != nil {
				resolved.ResolvedItemSchema = resolvedItems
			}
			return &resolved
		}
	}

	// If it has properties, resolve nested arrays within them
	if s.Properties != nil {
		return e.resolveSchemaProperties(s)
	}

	return s
}

// resolveSchemaProperties resolves nested array and object schemas within object properties
func (e *Engine) resolveSchemaProperties(s *spec.Schema) *spec.Schema {
	if s == nil || s.Properties == nil {
		return s
	}

	// Check if any properties need resolution (arrays with $ref items or direct $ref objects)
	needsResolution := false
	for _, prop := range s.Properties {
		if prop.Type == "array" && prop.Items != nil && prop.Items.Ref != "" {
			needsResolution = true
			break
		}
		if prop.Ref != "" {
			needsResolution = true
			break
		}
	}

	if !needsResolution {
		return s
	}

	// Create a copy with resolved properties
	resolved := *s
	resolved.Properties = make(map[string]*spec.Schema, len(s.Properties))

	for propName, prop := range s.Properties {
		if prop.Type == "array" && prop.Items != nil && prop.Items.Ref != "" {
			// Resolve the array items
			resolvedProp := e.resolveSchema(prop)
			resolved.Properties[propName] = resolvedProp
		} else if prop.Ref != "" {
			// Resolve the object reference and attach the resolved schema
			refName := extractRefName(prop.Ref)
			if refSchema, ok := e.spec.Components.Schemas[refName]; ok {
				// Create a copy of the property with resolved reference attached
				resolvedProp := *prop
				resolvedProp.ResolvedRefSchema = refSchema
				resolved.Properties[propName] = &resolvedProp
			} else {
				resolved.Properties[propName] = prop
			}
		} else {
			resolved.Properties[propName] = prop
		}
	}

	return &resolved
}

// generateExampleFromSchema creates an example JSON from a schema
func (e *Engine) generateExampleFromSchema(s *spec.Schema) string {
	if s == nil {
		return "{}"
	}

	resolver := &schemaResolver{schemas: e.spec.Components.Schemas}
	example := resolver.buildExampleValue(s, 0, make(map[string]bool))
	data, _ := json.MarshalIndent(example, "", "  ")
	return string(data)
}

// buildExampleValue recursively builds an example value, resolving $ref references
func (r *schemaResolver) buildExampleValue(s *spec.Schema, depth int, visited map[string]bool) any {
	if depth > 8 {
		return nil
	}

	if s.Example != nil {
		return s.Example
	}

	// Resolve $ref reference
	if s.Ref != "" {
		refName := extractRefName(s.Ref)
		if visited[refName] {
			return "..." // Prevent circular reference
		}
		if refSchema, ok := r.schemas[refName]; ok {
			visited[refName] = true
			result := r.buildExampleValue(refSchema, depth+1, visited)
			delete(visited, refName)
			return result
		}
		return nil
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
		if s.Format == "int32" || s.Format == "int64" {
			return 0
		}
		return 0

	case "number":
		return 0.0

	case "boolean":
		return true

	case "array":
		if s.Items != nil {
			return []any{r.buildExampleValue(s.Items, depth+1, visited)}
		}
		return []any{}

	case "object":
		obj := make(map[string]any)
		for name, prop := range s.Properties {
			obj[name] = r.buildExampleValue(prop, depth+1, visited)
		}
		return obj

	default:
		// Could be an object without explicit type
		if len(s.Properties) > 0 {
			obj := make(map[string]any)
			for name, prop := range s.Properties {
				obj[name] = r.buildExampleValue(prop, depth+1, visited)
			}
			return obj
		}
		return nil
	}
}

// extractRefName extracts the schema name from a $ref string
// e.g., "#/components/schemas/User" -> "User"
func extractRefName(ref string) string {
	parts := strings.Split(ref, "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return ref
}
