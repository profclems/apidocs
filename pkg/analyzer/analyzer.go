package analyzer

import (
	"context"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/bitnob/apidocs/pkg/comments"
	"golang.org/x/tools/go/packages"
)

// Global comment parser instance
var commentParser = comments.NewParser()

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
			cacheDir = filepath.Join(opts.Dir, ".apidocs-cache")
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
		result.Stats.CacheHits, result.Stats.CacheMisses = a.cache.Stats()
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
	// Collect all comment lines
	var lines []string
	for _, comment := range doc.List {
		text := strings.TrimPrefix(comment.Text, "//")
		text = strings.TrimPrefix(text, "/*")
		text = strings.TrimSuffix(text, "*/")
		text = strings.TrimSpace(text)
		lines = append(lines, text)
	}

	// Use the new parser
	parsed := commentParser.Parse(lines)

	// Apply parsed values to endpoint
	if parsed.Summary != "" {
		ep.Summary = parsed.Summary
	}
	if parsed.Description != "" {
		ep.Description = parsed.Description
	}
	if parsed.Method != "" {
		ep.Method = parsed.Method
	}
	if parsed.Path != "" {
		ep.Path = parsed.Path
	}
	if len(parsed.Tags) > 0 {
		ep.Tags = parsed.Tags
	}
	if parsed.OperationID != "" {
		ep.OperationID = parsed.OperationID
	}
	if parsed.Deprecated {
		ep.Deprecated = true
	}

	// Convert parsed parameters
	for _, p := range parsed.Parameters {
		param := Parameter{
			Name:        p.Name,
			In:          p.In,
			Description: p.Description,
			Required:    p.Required,
			Schema:      &Schema{Type: goTypeToJSONType(p.Type)},
		}
		if p.Example != "" {
			param.Example = p.Example
		}
		ep.Parameters = append(ep.Parameters, param)
	}

	// Convert parsed responses
	for _, r := range parsed.Responses {
		if ep.Responses == nil {
			ep.Responses = make(map[int]Response)
		}
		ep.Responses[r.Status] = Response{
			Description: r.Description,
			Content:     make(map[string]MediaType),
		}
	}

	// Convert security requirements
	for _, sec := range parsed.Security {
		ep.Security = append(ep.Security, SecurityRequirement{sec: []string{}})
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

	if pkg.TypesInfo == nil {
		return schemas
	}

	extractor := NewTypeExtractor(pkg, a.fset)
	seenTypes := make(map[string]bool)

	// Find handlers and extract their types
	for _, file := range pkg.Syntax {
		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.FuncDecl:
				// Extract types from named handlers
				extracted := extractor.ExtractFromFunc(node)
				a.processExtractedTypes(extracted, pkg, schemas, seenTypes)

			case *ast.FuncLit:
				// Extract types from inline handlers
				extracted := extractor.ExtractFromFuncLit(node)
				a.processExtractedTypes(extracted, pkg, schemas, seenTypes)
			}
			return true
		})
	}

	return schemas
}

// processExtractedTypes converts extracted Go types to schemas
func (a *Analyzer) processExtractedTypes(extracted *ExtractedTypes, pkg *packages.Package, schemas map[string]*Schema, seen map[string]bool) {
	if extracted == nil {
		return
	}

	// Process response types
	for _, t := range extracted.ResponseTypes {
		a.typeToSchema(t, pkg, schemas, seen)
	}

	// Process request types
	for _, t := range extracted.RequestTypes {
		a.typeToSchema(t, pkg, schemas, seen)
	}
}

// typeToSchema converts a Go type to an OpenAPI schema
func (a *Analyzer) typeToSchema(t types.Type, pkg *packages.Package, schemas map[string]*Schema, seen map[string]bool) *Schema {
	if t == nil {
		return nil
	}

	switch typ := t.(type) {
	case *types.Named:
		return a.namedTypeToSchema(typ, pkg, schemas, seen)

	case *types.Pointer:
		schema := a.typeToSchema(typ.Elem(), pkg, schemas, seen)
		if schema != nil {
			schema.Nullable = true
		}
		return schema

	case *types.Slice:
		return a.sliceTypeToSchema(typ, pkg, schemas, seen)

	case *types.Map:
		return a.mapTypeToSchema(typ, pkg, schemas, seen)

	case *types.Struct:
		return a.structTypeToSchema(typ, "", pkg, schemas, seen)

	case *types.Basic:
		return a.basicTypeToSchema(typ)

	case *types.Interface:
		return &Schema{Type: "object"}

	default:
		return &Schema{Type: "object"}
	}
}

