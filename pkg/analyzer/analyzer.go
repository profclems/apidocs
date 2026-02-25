package analyzer

import (
	"context"
	"fmt"
	"go/ast"
	"go/token"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/tools/go/packages"
)

// Analyzer extracts API information from Go source code
type Analyzer struct {
	// Loaded packages
	pkgs []*packages.Package

	// File set for position information
	fset *token.FileSet

	// Cache for incremental analysis
	cache *Cache

	// Router detectors
	routers []RouterDetector

	// Discovered endpoints
	endpoints []Endpoint

	// Discovered schemas
	schemas map[string]*Schema

	// Analysis errors
	errors []AnalysisError

	// Options
	opts AnalyzerOptions
}

// AnalyzerOptions configures the analyzer
type AnalyzerOptions struct {
	// Packages to analyze
	Patterns []string

	// File patterns to exclude
	Exclude []string

	// Working directory
	Dir string

	// Enable caching
	UseCache bool

	// Cache directory
	CacheDir string

	// Verbose output
	Verbose bool
}

// RouterDetector interface for framework-specific detection
type RouterDetector interface {
	// Name returns the router framework name
	Name() string

	// Detect returns true if this router is used in the package
	Detect(pkg *packages.Package) bool

	// Extract returns endpoints from the package
	Extract(pkg *packages.Package, fset *token.FileSet) ([]Endpoint, error)
}

// New creates a new Analyzer
func New(opts AnalyzerOptions) *Analyzer {
	a := &Analyzer{
		fset:    token.NewFileSet(),
		schemas: make(map[string]*Schema),
		opts:    opts,
	}

	if opts.UseCache {
		cacheDir := opts.CacheDir
		if cacheDir == "" {
			cacheDir = filepath.Join(opts.Dir, ".gospec-cache")
		}
		a.cache = NewCache(cacheDir)
	}

	return a
}

// RegisterRouter adds a router detector
func (a *Analyzer) RegisterRouter(r RouterDetector) {
	a.routers = append(a.routers, r)
}

// Analyze performs the analysis
func (a *Analyzer) Analyze(ctx context.Context) (*AnalysisResult, error) {
	start := time.Now()

	// Load packages
	if err := a.loadPackages(ctx); err != nil {
		return nil, fmt.Errorf("failed to load packages: %w", err)
	}

	// Extract endpoints from each package
	for _, pkg := range a.pkgs {
		if err := a.analyzePackage(ctx, pkg); err != nil {
			a.errors = append(a.errors, AnalysisError{
				File:    pkg.PkgPath,
				Message: err.Error(),
				Type:    "error",
			})
		}
	}

	// Build result
	result := &AnalysisResult{
		Endpoints: a.endpoints,
		Schemas:   a.schemas,
		Errors:    a.errors,
		Stats: AnalysisStats{
			PackagesAnalyzed: len(a.pkgs),
			EndpointsFound:   len(a.endpoints),
			SchemasGenerated: len(a.schemas),
			Duration:         time.Since(start).String(),
		},
	}

	if a.cache != nil {
		result.Stats.CacheHits = a.cache.hits
		result.Stats.CacheMisses = a.cache.misses
	}

	return result, nil
}

// loadPackages loads Go packages for analysis
func (a *Analyzer) loadPackages(ctx context.Context) error {
	cfg := &packages.Config{
		Context: ctx,
		Mode: packages.NeedName |
			packages.NeedFiles |
			packages.NeedCompiledGoFiles |
			packages.NeedImports |
			packages.NeedDeps |
			packages.NeedTypes |
			packages.NeedSyntax |
			packages.NeedTypesInfo,
		Dir:  a.opts.Dir,
		Fset: a.fset,
	}

	pkgs, err := packages.Load(cfg, a.opts.Patterns...)
	if err != nil {
		return err
	}

	// Check for package errors
	for _, pkg := range pkgs {
		for _, err := range pkg.Errors {
			a.errors = append(a.errors, AnalysisError{
				File:    pkg.PkgPath,
				Message: err.Error(),
				Type:    "error",
			})
		}
	}

	// Filter excluded packages
	a.pkgs = a.filterPackages(pkgs)

	return nil
}

// filterPackages removes excluded packages
func (a *Analyzer) filterPackages(pkgs []*packages.Package) []*packages.Package {
	if len(a.opts.Exclude) == 0 {
		return pkgs
	}

	var filtered []*packages.Package
	for _, pkg := range pkgs {
		excluded := false
		for _, pattern := range a.opts.Exclude {
			if matched, _ := filepath.Match(pattern, pkg.PkgPath); matched {
				excluded = true
				break
			}
		}
		if !excluded {
			filtered = append(filtered, pkg)
		}
	}
	return filtered
}

