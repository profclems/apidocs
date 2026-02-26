// Package migrate provides migration tools from other documentation generators
package migrate

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// SwaggoMigrator migrates from swaggo/swag to apidocs
type SwaggoMigrator struct {
	// SourceDir is the directory containing Go files
	SourceDir string

	// General API info extracted from swaggo comments
	GeneralInfo *SwaggoGeneralInfo

	// Files modified during migration
	ModifiedFiles []string

	// Migration report
	Report *MigrationReport
}

// SwaggoGeneralInfo holds general API info from swaggo comments
type SwaggoGeneralInfo struct {
	Title       string
	Version     string
	Description string
	Host        string
	BasePath    string
	Schemes     []string
	Contact     struct {
		Name  string
		Email string
		URL   string
	}
	License struct {
		Name string
		URL  string
	}
	SecurityDefinitions map[string]SecurityDef
}

// SecurityDef represents a security definition
type SecurityDef struct {
	Type     string
	In       string
	Name     string
	Scheme   string
	AuthType string
}

// MigrationReport holds migration results
type MigrationReport struct {
	FilesScanned     int
	EndpointsFound   int
	SchemasFound     int
	WarningsFound    int
	ConvertedFiles   []string
	Warnings         []string
	GeneratedConfig  string
	RecommendedSteps []string
}

// NewSwaggoMigrator creates a new swaggo migrator
func NewSwaggoMigrator(sourceDir string) *SwaggoMigrator {
	return &SwaggoMigrator{
		SourceDir: sourceDir,
		GeneralInfo: &SwaggoGeneralInfo{
			SecurityDefinitions: make(map[string]SecurityDef),
		},
		Report: &MigrationReport{},
	}
}

// Migrate performs the migration
func (m *SwaggoMigrator) Migrate() (*MigrationReport, error) {
	// Find main.go or docs.go with general info
	if err := m.findGeneralInfo(); err != nil {
		m.Report.Warnings = append(m.Report.Warnings, fmt.Sprintf("Could not find general info: %v", err))
	}

	// Scan all Go files for swaggo comments
	if err := m.scanFiles(); err != nil {
		return nil, fmt.Errorf("failed to scan files: %w", err)
	}

	// Generate apidocs.yaml
	cfg := m.generateConfig()
	m.Report.GeneratedConfig = cfg

	// Add recommended steps
	m.Report.RecommendedSteps = []string{
		"1. Review generated apidocs.yaml and adjust settings",
		"2. Run 'apidocs generate ./...' to test generation",
		"3. Run 'apidocs validate openapi.yaml' to check spec",
		"4. Run 'apidocs docs ./...' to generate documentation",
		"5. Optionally remove swaggo comments after verification",
	}

	return m.Report, nil
}

// findGeneralInfo looks for swaggo general info comments
func (m *SwaggoMigrator) findGeneralInfo() error {
	// Common locations for swaggo general info
	candidates := []string{
		filepath.Join(m.SourceDir, "main.go"),
		filepath.Join(m.SourceDir, "cmd", "main.go"),
		filepath.Join(m.SourceDir, "docs", "docs.go"),
		filepath.Join(m.SourceDir, "api", "main.go"),
	}

	// Also try to find any file with @title comment
	err := filepath.Walk(m.SourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			// Skip common non-source directories
			if info.Name() == "vendor" || info.Name() == "node_modules" || info.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}

		// Check if file contains @title
		content, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		if strings.Contains(string(content), "@title") {
			candidates = append([]string{path}, candidates...)
		}

		return nil
	})
	if err != nil {
		return err
	}

	// Try each candidate
	for _, path := range candidates {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			continue
		}

		if err := m.parseGeneralInfo(path); err == nil {
			return nil
		}
	}

	return fmt.Errorf("no swaggo general info found")
}

