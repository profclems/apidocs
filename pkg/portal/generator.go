// Package portal generates multi-page developer documentation portals
package portal

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/bitnob/gospec/internal/config"
	"github.com/bitnob/gospec/pkg/spec"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer/html"
)

//go:embed templates/*.html
var templateFS embed.FS

// Generator creates a developer portal from OpenAPI spec
type Generator struct {
	cfg  *config.Config
	spec *spec.OpenAPI
	md   goldmark.Markdown
}

// NewGenerator creates a new portal generator
func NewGenerator(cfg *config.Config, s *spec.OpenAPI) *Generator {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM, extension.Table),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(html.WithUnsafe()),
	)

	return &Generator{
		cfg:  cfg,
		spec: s,
		md:   md,
	}
}

// PortalConfig holds portal generation settings
type PortalConfig struct {
	// Output directory
	OutputDir string

	// Guides to include (markdown file paths)
	Guides []GuideConfig

	// Whether to generate changelog
	ChangelogEnabled bool

	// Changelog source: "git" or file path
	ChangelogSource string

	// Logo path
	Logo string

	// Favicon path
	Favicon string

	// Custom CSS file
	CustomCSS string

	// Primary color
	PrimaryColor string

	// Site title
	Title string
}

// GuideConfig holds guide configuration
type GuideConfig struct {
	Title string
	Path  string
	Order int
}

// PortalData holds all data for template rendering
type PortalData struct {
	Title        string
	Description  string
	Version      string
	Logo         string
	PrimaryColor string
	Navigation   []NavItem
	CurrentPage  string
	Content      template.HTML
	Spec         *spec.OpenAPI
	SpecJSON     template.JS
	Guides       []GuideData
	Changelog    []ChangelogEntry
	Schemas      map[string]*spec.Schema
	Endpoints    []EndpointGroup
	Year         int
}

// NavItem represents a navigation item
type NavItem struct {
	Title    string
	Href     string
	Active   bool
	Children []NavItem
	Icon     string
}

// GuideData holds guide content
type GuideData struct {
	Title   string
	Slug    string
	Content template.HTML
	Order   int
}

// EndpointGroup groups endpoints by tag
type EndpointGroup struct {
	Name        string
	Description string
	Endpoints   []EndpointData
}

// EndpointData holds endpoint info for display
type EndpointData struct {
	Method      string
	Path        string
	Summary     string
	Description string
	OperationID string
	Deprecated  bool
	Parameters  []spec.Parameter
	RequestBody *spec.RequestBody
	Responses   map[string]spec.Response
}

// ChangelogEntry represents a changelog entry
type ChangelogEntry struct {
	Version string
	Date    string
	Changes []string
	Type    string // major, minor, patch
}