// namedTypeToSchema handles named types
func (a *Analyzer) namedTypeToSchema(t *types.Named, pkg *packages.Package, schemas map[string]*Schema, seen map[string]bool) *Schema {
	typeName := t.Obj().Name()
	pkgPath := ""
	if t.Obj().Pkg() != nil {
		pkgPath = t.Obj().Pkg().Path()
	}

	key := pkgPath + "." + typeName

	// Handle well-known types from stdlib
	if schema := a.handleWellKnownType(key, t.Underlying()); schema != nil {
		return schema
	}

	// Skip stdlib types - inline them instead of creating refs
	if a.isStdlibPackage(pkgPath) {
		return a.typeToSchema(t.Underlying(), pkg, schemas, seen)
	}

	// Skip if already processed
	if seen[key] {
		return &Schema{Ref: "#/components/schemas/" + typeName}
	}
	seen[key] = true

	// Process the underlying type
	underlying := t.Underlying()

	// For struct types, create a named schema
	if structType, ok := underlying.(*types.Struct); ok {
		schema := a.structTypeToSchema(structType, typeName, pkg, schemas, seen)
		if schema != nil {
			schemas[typeName] = schema
			return &Schema{Ref: "#/components/schemas/" + typeName}
		}
	}

	// For basic type aliases (string, int, etc.), check for const enum values
	if basic, ok := underlying.(*types.Basic); ok {
		schema := a.basicTypeToSchema(basic)
		enumValues := a.extractConstEnumValues(t, pkg)
		if len(enumValues) > 0 {
			schema.Enum = enumValues
			schema.Title = typeName
		}
		return schema
	}

	// For other types, just convert the underlying type
	return a.typeToSchema(underlying, pkg, schemas, seen)
}

// handleWellKnownType returns a schema for well-known types, or nil if not a well-known type
func (a *Analyzer) handleWellKnownType(fullName string, underlying types.Type) *Schema {
	switch fullName {
	case "time.Time":
		return &Schema{Type: "string", Format: "date-time"}
	case "time.Duration":
		return &Schema{Type: "integer", Format: "int64"}
	case "github.com/google/uuid.UUID":
		return &Schema{Type: "string", Format: "uuid"}
	case "encoding/json.RawMessage":
		return &Schema{Type: "object"}
	case "net/http.Header":
		return &Schema{
			Type: "object",
			AdditionalProperties: &Schema{
				Type:  "array",
				Items: &Schema{Type: "string"},
			},
		}
	case "net/url.URL":
		return &Schema{Type: "string", Format: "uri"}
	}
	return nil
}

// isStdlibPackage checks if a package path is from the standard library
func (a *Analyzer) isStdlibPackage(pkgPath string) bool {
	if pkgPath == "" {
		return false
	}
	// Standard library packages don't have dots in their import paths
	// (except for golang.org/x/... which we don't want to treat as stdlib)
	for i := 0; i < len(pkgPath); i++ {
		if pkgPath[i] == '.' {
			return false
		}
	}
	return true
}

// extractConstEnumValues finds all const values declared with the given named type
// This supports the idiomatic Go pattern:
//
//	type Status string
//	const (
//	    StatusPending   Status = "pending"
//	    StatusActive    Status = "active"
//	    StatusCompleted Status = "completed"
//	)
func (a *Analyzer) extractConstEnumValues(t *types.Named, pkg *packages.Package) []any {
	if pkg == nil || pkg.Syntax == nil {
		return nil
	}

	typeName := t.Obj().Name()
	var values []any

	// Scan all files in the package for const declarations
	for _, file := range pkg.Syntax {
		for _, decl := range file.Decls {
			genDecl, ok := decl.(*ast.GenDecl)
			if !ok || genDecl.Tok != token.CONST {
				continue
			}

			// Process each const spec in the block
			for _, spec := range genDecl.Specs {
				valueSpec, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}

				// Check if this const has an explicit type matching our target type
				if valueSpec.Type != nil {
					if ident, ok := valueSpec.Type.(*ast.Ident); ok && ident.Name == typeName {
						// Extract values for each name in this spec
						for i, name := range valueSpec.Names {
							if name.Name == "_" {
								continue // Skip blank identifiers
							}
							if i < len(valueSpec.Values) {
								if val := a.extractConstValue(valueSpec.Values[i], pkg); val != nil {
									values = append(values, val)
								}
							}
						}
					}
				} else if pkg.TypesInfo != nil {
					// No explicit type - check if the const's type matches via type info
					for i, name := range valueSpec.Names {
						if name.Name == "_" {
							continue
						}
						if obj := pkg.TypesInfo.Defs[name]; obj != nil {
							if constObj, ok := obj.(*types.Const); ok {
								if named, ok := constObj.Type().(*types.Named); ok {
									if named.Obj().Name() == typeName {
										if i < len(valueSpec.Values) {
											if val := a.extractConstValue(valueSpec.Values[i], pkg); val != nil {
												values = append(values, val)
											}
										} else {
											// iota-style: get value from type info
											if val := a.extractConstValueFromConst(constObj); val != nil {
												values = append(values, val)
											}
										}
									}
								}
							}
						}
					}
				}
			}
		}
	}

	return values
}

