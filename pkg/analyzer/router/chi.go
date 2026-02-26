package router

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/bitnob/apidocs/pkg/analyzer"
	"golang.org/x/tools/go/packages"
)

// ChiDetector detects and extracts routes from Chi applications
type ChiDetector struct{}

// NewChiDetector creates a new Chi router detector
func NewChiDetector() *ChiDetector {
	return &ChiDetector{}
}

// Name returns the router name
func (d *ChiDetector) Name() string {
	return "chi"
}

// Detect checks if the package uses Chi
func (d *ChiDetector) Detect(pkg *packages.Package) bool {
	for _, imp := range pkg.Imports {
		if strings.Contains(imp.PkgPath, "go-chi/chi") {
			return true
		}
	}
	return false
}

// Extract extracts endpoints from Chi route registrations
func (d *ChiDetector) Extract(pkg *packages.Package, fset *token.FileSet) ([]analyzer.Endpoint, error) {
	var endpoints []analyzer.Endpoint

	for _, file := range pkg.Syntax {
		// Track which nodes we've already processed to avoid duplicates
		processed := make(map[token.Pos]bool)

		// Find the main function or setup function to start tracking routes
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			// Skip already processed nodes
			if processed[call.Pos()] {
				return false
			}

			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}

			// Check for r.Route() or r.Group() calls at top level
			if sel.Sel.Name == "Route" || sel.Sel.Name == "Group" {
				eps := d.extractRouteGroupWithTracking(pkg, fset, call, "", file, processed)
				endpoints = append(endpoints, eps...)
				return false // Don't recurse into this call, we've handled it
			}

			// Check for direct HTTP method calls (not inside a Route/Group)
			method := chiMethodFromSelector(sel.Sel.Name)
			if method == "" {
				return true
			}

			processed[call.Pos()] = true
			ep := d.extractEndpoint(pkg, fset, call, method, "", file)
			if ep != nil {
				endpoints = append(endpoints, *ep)
			}

			return true
		})
	}

	return endpoints, nil
}

// extractRouteGroupWithTracking extracts endpoints from a r.Route() or r.Group() call and tracks processed nodes
func (d *ChiDetector) extractRouteGroupWithTracking(pkg *packages.Package, fset *token.FileSet, call *ast.CallExpr, prefix string, file *ast.File, processed map[token.Pos]bool) []analyzer.Endpoint {
	var endpoints []analyzer.Endpoint

	// Mark this call as processed
	processed[call.Pos()] = true

	// Get the path prefix for Route() or empty for Group()
	var groupPrefix string
	var funcArg ast.Expr

	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}

	if sel.Sel.Name == "Route" {
		// r.Route("/path", func(r chi.Router) { ... })
		if len(call.Args) < 2 {
			return nil
		}
		groupPrefix = extractStringLiteral(call.Args[0])
		funcArg = call.Args[1]
	} else if sel.Sel.Name == "Group" {
		// r.Group(func(r chi.Router) { ... })
		if len(call.Args) < 1 {
			return nil
		}
		groupPrefix = ""
		funcArg = call.Args[0]
	}

	// Combine with parent prefix
	fullPrefix := joinChiPaths(prefix, groupPrefix)

	// Get the function literal
	funcLit, ok := funcArg.(*ast.FuncLit)
	if !ok {
		return nil
	}

	// Inspect the function body for nested routes and endpoints
	ast.Inspect(funcLit.Body, func(n ast.Node) bool {
		innerCall, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}

		// Skip already processed
		if processed[innerCall.Pos()] {
			return false
		}

		innerSel, ok := innerCall.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}

		// Check for nested Route() or Group() calls
		if innerSel.Sel.Name == "Route" || innerSel.Sel.Name == "Group" {
			eps := d.extractRouteGroupWithTracking(pkg, fset, innerCall, fullPrefix, file, processed)
			endpoints = append(endpoints, eps...)
			return false // Don't recurse further into this call
		}

		// Check for HTTP method calls
		method := chiMethodFromSelector(innerSel.Sel.Name)
		if method == "" {
			return true
		}

		processed[innerCall.Pos()] = true
		ep := d.extractEndpoint(pkg, fset, innerCall, method, fullPrefix, file)
		if ep != nil {
			endpoints = append(endpoints, *ep)
		}

		return true
	})

	return endpoints
}

// extractEndpoint extracts endpoint info from a Chi route registration
func (d *ChiDetector) extractEndpoint(pkg *packages.Package, fset *token.FileSet, call *ast.CallExpr, method, prefix string, file *ast.File) *analyzer.Endpoint {
	if len(call.Args) < 2 {
		return nil
	}

	// First arg is the path
	routePath := extractStringLiteral(call.Args[0])
	if routePath == "" {
		return nil
	}

	// Convert Chi path params ({id}) - Chi already uses OpenAPI format
	// but also supports {id:regex} which we need to clean up
	routePath = convertChiPath(routePath)

	// Combine with prefix
	fullPath := joinChiPaths(prefix, routePath)

	pos := fset.Position(call.Pos())

	ep := &analyzer.Endpoint{
		Method:    method,
		Path:      fullPath,
		Package:   pkg.PkgPath,
		File:      pos.Filename,
		Line:      pos.Line,
		Responses: make(map[int]analyzer.Response),
	}

	// Extract handler info
	handler := call.Args[len(call.Args)-1]
	d.extractHandlerInfo(pkg, fset, ep, handler, file)

	return ep
}

// extractHandlerInfo extracts information from the handler argument
func (d *ChiDetector) extractHandlerInfo(pkg *packages.Package, fset *token.FileSet, ep *analyzer.Endpoint, handler ast.Expr, file *ast.File) {
	extractor := analyzer.NewTypeExtractor(pkg, fset)

	switch h := handler.(type) {
	case *ast.Ident:
		ep.Handler = h.Name

		// Find the function declaration
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != h.Name {
				continue
			}

			if fn.Doc != nil {
				extractCommentsToEndpoint(ep, fn.Doc)
			}

			// Extract request/response types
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

// chiMethodFromSelector returns HTTP method from Chi method name
func chiMethodFromSelector(name string) string {
	switch name {
	case "Get":
		return "GET"
	case "Post":
		return "POST"
	case "Put":
		return "PUT"
	case "Delete":
		return "DELETE"
	case "Patch":
		return "PATCH"
	case "Head":
		return "HEAD"
	case "Options":
		return "OPTIONS"
	case "Trace":
		return "TRACE"
	case "Connect":
		return "CONNECT"
	case "MethodFunc":
		return "" // Would need special handling
	default:
		return ""
	}
}

// joinChiPaths joins path segments preserving the leading slash
func joinChiPaths(base, elem string) string {
	// Handle empty base
	if base == "" || base == "/" {
		if elem == "" || elem == "/" {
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
	if elem == "" || elem == "/" {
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

// convertChiPath cleans up Chi path params
func convertChiPath(p string) string {
	// Chi uses {param} and {param:regex}
	// We need to remove the :regex part
	result := strings.Builder{}
	i := 0

	for i < len(p) {
		if p[i] == '{' {
			result.WriteByte('{')
			i++

			// Read param name until } or :
			for i < len(p) && p[i] != '}' && p[i] != ':' {
				result.WriteByte(p[i])
				i++
			}

			// Skip regex if present
			if i < len(p) && p[i] == ':' {
				for i < len(p) && p[i] != '}' {
					i++
				}
			}

			if i < len(p) && p[i] == '}' {
				result.WriteByte('}')
				i++
			}
		} else {
			result.WriteByte(p[i])
			i++
		}
	}

	return result.String()
}