// parseGeneralInfo extracts general info from a Go file
func (m *SwaggoMigrator) parseGeneralInfo(path string) error {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return err
	}

	foundTitle := false

	// Look at file-level comments and package doc
	for _, cg := range file.Comments {
		for _, c := range cg.List {
			text := strings.TrimPrefix(c.Text, "//")
			text = strings.TrimPrefix(text, "/*")
			text = strings.TrimSuffix(text, "*/")
			text = strings.TrimSpace(text)

			if strings.HasPrefix(text, "@") {
				if m.parseSwaggoGeneralAnnotation(text) {
					foundTitle = foundTitle || strings.HasPrefix(text, "@title")
				}
			}
		}
	}

	if !foundTitle {
		return fmt.Errorf("no @title found in %s", path)
	}

	return nil
}

// parseSwaggoGeneralAnnotation parses a single swaggo general annotation
func (m *SwaggoMigrator) parseSwaggoGeneralAnnotation(text string) bool {
	parts := strings.SplitN(text, " ", 2)
	if len(parts) < 1 {
		return false
	}

	annotation := strings.ToLower(parts[0])
	value := ""
	if len(parts) > 1 {
		value = strings.TrimSpace(parts[1])
	}

	switch annotation {
	case "@title":
		m.GeneralInfo.Title = value
		return true
	case "@version":
		m.GeneralInfo.Version = value
		return true
	case "@description":
		m.GeneralInfo.Description = value
		return true
	case "@host":
		m.GeneralInfo.Host = value
		return true
	case "@basepath":
		m.GeneralInfo.BasePath = value
		return true
	case "@schemes":
		m.GeneralInfo.Schemes = strings.Fields(value)
		return true
	case "@contact.name":
		m.GeneralInfo.Contact.Name = value
		return true
	case "@contact.email":
		m.GeneralInfo.Contact.Email = value
		return true
	case "@contact.url":
		m.GeneralInfo.Contact.URL = value
		return true
	case "@license.name":
		m.GeneralInfo.License.Name = value
		return true
	case "@license.url":
		m.GeneralInfo.License.URL = value
		return true
	case "@securitydefinitions.basic":
		m.GeneralInfo.SecurityDefinitions[value] = SecurityDef{
			Type:     "http",
			Scheme:   "basic",
			AuthType: "basic",
		}
		return true
	case "@securitydefinitions.apikey":
		// Format: @SecurityDefinitions.apikey ApiKeyAuth
		m.GeneralInfo.SecurityDefinitions[value] = SecurityDef{
			Type: "apiKey",
		}
		return true
	case "@securitydefinitions.oauth2.accesscode",
		"@securitydefinitions.oauth2.application",
		"@securitydefinitions.oauth2.implicit",
		"@securitydefinitions.oauth2.password":
		m.GeneralInfo.SecurityDefinitions[value] = SecurityDef{
			Type: "oauth2",
		}
		return true
	}

	// Handle security definition details
	// @in header
	// @name Authorization
	secDefPattern := regexp.MustCompile(`^@(\w+)\s+(.+)$`)
	if matches := secDefPattern.FindStringSubmatch(text); matches != nil {
		detail := strings.ToLower(matches[1])
		detailValue := matches[2]

		// Update the last security definition
		for name, def := range m.GeneralInfo.SecurityDefinitions {
			switch detail {
			case "in":
				def.In = detailValue
				m.GeneralInfo.SecurityDefinitions[name] = def
			case "name":
				def.Name = detailValue
				m.GeneralInfo.SecurityDefinitions[name] = def
			}
		}
	}

	return false
}