// Generate creates the portal
func (g *Generator) Generate(cfg PortalConfig) error {
	// Create output directory
	if err := os.MkdirAll(cfg.OutputDir, 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	// Load templates
	tmpl, err := g.loadTemplates()
	if err != nil {
		return fmt.Errorf("failed to load templates: %w", err)
	}

	// Build base data
	data := g.buildBaseData(cfg)

	// Generate pages
	pages := []struct {
		name     string
		template string
		data     PortalData
	}{
		{"index.html", "index", data},
		{"reference.html", "reference", data},
	}

	// Add guide pages
	guides, err := g.loadGuides(cfg.Guides)
	if err != nil {
		return fmt.Errorf("failed to load guides: %w", err)
	}
	data.Guides = guides

	for _, guide := range guides {
		pageData := data
		pageData.CurrentPage = "guides/" + guide.Slug
		pageData.Content = guide.Content
		pages = append(pages, struct {
			name     string
			template string
			data     PortalData
		}{"guides/" + guide.Slug + ".html", "guide", pageData})
	}

	// Generate changelog if enabled
	if cfg.ChangelogEnabled {
		changelog, err := g.loadChangelog(cfg.ChangelogSource)
		if err != nil {
			// Non-fatal, just log
			fmt.Printf("Warning: failed to load changelog: %v\n", err)
		} else {
			data.Changelog = changelog
			changelogData := data
			changelogData.CurrentPage = "changelog"
			pages = append(pages, struct {
				name     string
				template string
				data     PortalData
			}{"changelog.html", "changelog", changelogData})
		}
	}

	// Update navigation for all pages
	data.Navigation = g.buildNavigation(data)

	// Write pages
	for _, page := range pages {
		pageData := page.data
		pageData.Navigation = g.buildNavigation(pageData)
		pageData.CurrentPage = strings.TrimSuffix(page.name, ".html")

		var buf bytes.Buffer
		if err := tmpl.ExecuteTemplate(&buf, page.template, pageData); err != nil {
			return fmt.Errorf("failed to render %s: %w", page.name, err)
		}

		outPath := filepath.Join(cfg.OutputDir, page.name)
		if err := os.MkdirAll(filepath.Dir(outPath), 0755); err != nil {
			return fmt.Errorf("failed to create directory: %w", err)
		}

		if err := os.WriteFile(outPath, buf.Bytes(), 0644); err != nil {
			return fmt.Errorf("failed to write %s: %w", page.name, err)
		}
	}

	// Write OpenAPI spec
	specYAML, err := g.spec.ToYAML()
	if err != nil {
		return fmt.Errorf("failed to serialize spec: %w", err)
	}
	if err := os.WriteFile(filepath.Join(cfg.OutputDir, "openapi.yaml"), specYAML, 0644); err != nil {
		return fmt.Errorf("failed to write spec: %w", err)
	}

	specJSON, err := g.spec.ToJSON()
	if err != nil {
		return fmt.Errorf("failed to serialize spec: %w", err)
	}
	if err := os.WriteFile(filepath.Join(cfg.OutputDir, "openapi.json"), specJSON, 0644); err != nil {
		return fmt.Errorf("failed to write spec: %w", err)
	}

	// Copy static assets
	if err := g.copyAssets(cfg); err != nil {
		return fmt.Errorf("failed to copy assets: %w", err)
	}

	return nil
}

// loadTemplates loads all HTML templates
func (g *Generator) loadTemplates() (*template.Template, error) {
	funcs := template.FuncMap{
		"lower":       strings.ToLower,
		"upper":       strings.ToUpper,
		"methodColor": methodColor,
		"schemaJSON":  schemaToJSON,
		"hasPrefix":   strings.HasPrefix,
		"trimPrefix":  strings.TrimPrefix,
	}

	return template.New("").Funcs(funcs).ParseFS(templateFS, "templates/*.html")
}

// buildBaseData creates base template data
func (g *Generator) buildBaseData(cfg PortalConfig) PortalData {
	title := cfg.Title
	if title == "" {
		title = g.spec.Info.Title
	}

	primaryColor := cfg.PrimaryColor
	if primaryColor == "" {
		primaryColor = "#6366f1"
	}

	specJSON, _ := json.Marshal(g.spec)

	data := PortalData{
		Title:        title,
		Description:  g.spec.Info.Description,
		Version:      g.spec.Info.Version,
		Logo:         cfg.Logo,
		PrimaryColor: primaryColor,
		Spec:         g.spec,
		SpecJSON:     template.JS(specJSON),
		Schemas:      g.spec.Components.Schemas,
		Year:         time.Now().Year(),
	}

	// Build endpoint groups
	data.Endpoints = g.buildEndpointGroups()

	return data
}

// buildEndpointGroups groups endpoints by tag
func (g *Generator) buildEndpointGroups() []EndpointGroup {
	groups := make(map[string]*EndpointGroup)

	for path, pathItem := range g.spec.Paths {
		g.addOperationToGroup(groups, path, "GET", pathItem.Get)
		g.addOperationToGroup(groups, path, "POST", pathItem.Post)
		g.addOperationToGroup(groups, path, "PUT", pathItem.Put)
		g.addOperationToGroup(groups, path, "DELETE", pathItem.Delete)
		g.addOperationToGroup(groups, path, "PATCH", pathItem.Patch)
	}

	// Sort groups
	var result []EndpointGroup
	for _, g := range groups {
		sort.Slice(g.Endpoints, func(i, j int) bool {
			return g.Endpoints[i].Path < g.Endpoints[j].Path
		})
		result = append(result, *g)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})

	return result
}

