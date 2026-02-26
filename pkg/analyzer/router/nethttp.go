package router

import (
	"go/ast"
	"go/token"
	"strings"

	"github.com/bitnob/apidocs/pkg/analyzer"
	"golang.org/x/tools/go/packages"
)

// NetHTTPDetector detects and extracts routes from net/http applications
type NetHTTPDetector struct{}

// NewNetHTTPDetector creates a new net/http router detector
func NewNetHTTPDetector() *NetHTTPDetector {
	return &NetHTTPDetector{}
}

// Name returns the router name
func (d *NetHTTPDetector) Name() string {
	return "net/http"
}

// Detect checks if the package uses net/http
func (d *NetHTTPDetector) Detect(pkg *packages.Package) bool {
	for _, imp := range pkg.Imports {
		if imp.PkgPath == "net/http" {
			return true
		}
	}
	return false
}

// Extract extracts endpoints from net/http route registrations
func (d *NetHTTPDetector) Extract(pkg *packages.Package, fset *token.FileSet) ([]analyzer.Endpoint, error) {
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

			// Look for mux.HandleFunc, mux.Handle, http.HandleFunc, http.Handle
			method := sel.Sel.Name
			if method != "HandleFunc" && method != "Handle" {
				return true
			}

			ep := d.extractEndpoint(pkg, fset, call, file)
			if ep != nil {
				endpoints = append(endpoints, *ep)
			}

			return true
		})
	}

	return endpoints, nil
}

// extractEndpoint extracts endpoint info from a HandleFunc call
func (d *NetHTTPDetector) extractEndpoint(pkg *packages.Package, fset *token.FileSet, call *ast.CallExpr, file *ast.File) *analyzer.Endpoint {
	if len(call.Args) < 2 {
		return nil
	}

	// First arg is the path
	path := extractStringLiteral(call.Args[0])
	if path == "" {
		return nil
	}

	pos := fset.Position(call.Pos())

	ep := &analyzer.Endpoint{
		Method:    "GET", // Default, will try to infer from handler
		Path:      path,
		Package:   pkg.PkgPath,
		File:      pos.Filename,
		Line:      pos.Line,
		Responses: make(map[int]analyzer.Response),
	}

	// Extract handler info
	handler := call.Args[1]
	d.extractHandlerInfo(pkg, fset, ep, handler, file)

	// Try to infer method from handler body or path
	if ep.Method == "GET" {
		ep.Method = d.inferMethodFromPath(path, ep.Handler)
	}

	// Generate operation ID
	if ep.OperationID == "" {
		ep.OperationID = generateOperationID(ep.Method, ep.Path)
	}

	return ep
}

// extractHandlerInfo extracts information from the handler argument
func (d *NetHTTPDetector) extractHandlerInfo(pkg *packages.Package, fset *token.FileSet, ep *analyzer.Endpoint, handler ast.Expr, file *ast.File) {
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

			// Try to infer method from function body
			method := d.inferMethodFromBody(fn)
			if method != "" {
				ep.Method = method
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

		// Try to infer method from inline function body
		method := d.inferMethodFromFuncLit(h)
		if method != "" {
			ep.Method = method
		}

		// Look for comments above the HandleFunc call
		d.extractInlineComments(ep, fset, file, h.Pos())

		// Extract types from inline handler
		extracted := extractor.ExtractFromFuncLit(h)
		linkTypesToEndpoint(ep, extracted, pkg)
	}

	if ep.Summary == "" && ep.Handler != "" {
		ep.Summary = handlerToSummary(ep.Handler)
	}
}

// inferMethodFromBody tries to determine HTTP method from function body
func (d *NetHTTPDetector) inferMethodFromBody(fn *ast.FuncDecl) string {
	if fn.Body == nil {
		return ""
	}

	var method string
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		// Look for r.Method == "POST" patterns
		binary, ok := n.(*ast.BinaryExpr)
		if ok && binary.Op.String() == "==" {
			if d.isMethodCheck(binary) {
				method = d.extractMethodFromBinary(binary)
				return false
			}
		}

		// Look for switch r.Method patterns
		sw, ok := n.(*ast.SwitchStmt)
		if ok {
			if sel, ok := sw.Tag.(*ast.SelectorExpr); ok {
				if sel.Sel.Name == "Method" {
					// Found method switch - get first case
					for _, stmt := range sw.Body.List {
						cc, ok := stmt.(*ast.CaseClause)
						if ok && len(cc.List) > 0 {
							if lit, ok := cc.List[0].(*ast.BasicLit); ok {
								method = strings.Trim(lit.Value, `"`)
								return false
							}
						}
					}
				}
			}
		}

		return true
	})

	return method
}