// extractConstValue extracts the value from a const expression
func (a *Analyzer) extractConstValue(expr ast.Expr, pkg *packages.Package) any {
	switch v := expr.(type) {
	case *ast.BasicLit:
		// String literal: "pending"
		if v.Kind == token.STRING {
			// Remove quotes
			s := v.Value
			if len(s) >= 2 {
				if s[0] == '"' && s[len(s)-1] == '"' {
					return s[1 : len(s)-1]
				}
				if s[0] == '`' && s[len(s)-1] == '`' {
					return s[1 : len(s)-1]
				}
			}
			return s
		}
		// Integer literal
		if v.Kind == token.INT {
			var i int64
			fmt.Sscanf(v.Value, "%d", &i)
			return i
		}
		// Float literal
		if v.Kind == token.FLOAT {
			var f float64
			fmt.Sscanf(v.Value, "%f", &f)
			return f
		}
	case *ast.Ident:
		// Could be iota or another const - use type info
		if pkg.TypesInfo != nil {
			if obj := pkg.TypesInfo.Uses[v]; obj != nil {
				if constObj, ok := obj.(*types.Const); ok {
					return a.extractConstValueFromConst(constObj)
				}
			}
		}
	case *ast.BinaryExpr:
		// For iota expressions, get evaluated value from type info
		if pkg.TypesInfo != nil {
			if tv, ok := pkg.TypesInfo.Types[expr]; ok && tv.Value != nil {
				return a.constValueToAny(tv.Value)
			}
		}
	}
	return nil
}

// extractConstValueFromConst gets the const value from type info
func (a *Analyzer) extractConstValueFromConst(c *types.Const) any {
	if c.Val() == nil {
		return nil
	}
	return a.constValueToAny(c.Val())
}

// constValueToAny converts a constant.Value to any
func (a *Analyzer) constValueToAny(v constant.Value) any {
	switch v.Kind() {
	case constant.String:
		return constant.StringVal(v)
	case constant.Int:
		if i, ok := constant.Int64Val(v); ok {
			return i
		}
		return v.String()
	case constant.Float:
		if f, ok := constant.Float64Val(v); ok {
			return f
		}
		return v.String()
	case constant.Bool:
		return constant.BoolVal(v)
	default:
		return v.String()
	}
}

// structTypeToSchema converts a struct type to schema
func (a *Analyzer) structTypeToSchema(t *types.Struct, name string, pkg *packages.Package, schemas map[string]*Schema, seen map[string]bool) *Schema {
	schema := &Schema{
		Type:       "object",
		Title:      name,
		Properties: make(map[string]*Schema),
	}

	for i := range t.NumFields() {
		field := t.Field(i)
		tag := t.Tag(i)

		// Skip unexported fields
		if !field.Exported() {
			continue
		}

		// Parse JSON tag
		jsonName := field.Name()
		isOmitempty := false

		if tagValue := getTagValue(tag, "json"); tagValue != "" {
			parts := strings.Split(tagValue, ",")
			if parts[0] == "-" {
				continue
			}
			if parts[0] != "" {
				jsonName = parts[0]
			}
			for _, opt := range parts[1:] {
				if opt == "omitempty" {
					isOmitempty = true
				}
			}
		}

		// Generate field schema
		fieldSchema := a.typeToSchema(field.Type(), pkg, schemas, seen)
		if fieldSchema == nil {
			continue
		}

		// Apply additional tag modifiers
		applyFieldTags(fieldSchema, tag)

		if isOmitempty {
			fieldSchema.Nullable = true
		} else {
			schema.Required = append(schema.Required, jsonName)
		}

		schema.Properties[jsonName] = fieldSchema
	}

	return schema
}