// addOperationToGroup adds an operation to the appropriate group
func (g *Generator) addOperationToGroup(groups map[string]*EndpointGroup, path, method string, op *spec.Operation) {
	if op == nil {
		return
	}

	tag := "default"
	if len(op.Tags) > 0 {
		tag = op.Tags[0]
	}

	group, ok := groups[tag]
	if !ok {
		group = &EndpointGroup{Name: tag}
		// Find tag description
		for _, t := range g.spec.Tags {
			if t.Name == tag {
				group.Description = t.Description
				break
			}
		}
		groups[tag] = group
	}

	ep := EndpointData{
		Method:      method,
		Path:        path,
		Summary:     op.Summary,
		Description: op.Description,
		OperationID: op.OperationID,
		Deprecated:  op.Deprecated,
		Parameters:  op.Parameters,
		RequestBody: op.RequestBody,
		Responses:   op.Responses,
	}

	group.Endpoints = append(group.Endpoints, ep)
}

// buildNavigation creates the navigation structure
func (g *Generator) buildNavigation(data PortalData) []NavItem {
	nav := []NavItem{
		{Title: "Home", Href: "/", Icon: "home", Active: data.CurrentPage == "index"},
		{Title: "API Reference", Href: "/reference.html", Icon: "code", Active: data.CurrentPage == "reference"},
	}

	// Add guides
	if len(data.Guides) > 0 {
		guidesNav := NavItem{
			Title: "Guides",
			Href:  "#",
			Icon:  "book",
		}
		for _, guide := range data.Guides {
			guidesNav.Children = append(guidesNav.Children, NavItem{
				Title:  guide.Title,
				Href:   "/guides/" + guide.Slug + ".html",
				Active: data.CurrentPage == "guides/"+guide.Slug,
			})
		}
		nav = append(nav, guidesNav)
	}

	// Add changelog if present
	if len(data.Changelog) > 0 {
		nav = append(nav, NavItem{
			Title:  "Changelog",
			Href:   "/changelog.html",
			Icon:   "history",
			Active: data.CurrentPage == "changelog",
		})
	}

	return nav
}

// loadGuides loads and renders markdown guides
func (g *Generator) loadGuides(guides []GuideConfig) ([]GuideData, error) {
	var result []GuideData

	for _, guide := range guides {
		content, err := os.ReadFile(guide.Path)
		if err != nil {
			return nil, fmt.Errorf("failed to read guide %s: %w", guide.Path, err)
		}

		var buf bytes.Buffer
		if err := g.md.Convert(content, &buf); err != nil {
			return nil, fmt.Errorf("failed to render guide %s: %w", guide.Path, err)
		}

		slug := strings.TrimSuffix(filepath.Base(guide.Path), filepath.Ext(guide.Path))
		slug = strings.ToLower(strings.ReplaceAll(slug, " ", "-"))

		result = append(result, GuideData{
			Title:   guide.Title,
			Slug:    slug,
			Content: template.HTML(buf.String()),
			Order:   guide.Order,
		})
	}

	// Sort by order
	sort.Slice(result, func(i, j int) bool {
		return result[i].Order < result[j].Order
	})

	return result, nil
}

// loadChangelog loads changelog from git or file
func (g *Generator) loadChangelog(source string) ([]ChangelogEntry, error) {
	if source == "git" || source == "" {
		return g.loadChangelogFromGit()
	}
	return g.loadChangelogFromFile(source)
}

// loadChangelogFromGit extracts changelog from git tags
func (g *Generator) loadChangelogFromGit() ([]ChangelogEntry, error) {
	// Get git tags with dates
	cmd := exec.Command("git", "tag", "-l", "--sort=-version:refname", "--format=%(refname:short)|%(creatordate:short)|%(subject)")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to get git tags: %w", err)
	}

	var entries []ChangelogEntry
	lines := strings.Split(string(output), "\n")

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		parts := strings.SplitN(line, "|", 3)
		if len(parts) < 2 {
			continue
		}

		version := parts[0]
		date := parts[1]
		message := ""
		if len(parts) > 2 {
			message = parts[2]
		}

		// Determine change type
		changeType := "patch"
		if strings.Contains(version, ".0.0") {
			changeType = "major"
		} else if strings.HasSuffix(version, ".0") {
			changeType = "minor"
		}

		entry := ChangelogEntry{
			Version: version,
			Date:    date,
			Type:    changeType,
		}

		if message != "" {
			entry.Changes = []string{message}
		}

		// Get commits between this tag and previous
		commits, _ := g.getCommitsBetweenTags(version)
		if len(commits) > 0 {
			entry.Changes = append(entry.Changes, commits...)
		}

		entries = append(entries, entry)
	}

	return entries, nil
}