// analyzePackage extracts endpoints from a single package
func (a *Analyzer) analyzePackage(ctx context.Context, pkg *packages.Package) error {
	// Check cache
	if a.cache != nil {
		if cached, ok := a.cache.Get(pkg.PkgPath, pkg.GoFiles); ok {
			a.endpoints = append(a.endpoints, cached.Endpoints...)
			for name, schema := range cached.Schemas {
				a.schemas[name] = schema
			}
			return nil
		}
	}

	// Try each router detector
	var endpoints []Endpoint
	for _, router := range a.routers {
		if router.Detect(pkg) {
			eps, err := router.Extract(pkg, a.fset)
			if err != nil {
				return fmt.Errorf("%s router extraction failed: %w", router.Name(), err)
			}
			endpoints = append(endpoints, eps...)
		}
	}

	// If no router detected, try generic extraction
	if len(endpoints) == 0 {
		endpoints = a.extractGeneric(pkg)
	}

	// Extract schemas from request/response types
	schemas := a.extractSchemas(pkg, endpoints)

	// Update cache
	if a.cache != nil {
		a.cache.Set(pkg.PkgPath, pkg.GoFiles, CacheEntry{
			Endpoints: endpoints,
			Schemas:   schemas,
		})
	}

	a.endpoints = append(a.endpoints, endpoints...)
	for name, schema := range schemas {
		a.schemas[name] = schema
	}

	return nil
}

// extractGeneric attempts to extract endpoints without router detection
func (a *Analyzer) extractGeneric(pkg *packages.Package) []Endpoint {
	var endpoints []Endpoint

	for _, file := range pkg.Syntax {
		ast.Inspect(file, func(n ast.Node) bool {
			fn, ok := n.(*ast.FuncDecl)
			if !ok {
				return true
			}

			// Look for HTTP handler signatures
			if isHTTPHandler(fn) {
				ep := a.extractFromHandler(pkg, file, fn)
				if ep != nil {
					endpoints = append(endpoints, *ep)
				}
			}

			return true
		})
	}

	return endpoints
}

// isHTTPHandler checks if a function looks like an HTTP handler
func isHTTPHandler(fn *ast.FuncDecl) bool {
	if fn.Type.Params == nil || fn.Type.Params.NumFields() == 0 {
		return false
	}

	// Check for common handler patterns:
	// - func(w http.ResponseWriter, r *http.Request)
	// - func(c *fiber.Ctx) error
	// - func(c *gin.Context)
	// - func(c echo.Context) error

	params := fn.Type.Params.List
	if len(params) == 0 {
		return false
	}

	// Get the first parameter type as string
	firstParam := params[0]
	if firstParam.Type == nil {
		return false
	}

	typeStr := typeToString(firstParam.Type)
	handlerPatterns := []string{
		"ResponseWriter",
		"fiber.Ctx",
		"gin.Context",
		"echo.Context",
		"chi.Router",
	}

	for _, pattern := range handlerPatterns {
		if strings.Contains(typeStr, pattern) {
			return true
		}
	}

	return false
}

// typeToString converts an ast.Expr to a string representation
func typeToString(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return typeToString(t.X) + "." + t.Sel.Name
	case *ast.StarExpr:
		return "*" + typeToString(t.X)
	case *ast.ArrayType:
		return "[]" + typeToString(t.Elt)
	default:
		return ""
	}
}

// extractFromHandler extracts endpoint info from a handler function
func (a *Analyzer) extractFromHandler(pkg *packages.Package, file *ast.File, fn *ast.FuncDecl) *Endpoint {
	pos := a.fset.Position(fn.Pos())

	ep := &Endpoint{
		Handler:   fn.Name.Name,
		Package:   pkg.PkgPath,
		File:      pos.Filename,
		Line:      pos.Line,
		Responses: make(map[int]Response),
	}

	// Extract from comments
	if fn.Doc != nil {
		a.parseComments(ep, fn.Doc)
	}

	// If no method/path found from comments, skip
	if ep.Method == "" || ep.Path == "" {
		return nil
	}

	return ep
}