// scanFiles scans all Go files for swaggo annotations
func (m *SwaggoMigrator) scanFiles() error {
	return filepath.Walk(m.SourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}

		if info.IsDir() {
			if info.Name() == "vendor" || info.Name() == "node_modules" || info.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}

		if !strings.HasSuffix(path, ".go") {
			return nil
		}

		m.Report.FilesScanned++

		// Parse file
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return nil
		}

		// Count swaggo annotations
		hasSwaggoComments := false
		for _, cg := range file.Comments {
			for _, c := range cg.List {
				text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
				if strings.HasPrefix(text, "@") {
					annotation := strings.ToLower(strings.Split(text, " ")[0])
					switch annotation {
					case "@summary", "@description", "@param", "@success", "@failure", "@router", "@tags":
						hasSwaggoComments = true
						m.Report.EndpointsFound++
					}
				}
			}
		}

		// Look for handler functions
		ast.Inspect(file, func(n ast.Node) bool {
			fn, ok := n.(*ast.FuncDecl)
			if !ok || fn.Doc == nil {
				return true
			}

			for _, c := range fn.Doc.List {
				text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
				if strings.HasPrefix(text, "@router") {
					// This is an endpoint
					break
				}
			}

			return true
		})

		if hasSwaggoComments {
			m.Report.ConvertedFiles = append(m.Report.ConvertedFiles, path)
		}

		return nil
	})
}

// generateConfig creates an apidocs.yaml configuration
func (m *SwaggoMigrator) generateConfig() string {
	var b strings.Builder

	b.WriteString("# apidocs Configuration\n")
	b.WriteString("# Migrated from swaggo\n\n")
	b.WriteString("version: \"1\"\n\n")

	// Input
	b.WriteString("# Input packages to analyze\n")
	b.WriteString("input:\n")
	b.WriteString("  packages:\n")
	b.WriteString("    - ./...\n")
	b.WriteString("  exclude:\n")
	b.WriteString("    - \"*_test.go\"\n")
	b.WriteString("    - \"vendor/*\"\n\n")

	// Info
	b.WriteString("# OpenAPI info section\n")
	b.WriteString("info:\n")
	if m.GeneralInfo.Title != "" {
		b.WriteString(fmt.Sprintf("  title: \"%s\"\n", escapeYAML(m.GeneralInfo.Title)))
	} else {
		b.WriteString("  title: \"API Documentation\"\n")
	}
	if m.GeneralInfo.Version != "" {
		b.WriteString(fmt.Sprintf("  version: \"%s\"\n", escapeYAML(m.GeneralInfo.Version)))
	} else {
		b.WriteString("  version: \"1.0.0\"\n")
	}
	if m.GeneralInfo.Description != "" {
		b.WriteString(fmt.Sprintf("  description: \"%s\"\n", escapeYAML(m.GeneralInfo.Description)))
	}
	if m.GeneralInfo.Contact.Name != "" || m.GeneralInfo.Contact.Email != "" {
		b.WriteString("  contact:\n")
		if m.GeneralInfo.Contact.Name != "" {
			b.WriteString(fmt.Sprintf("    name: \"%s\"\n", escapeYAML(m.GeneralInfo.Contact.Name)))
		}
		if m.GeneralInfo.Contact.Email != "" {
			b.WriteString(fmt.Sprintf("    email: \"%s\"\n", escapeYAML(m.GeneralInfo.Contact.Email)))
		}
		if m.GeneralInfo.Contact.URL != "" {
			b.WriteString(fmt.Sprintf("    url: \"%s\"\n", escapeYAML(m.GeneralInfo.Contact.URL)))
		}
	}
	if m.GeneralInfo.License.Name != "" {
		b.WriteString("  license:\n")
		b.WriteString(fmt.Sprintf("    name: \"%s\"\n", escapeYAML(m.GeneralInfo.License.Name)))
		if m.GeneralInfo.License.URL != "" {
			b.WriteString(fmt.Sprintf("    url: \"%s\"\n", escapeYAML(m.GeneralInfo.License.URL)))
		}
	}
	b.WriteString("\n")

	// Servers
	b.WriteString("# API servers\n")
	b.WriteString("servers:\n")
	if m.GeneralInfo.Host != "" {
		scheme := "https"
		if len(m.GeneralInfo.Schemes) > 0 {
			scheme = m.GeneralInfo.Schemes[0]
		}
		basePath := m.GeneralInfo.BasePath
		if basePath == "" {
			basePath = ""
		}
		b.WriteString(fmt.Sprintf("  - url: %s://%s%s\n", scheme, m.GeneralInfo.Host, basePath))
		b.WriteString("    description: Production\n")
	} else {
		b.WriteString("  - url: http://localhost:8080\n")
		b.WriteString("    description: Development\n")
	}
	b.WriteString("\n")

	// Security
	if len(m.GeneralInfo.SecurityDefinitions) > 0 {
		b.WriteString("# Security schemes\n")
		b.WriteString("security:\n")
		for name, def := range m.GeneralInfo.SecurityDefinitions {
			b.WriteString(fmt.Sprintf("  %s:\n", name))
			switch def.Type {
			case "http":
				b.WriteString("    type: http\n")
				b.WriteString(fmt.Sprintf("    scheme: %s\n", def.Scheme))
				if def.Scheme == "bearer" {
					b.WriteString("    bearerFormat: JWT\n")
				}
			case "apiKey":
				b.WriteString("    type: apiKey\n")
				if def.In != "" {
					b.WriteString(fmt.Sprintf("    in: %s\n", def.In))
				} else {
					b.WriteString("    in: header\n")
				}
				if def.Name != "" {
					b.WriteString(fmt.Sprintf("    name: %s\n", def.Name))
				} else {
					b.WriteString("    name: Authorization\n")
				}
			case "oauth2":
				b.WriteString("    type: oauth2\n")
			}
		}
		b.WriteString("\n")
	}

	// Docs
	b.WriteString("# Documentation output settings\n")
	b.WriteString("docs:\n")
	b.WriteString("  output: ./docs\n")
	b.WriteString("  # theme: scalar\n")
	b.WriteString("\n")

	// Code samples
	b.WriteString("# Code sample configuration\n")
	b.WriteString("samples:\n")
	b.WriteString("  languages:\n")
	b.WriteString("    - curl\n")
	b.WriteString("    - go\n")
	b.WriteString("    - javascript\n")
	b.WriteString("    - python\n")
	b.WriteString("\n")

	// Output
	b.WriteString("# Output file paths\n")
	b.WriteString("output:\n")
	b.WriteString("  openapi: openapi.yaml\n")
	b.WriteString("  # postman: postman_collection.json\n")
	b.WriteString("  # typescript: types.ts\n")

	return b.String()
}

