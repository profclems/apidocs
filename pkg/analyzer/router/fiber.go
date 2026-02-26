package router

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/bitnob/apidocs/pkg/analyzer"
	"golang.org/x/tools/go/packages"
)

// FiberDetector detects and extracts routes from Fiber applications
type FiberDetector struct{}

// NewFiberDetector creates a new Fiber router detector
func NewFiberDetector() *FiberDetector {
	return &FiberDetector{}
}

// Name returns the router name
func (d *FiberDetector) Name() string {
	return "fiber"
}

// Detect checks if the package uses Fiber
func (d *FiberDetector) Detect(pkg *packages.Package) bool {
	for _, imp := range pkg.Imports {
		if strings.Contains(imp.PkgPath, "gofiber/fiber") {
			return true
		}
	}
	return false
}

// Extract extracts endpoints from Fiber route registrations
func (d *FiberDetector) Extract(pkg *packages.Package, fset *token.FileSet) ([]analyzer.Endpoint, error) {
	var endpoints []analyzer.Endpoint

	for _, file := range pkg.Syntax {
		ast.Inspect(file, func(n ast.Node) bool {
			// Look for method calls like app.Get, app.Post, etc.
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}

			method := fiberMethodFromSelector(sel.Sel.Name)
			if method == "" {
				return true
			}

			ep := d.extractEndpoint(pkg, fset, call, method)
			if ep != nil {
				endpoints = append(endpoints, *ep)
			}

			return true
		})
	}

	return endpoints, nil
}

// extractEndpoint extracts endpoint info from a Fiber route registration
func (d *FiberDetector) extractEndpoint(pkg *packages.Package, fset *token.FileSet, call *ast.CallExpr, method string) *analyzer.Endpoint {
	if len(call.Args) < 2 {
		return nil
	}

	// First arg is the path
	path := extractStringLiteral(call.Args[0])
	if path == "" {
		return nil
	}

	// Convert Fiber path params (:id) to OpenAPI format ({id})
	path = convertFiberPath(path)

	pos := fset.Position(call.Pos())

	ep := &analyzer.Endpoint{
		Method:    method,
		Path:      path,
		Package:   pkg.PkgPath,
		File:      pos.Filename,
		Line:      pos.Line,
		Responses: make(map[int]analyzer.Response),
	}

	// Try to extract handler info
	handler := call.Args[len(call.Args)-1]
	d.extractHandlerInfo(pkg, fset, ep, handler)

	return ep
}

// extractHandlerInfo extracts information from the handler argument
func (d *FiberDetector) extractHandlerInfo(pkg *packages.Package, fset *token.FileSet, ep *analyzer.Endpoint, handler ast.Expr) {
	extractor := analyzer.NewTypeExtractor(pkg, fset)

	switch h := handler.(type) {
	case *ast.Ident:
		// Direct function reference
		ep.Handler = h.Name

		// Find the function declaration to get comments and extract types
		for _, file := range pkg.Syntax {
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
		}

	case *ast.SelectorExpr:
		// Method reference like handler.Create
		if x, ok := h.X.(*ast.Ident); ok {
			ep.Handler = x.Name + "." + h.Sel.Name
		} else {
			ep.Handler = h.Sel.Name
		}

	case *ast.FuncLit:
		// Inline function - extract from comments above the route
		ep.Handler = "anonymous"

		// Extract types from inline handler
		extracted := extractor.ExtractFromFuncLit(h)
		linkTypesToEndpoint(ep, extracted, pkg)
	}

	// Generate operation ID if not set
	if ep.OperationID == "" {
		ep.OperationID = generateOperationID(ep.Method, ep.Path)
	}

	// Generate summary from handler name if not set
	if ep.Summary == "" && ep.Handler != "" {
		ep.Summary = handlerToSummary(ep.Handler)
	}
}

// fiberMethodFromSelector returns HTTP method from Fiber method name
func fiberMethodFromSelector(name string) string {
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
	case "All":
		return "ALL"
	default:
		return ""
	}
}

// convertFiberPath converts Fiber path params to OpenAPI format
func convertFiberPath(path string) string {
	// Convert :param to {param}
	// Convert :param? to {param} (optional handled differently in OpenAPI)
	result := strings.Builder{}
	i := 0

	for i < len(path) {
		if path[i] == ':' {
			// Found a parameter
			result.WriteByte('{')
			i++

			// Read parameter name
			for i < len(path) && path[i] != '/' && path[i] != '?' {
				result.WriteByte(path[i])
				i++
			}

			// Skip optional marker
			if i < len(path) && path[i] == '?' {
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