// sliceTypeToSchema handles slice types
func (a *Analyzer) sliceTypeToSchema(t *types.Slice, pkg *packages.Package, schemas map[string]*Schema, seen map[string]bool) *Schema {
	// Special case for []byte
	if basic, ok := t.Elem().(*types.Basic); ok && basic.Kind() == types.Byte {
		return &Schema{Type: "string", Format: "byte"}
	}

	items := a.typeToSchema(t.Elem(), pkg, schemas, seen)
	return &Schema{
		Type:  "array",
		Items: items,
	}
}

// mapTypeToSchema handles map types
func (a *Analyzer) mapTypeToSchema(t *types.Map, pkg *packages.Package, schemas map[string]*Schema, seen map[string]bool) *Schema {
	valueSchema := a.typeToSchema(t.Elem(), pkg, schemas, seen)
	return &Schema{
		Type:                 "object",
		AdditionalProperties: valueSchema,
	}
}

// basicTypeToSchema converts basic Go types
func (a *Analyzer) basicTypeToSchema(t *types.Basic) *Schema {
	switch t.Kind() {
	case types.Bool:
		return &Schema{Type: "boolean"}
	case types.Int, types.Int8, types.Int16, types.Int32,
		types.Uint, types.Uint8, types.Uint16, types.Uint32:
		return &Schema{Type: "integer", Format: "int32"}
	case types.Int64, types.Uint64:
		return &Schema{Type: "integer", Format: "int64"}
	case types.Float32:
		return &Schema{Type: "number", Format: "float"}
	case types.Float64:
		return &Schema{Type: "number", Format: "double"}
	case types.String:
		return &Schema{Type: "string"}
	default:
		return &Schema{Type: "string"}
	}
}

// getTagValue extracts a value from a struct tag
func getTagValue(tag, key string) string {
	for tag != "" {
		// Skip leading space
		i := 0
		for i < len(tag) && tag[i] == ' ' {
			i++
		}
		tag = tag[i:]
		if tag == "" {
			break
		}

		// Find key
		i = 0
		for i < len(tag) && tag[i] > ' ' && tag[i] != ':' && tag[i] != '"' && tag[i] != 0x7f {
			i++
		}
		if i == 0 || i+1 >= len(tag) || tag[i] != ':' || tag[i+1] != '"' {
			break
		}
		name := tag[:i]
		tag = tag[i+1:]

		// Find value
		i = 1
		for i < len(tag) && tag[i] != '"' {
			if tag[i] == '\\' {
				i++
			}
			i++
		}
		if i >= len(tag) {
			break
		}
		qvalue := tag[:i+1]
		tag = tag[i+1:]

		if name == key {
			value := qvalue[1 : len(qvalue)-1]
			return value
		}
	}
	return ""
}

// applyFieldTags applies validation tags to a schema
func applyFieldTags(schema *Schema, tag string) {
	// Parse validate tag
	if validate := getTagValue(tag, "validate"); validate != "" {
		rules := strings.Split(validate, ",")
		for _, rule := range rules {
			parts := strings.SplitN(rule, "=", 2)
			name := parts[0]
			value := ""
			if len(parts) > 1 {
				value = parts[1]
			}

			switch name {
			case "email":
				schema.Format = "email"
			case "url", "uri":
				schema.Format = "uri"
			case "uuid":
				schema.Format = "uuid"
			case "min":
				if v, err := parseInt(value); err == nil {
					if schema.Type == "string" {
						schema.MinLength = &v
					} else if schema.Type == "integer" || schema.Type == "number" {
						f := float64(v)
						schema.Minimum = &f
					}
				}
			case "max":
				if v, err := parseInt(value); err == nil {
					if schema.Type == "string" {
						schema.MaxLength = &v
					} else if schema.Type == "integer" || schema.Type == "number" {
						f := float64(v)
						schema.Maximum = &f
					}
				}
			case "oneof":
				values := strings.Fields(value)
				schema.Enum = make([]any, len(values))
				for i, v := range values {
					schema.Enum[i] = v
				}
			}
		}
	}

	// Parse example tag
	if example := getTagValue(tag, "example"); example != "" {
		schema.Example = example
	}

	// Parse description tag
	if desc := getTagValue(tag, "doc"); desc != "" {
		schema.Description = desc
	}
}

// parseInt parses an integer from string
func parseInt(s string) (int, error) {
	return strconv.Atoi(s)
}