// getCommitsBetweenTags gets commit messages between tags
func (g *Generator) getCommitsBetweenTags(tag string) ([]string, error) {
	// Get previous tag
	cmd := exec.Command("git", "describe", "--tags", "--abbrev=0", tag+"^")
	prevTag, err := cmd.Output()
	if err != nil {
		return nil, nil // No previous tag
	}

	prev := strings.TrimSpace(string(prevTag))

	// Get commits between tags
	cmd = exec.Command("git", "log", prev+".."+tag, "--oneline", "--pretty=format:%s")
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}

	var commits []string
	for _, line := range strings.Split(string(output), "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "Merge") {
			commits = append(commits, line)
		}
	}

	return commits, nil
}

// loadChangelogFromFile loads changelog from a markdown file
func (g *Generator) loadChangelogFromFile(path string) ([]ChangelogEntry, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// Parse CHANGELOG.md format
	// Expects format:
	// ## [1.0.0] - 2024-01-15
	// - Change 1
	// - Change 2

	var entries []ChangelogEntry
	var current *ChangelogEntry

	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSpace(line)

		if strings.HasPrefix(line, "## ") {
			// New version
			if current != nil {
				entries = append(entries, *current)
			}

			// Parse version and date
			// Format: ## [1.0.0] - 2024-01-15 or ## 1.0.0 (2024-01-15)
			versionLine := strings.TrimPrefix(line, "## ")
			versionLine = strings.Trim(versionLine, "[]")

			parts := strings.SplitN(versionLine, " - ", 2)
			if len(parts) < 2 {
				parts = strings.SplitN(versionLine, " (", 2)
			}

			version := strings.TrimSpace(parts[0])
			date := ""
			if len(parts) > 1 {
				date = strings.Trim(parts[1], "()")
			}

			current = &ChangelogEntry{
				Version: version,
				Date:    date,
				Type:    "patch",
			}
		} else if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") {
			if current != nil {
				change := strings.TrimPrefix(line, "- ")
				change = strings.TrimPrefix(change, "* ")
				current.Changes = append(current.Changes, change)
			}
		}
	}

	if current != nil {
		entries = append(entries, *current)
	}

	return entries, nil
}

// copyAssets copies static assets to output directory
func (g *Generator) copyAssets(cfg PortalConfig) error {
	assetsDir := filepath.Join(cfg.OutputDir, "assets")
	if err := os.MkdirAll(assetsDir, 0755); err != nil {
		return err
	}

	// Copy logo if specified
	if cfg.Logo != "" {
		if err := copyFile(cfg.Logo, filepath.Join(assetsDir, filepath.Base(cfg.Logo))); err != nil {
			return fmt.Errorf("failed to copy logo: %w", err)
		}
	}

	// Copy favicon if specified
	if cfg.Favicon != "" {
		if err := copyFile(cfg.Favicon, filepath.Join(assetsDir, filepath.Base(cfg.Favicon))); err != nil {
			return fmt.Errorf("failed to copy favicon: %w", err)
		}
	}

	// Copy custom CSS if specified
	if cfg.CustomCSS != "" {
		if err := copyFile(cfg.CustomCSS, filepath.Join(assetsDir, "custom.css")); err != nil {
			return fmt.Errorf("failed to copy custom CSS: %w", err)
		}
	}

	return nil
}

// copyFile copies a file from src to dst
func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0644)
}

// Helper functions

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

func schemaToJSON(s *spec.Schema) string {
	if s == nil {
		return "{}"
	}
	data, _ := json.MarshalIndent(s, "", "  ")
	return string(data)
}