// escapeYAML escapes a string for YAML
func escapeYAML(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return s
}

// GenerateReport creates a human-readable migration report
func (m *SwaggoMigrator) GenerateReport() string {
	var b strings.Builder

	b.WriteString("=== apidocs Migration Report ===\n\n")

	b.WriteString(fmt.Sprintf("Files scanned:     %d\n", m.Report.FilesScanned))
	b.WriteString(fmt.Sprintf("Endpoints found:   %d\n", m.Report.EndpointsFound))
	b.WriteString(fmt.Sprintf("Files with swaggo: %d\n", len(m.Report.ConvertedFiles)))
	b.WriteString("\n")

	if m.GeneralInfo.Title != "" {
		b.WriteString("API Information (from swaggo):\n")
		b.WriteString(fmt.Sprintf("  Title:   %s\n", m.GeneralInfo.Title))
		b.WriteString(fmt.Sprintf("  Version: %s\n", m.GeneralInfo.Version))
		if m.GeneralInfo.Host != "" {
			b.WriteString(fmt.Sprintf("  Host:    %s\n", m.GeneralInfo.Host))
		}
		b.WriteString("\n")
	}

	if len(m.Report.Warnings) > 0 {
		b.WriteString("Warnings:\n")
		for _, w := range m.Report.Warnings {
			b.WriteString(fmt.Sprintf("  - %s\n", w))
		}
		b.WriteString("\n")
	}

	if len(m.Report.ConvertedFiles) > 0 {
		b.WriteString("Files with swaggo annotations:\n")
		for _, f := range m.Report.ConvertedFiles {
			b.WriteString(fmt.Sprintf("  - %s\n", f))
		}
		b.WriteString("\n")
	}

	b.WriteString("Recommended steps:\n")
	for _, step := range m.Report.RecommendedSteps {
		b.WriteString(fmt.Sprintf("  %s\n", step))
	}

	return b.String()
}
