package router

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/bitnob/apidocs/pkg/analyzer"
	"golang.org/x/tools/go/packages"
)

// EchoDetector detects and extracts routes from Echo applications
type EchoDetector struct{}

// NewEchoDetector creates a new Echo router detector
func NewEchoDetector() *EchoDetector {
	return &EchoDetector{}
}

// Name returns the router name
func (d *EchoDetector) Name() string {
	return "echo"
}

// Detect checks if the package uses Echo
func (d *EchoDetector) Detect(pkg *packages.Package) bool {
	for _, imp := range pkg.Imports {
		if strings.Contains(imp.PkgPath, "labstack/echo") {
			return true
		}
	}
	return false
}

// Extract extracts endpoints from Echo route registrations
func (d *EchoDetector) Extract(pkg *packages.Package, fset *token.FileSet) ([]analyzer.Endpoint, error) {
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

			method := echoMethodFromSelector(sel.Sel.Name)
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

// extractEndpoint extracts endpoint info from an Echo route registration
func (d *EchoDetector) extractEndpoint(pkg *packages.Package, fset *token.FileSet, call *ast.CallExpr, method string) *analyzer.Endpoint {
	if len(call.Args) < 2 {
		return nil
	}

	// First arg is the path
	path := extractStringLiteral(call.Args[0])
	if path == "" {
		return nil
	}

	// Convert Echo path params (:id) to OpenAPI format ({id})
	path = convertEchoPath(path)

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
	d.extractHandlerInfo(pkg, fset, ep, handler)

	return ep
}

// extractHandlerInfo extracts information from the handler argument
func (d *EchoDetector) extractHandlerInfo(pkg *packages.Package, fset *token.FileSet, ep *analyzer.Endpoint, handler ast.Expr) {
	extractor := analyzer.NewTypeExtractor(pkg, fset)

	switch h := handler.(type) {
	case *ast.Ident:
		ep.Handler = h.Name

		// Find the function declaration
		for _, file := range pkg.Syntax {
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

// echoMethodFromSelector returns HTTP method from Echo method name
func echoMethodFromSelector(name string) string {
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
	case "TRACE":
		return "TRACE"
	case "Any":
		return "ALL"
	default:
		return ""
	}
}

// convertEchoPath converts Echo path params to OpenAPI format
func convertEchoPath(path string) string {
	// Echo uses :param and *param (wildcard)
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
