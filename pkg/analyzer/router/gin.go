package router

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/bitnob/apidocs/pkg/analyzer"
	"golang.org/x/tools/go/packages"
)

// GinDetector detects and extracts routes from Gin applications
type GinDetector struct{}

// NewGinDetector creates a new Gin router detector
func NewGinDetector() *GinDetector {
	return &GinDetector{}
}

// Name returns the router name
func (d *GinDetector) Name() string {
	return "gin"
}

// Detect checks if the package uses Gin
func (d *GinDetector) Detect(pkg *packages.Package) bool {
	for _, imp := range pkg.Imports {
		if strings.Contains(imp.PkgPath, "gin-gonic/gin") {
			return true
		}
	}
	return false
}

// Extract extracts endpoints from Gin route registrations
func (d *GinDetector) Extract(pkg *packages.Package, fset *token.FileSet) ([]analyzer.Endpoint, error) {
	var endpoints []analyzer.Endpoint

	for _, file := range pkg.Syntax {
		// Track router groups: variable name -> prefix
		groups := make(map[string]string)

		// First pass: find all Group() assignments
		ast.Inspect(file, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}

			// Look for: products := r.Group("/api/products")
			if len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
				return true
			}

			call, ok := assign.Rhs[0].(*ast.CallExpr)
			if !ok {
				return true
			}

			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Group" {
				return true
			}

			if len(call.Args) < 1 {
				return true
			}

			prefix := extractStringLiteral(call.Args[0])
			if prefix == "" {
				return true
			}

			// Get the variable name
			ident, ok := assign.Lhs[0].(*ast.Ident)
			if !ok {
				return true
			}

			// Check if the receiver is another group (for nested groups)
			if recvIdent, ok := sel.X.(*ast.Ident); ok {
				if parentPrefix, exists := groups[recvIdent.Name]; exists {
					prefix = joinGinPaths(parentPrefix, prefix)
				}
			}

			groups[ident.Name] = prefix
			return true
		})

		// Second pass: extract endpoints
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}

			method := ginMethodFromSelector(sel.Sel.Name)
			if method == "" {
				return true
			}

			// Determine prefix from receiver variable
			prefix := ""
			if recvIdent, ok := sel.X.(*ast.Ident); ok {
				if p, exists := groups[recvIdent.Name]; exists {
					prefix = p
				}
			}

			ep := d.extractEndpoint(pkg, fset, call, method, prefix, file)
			if ep != nil {
				endpoints = append(endpoints, *ep)
			}

			return true
		})
	}

	return endpoints, nil
}

// extractEndpoint extracts endpoint info from a Gin route registration
func (d *GinDetector) extractEndpoint(pkg *packages.Package, fset *token.FileSet, call *ast.CallExpr, method, prefix string, file *ast.File) *analyzer.Endpoint {
	if len(call.Args) < 2 {
		return nil
	}

	// First arg is the path (can be empty string for group root)
	routePath, ok := extractStringLiteralOrEmpty(call.Args[0])
	if !ok {
		return nil
	}

	// Convert Gin path params (:id) to OpenAPI format ({id})
	routePath = convertGinPath(routePath)

	// Combine with prefix
	fullPath := joinGinPaths(prefix, routePath)

	pos := fset.Position(call.Pos())

	ep := &analyzer.Endpoint{
		Method:    method,
		Path:      fullPath,
		Package:   pkg.PkgPath,
		File:      pos.Filename,
		Line:      pos.Line,
		Responses: make(map[int]analyzer.Response),
	}

	// Try to extract handler info
	handler := call.Args[len(call.Args)-1]
	d.extractHandlerInfo(pkg, fset, ep, handler, file)

	return ep
}

// extractHandlerInfo extracts information from the handler argument
func (d *GinDetector) extractHandlerInfo(pkg *packages.Package, fset *token.FileSet, ep *analyzer.Endpoint, handler ast.Expr, file *ast.File) {
	extractor := analyzer.NewTypeExtractor(pkg, fset)

	switch h := handler.(type) {
	case *ast.Ident:
		ep.Handler = h.Name

		// Find the function declaration in this file
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != h.Name {
				continue
			}

			if fn.Doc != nil {
				extractCommentsToEndpoint(ep, fn.Doc)
			}

			// Extract request/response types from handler body
			extracted := extractor.ExtractFromFunc(fn)
			linkTypesToEndpoint(ep, extracted, pkg)
		}

	case *ast.SelectorExpr:
		if x, ok := h.X.(*ast.Ident); ok {
			ep.Handler = x.Name + "." + h.Sel.Name
		} else {
			ep.Handler = h.Sel.Name
		}

	case *ast.FuncLit:
		ep.Handler = "anonymous"

		// Extract types from inline handler
		extracted := extractor.ExtractFromFuncLit(h)
		linkTypesToEndpoint(ep, extracted, pkg)
	}

	if ep.OperationID == "" {
		ep.OperationID = generateOperationID(ep.Method, ep.Path)
	}

	if ep.Summary == "" && ep.Handler != "" {
		ep.Summary = handlerToSummary(ep.Handler)
	}
}

// ginMethodFromSelector returns HTTP method from Gin method name
func ginMethodFromSelector(name string) string {
	switch name {
	case "GET":
		return "GET"
	case "POST":
		return "POST"
	case "PUT":
		return "PUT"
	case "DELETE":
		return "DELETE"
	case "PATCH":
		return "PATCH"
	case "HEAD":
		return "HEAD"
	case "OPTIONS":
		return "OPTIONS"
	case "Any":
		return "ALL"
	default:
		return ""
	}
}

// convertGinPath converts Gin path params to OpenAPI format
func convertGinPath(path string) string {
	// Gin uses :param and *param (wildcard)
	result := strings.Builder{}
	i := 0

	for i < len(path) {
		if path[i] == ':' || path[i] == '*' {
			result.WriteByte('{')
			i++

			for i < len(path) && path[i] != '/' {
				result.WriteByte(path[i])
				i++
			}

			result.WriteByte('}')
		} else {
			result.WriteByte(path[i])
			i++
		}
	}

	return result.String()
}

// joinGinPaths joins path segments
func joinGinPaths(base, elem string) string {
	if base == "" {
		if elem == "" {
			return "/"
		}
		if strings.HasPrefix(elem, "/") {
			return elem
		}
		return "/" + elem
	}

	// Ensure base has leading slash
	if !strings.HasPrefix(base, "/") {
		base = "/" + base
	}

	// Handle empty element
	if elem == "" {
		return base
	}

	// Remove leading slash from elem for join
	if strings.HasPrefix(elem, "/") {
		elem = elem[1:]
	}

	// Remove trailing slash from base
	base = strings.TrimSuffix(base, "/")

	return base + "/" + elem
}