// inferMethodFromFuncLit tries to determine HTTP method from inline function
func (d *NetHTTPDetector) inferMethodFromFuncLit(fn *ast.FuncLit) string {
	if fn.Body == nil {
		return ""
	}

	var method string
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		binary, ok := n.(*ast.BinaryExpr)
		if ok && binary.Op.String() == "==" {
			if d.isMethodCheck(binary) {
				method = d.extractMethodFromBinary(binary)
				return false
			}
		}
		return true
	})

	return method
}

// isMethodCheck checks if a binary expression is comparing r.Method
func (d *NetHTTPDetector) isMethodCheck(binary *ast.BinaryExpr) bool {
	// Check left side for r.Method
	if sel, ok := binary.X.(*ast.SelectorExpr); ok {
		if sel.Sel.Name == "Method" {
			return true
		}
	}
	// Check right side
	if sel, ok := binary.Y.(*ast.SelectorExpr); ok {
		if sel.Sel.Name == "Method" {
			return true
		}
	}
	return false
}

// extractMethodFromBinary extracts HTTP method from comparison
func (d *NetHTTPDetector) extractMethodFromBinary(binary *ast.BinaryExpr) string {
	// Check for string literal
	if lit, ok := binary.Y.(*ast.BasicLit); ok {
		return strings.Trim(lit.Value, `"`)
	}
	if lit, ok := binary.X.(*ast.BasicLit); ok {
		return strings.Trim(lit.Value, `"`)
	}

	// Check for http.MethodPost etc.
	if sel, ok := binary.Y.(*ast.SelectorExpr); ok {
		return d.methodConstantToString(sel.Sel.Name)
	}
	if sel, ok := binary.X.(*ast.SelectorExpr); ok {
		return d.methodConstantToString(sel.Sel.Name)
	}

	return ""
}

// methodConstantToString converts http.MethodXxx to string
func (d *NetHTTPDetector) methodConstantToString(name string) string {
	switch name {
	case "MethodGet":
		return "GET"
	case "MethodPost":
		return "POST"
	case "MethodPut":
		return "PUT"
	case "MethodDelete":
		return "DELETE"
	case "MethodPatch":
		return "PATCH"
	case "MethodHead":
		return "HEAD"
	case "MethodOptions":
		return "OPTIONS"
	default:
		return ""
	}
}

// inferMethodFromPath guesses method from path patterns
func (d *NetHTTPDetector) inferMethodFromPath(path, handler string) string {
	lowerPath := strings.ToLower(path)
	lowerHandler := strings.ToLower(handler)

	// Check handler name patterns
	if strings.Contains(lowerHandler, "create") || strings.Contains(lowerHandler, "add") {
		return "POST"
	}
	if strings.Contains(lowerHandler, "update") || strings.Contains(lowerHandler, "edit") {
		return "PUT"
	}
	if strings.Contains(lowerHandler, "delete") || strings.Contains(lowerHandler, "remove") {
		return "DELETE"
	}

	// Check path patterns
	if strings.Contains(lowerPath, "/create") || strings.Contains(lowerPath, "/add") {
		return "POST"
	}
	if strings.Contains(lowerPath, "/update") || strings.Contains(lowerPath, "/edit") {
		return "PUT"
	}
	if strings.Contains(lowerPath, "/delete") || strings.Contains(lowerPath, "/remove") {
		return "DELETE"
	}

	return "GET"
}

// extractInlineComments looks for comments near an inline handler
func (d *NetHTTPDetector) extractInlineComments(ep *analyzer.Endpoint, fset *token.FileSet, file *ast.File, pos token.Pos) {
	position := fset.Position(pos)

	for _, cg := range file.Comments {
		cgPos := fset.Position(cg.End())
		// Look for comments on the line before or same line
		if cgPos.Line == position.Line || cgPos.Line == position.Line-1 {
			extractCommentsToEndpoint(ep, cg)
			return
		}
	}
}
