package router

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/bitnob/gospec/pkg/analyzer"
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
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}

			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}

			method := chiMethodFromSelector(sel.Sel.Name)
			if method == "" {
				return true
			}

			ep := d.extractEndpoint(pkg, fset, call, method, file)
			if ep != nil {
				endpoints = append(endpoints, *ep)
			}

			return true
		})
	}

	return endpoints, nil
}

// extractEndpoint extracts endpoint info from a Chi route registration
func (d *ChiDetector) extractEndpoint(pkg *packages.Package, fset *token.FileSet, call *ast.CallExpr, method string, file *ast.File) *analyzer.Endpoint {
	if len(call.Args) < 2 {
		return nil
	}

	// First arg is the path
	path := extractStringLiteral(call.Args[0])
	if path == "" {
		return nil
	}

	// Convert Chi path params ({id}) - Chi already uses OpenAPI format
	// but also supports {id:regex} which we need to clean up
	path = convertChiPath(path)

	pos := fset.Position(call.Pos())

	ep := &analyzer.Endpoint{
		Method:    method,
		Path:      path,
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

// convertChiPath cleans up Chi path params
func convertChiPath(path string) string {
	// Chi uses {param} and {param:regex}
	// We need to remove the :regex part
	result := strings.Builder{}
	i := 0

	for i < len(path) {
		if path[i] == '{' {
			result.WriteByte('{')
			i++

			// Read param name until } or :
			for i < len(path) && path[i] != '}' && path[i] != ':' {
				result.WriteByte(path[i])
				i++
			}

			// Skip regex if present
			if i < len(path) && path[i] == ':' {
				for i < len(path) && path[i] != '}' {
					i++
				}
			}

			if i < len(path) && path[i] == '}' {
				result.WriteByte('}')
				i++
			}
		} else {
			result.WriteByte(path[i])
			i++
		}
	}

	return result.String()
}