// parseComments extracts endpoint info from doc comments
func (a *Analyzer) parseComments(ep *Endpoint, doc *ast.CommentGroup) {
	for _, comment := range doc.List {
		text := strings.TrimPrefix(comment.Text, "//")
		text = strings.TrimPrefix(text, "/*")
		text = strings.TrimSuffix(text, "*/")
		text = strings.TrimSpace(text)

		// Parse swaggo-style annotations
		if strings.HasPrefix(text, "@") {
			a.parseSwaggoAnnotation(ep, text)
			continue
		}

		// Parse natural language patterns
		a.parseNaturalComment(ep, text)
	}
}

// parseSwaggoAnnotation parses swaggo-compatible annotations
func (a *Analyzer) parseSwaggoAnnotation(ep *Endpoint, text string) {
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
		ep.Tags = strings.Split(value, ",")
		for i := range ep.Tags {
			ep.Tags[i] = strings.TrimSpace(ep.Tags[i])
		}
	case "@accept":
		// Handled in request body
	case "@produce":
		// Handled in response
	case "@param":
		param := parseParamAnnotation(value)
		if param != nil {
			ep.Parameters = append(ep.Parameters, *param)
		}
	case "@success", "@failure":
		status, resp := parseResponseAnnotation(value)
		if status > 0 {
			ep.Responses[status] = resp
		}
	case "@router":
		method, path := parseRouterAnnotation(value)
		ep.Method = method
		ep.Path = path
	case "@security":
		sec := parseSecurityAnnotation(value)
		if sec != nil {
			ep.Security = append(ep.Security, sec)
		}
	case "@deprecated":
		ep.Deprecated = true
	case "@id":
		ep.OperationID = value
	}
}

// parseNaturalComment parses natural language comments
func (a *Analyzer) parseNaturalComment(ep *Endpoint, text string) {
	lower := strings.ToLower(text)

	// Check for HTTP method patterns
	methods := []string{"GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "OPTIONS"}
	for _, method := range methods {
		if strings.HasPrefix(lower, strings.ToLower(method)+" ") {
			ep.Method = method
			// Extract path after method
			rest := strings.TrimSpace(text[len(method):])
			if idx := strings.Index(rest, " "); idx > 0 {
				ep.Path = rest[:idx]
			} else {
				ep.Path = rest
			}
			return
		}
	}

	// If no summary yet, use first non-empty line
	if ep.Summary == "" && text != "" && !strings.HasPrefix(text, "@") {
		ep.Summary = text
	}
}

// parseParamAnnotation parses @Param annotation
func parseParamAnnotation(value string) *Parameter {
	// Format: name location type required "description"
	parts := strings.Fields(value)
	if len(parts) < 4 {
		return nil
	}

	param := &Parameter{
		Name:     parts[0],
		In:       parts[1],
		Required: parts[3] == "true",
		Schema: &Schema{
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

// parseResponseAnnotation parses @Success/@Failure annotation
func parseResponseAnnotation(value string) (int, Response) {
	// Format: status {type} description
	parts := strings.Fields(value)
	if len(parts) < 1 {
		return 0, Response{}
	}

	var status int
	fmt.Sscanf(parts[0], "%d", &status)
	if status == 0 {
		return 0, Response{}
	}

	resp := Response{
		Content: make(map[string]MediaType),
	}

	// Extract description
	if idx := strings.Index(value, `"`); idx > 0 {
		if end := strings.LastIndex(value, `"`); end > idx {
			resp.Description = value[idx+1 : end]
		}
	}

	if resp.Description == "" {
		resp.Description = fmt.Sprintf("Response %d", status)
	}

	return status, resp
}

// parseRouterAnnotation parses @Router annotation
func parseRouterAnnotation(value string) (method, path string) {
	// Format: /path [method]
	parts := strings.Fields(value)
	if len(parts) < 2 {
		return "", ""
	}

	path = parts[0]
	method = strings.Trim(parts[1], "[]")
	method = strings.ToUpper(method)

	return method, path
}

// parseSecurityAnnotation parses @Security annotation
func parseSecurityAnnotation(value string) SecurityRequirement {
	parts := strings.Fields(value)
	if len(parts) == 0 {
		return nil
	}

	name := parts[0]
	var scopes []string
	if len(parts) > 1 {
		scopes = parts[1:]
	}

	return SecurityRequirement{name: scopes}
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

// extractSchemas extracts JSON schemas from types used in endpoints
func (a *Analyzer) extractSchemas(pkg *packages.Package, endpoints []Endpoint) map[string]*Schema {
	schemas := make(map[string]*Schema)

	// TODO: Implement full schema extraction from Go types
	// This will use pkg.TypesInfo to resolve types

	return schemas
}
