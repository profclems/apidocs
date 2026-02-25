package analyzer

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/packages"
)

// TypeExtractor extracts request/response types from handler functions
type TypeExtractor struct {
	pkg      *packages.Package
	fset     *token.FileSet
	typeInfo *types.Info
}

// NewTypeExtractor creates a new type extractor
func NewTypeExtractor(pkg *packages.Package, fset *token.FileSet) *TypeExtractor {
	return &TypeExtractor{
		pkg:      pkg,
		fset:     fset,
		typeInfo: pkg.TypesInfo,
	}
}

// ExtractedTypes holds the types found in a handler
type ExtractedTypes struct {
	RequestTypes  []types.Type
	ResponseTypes []types.Type
}

// ExtractFromFunc extracts request/response types from a function
func (e *TypeExtractor) ExtractFromFunc(fn *ast.FuncDecl) *ExtractedTypes {
	if fn.Body == nil || e.typeInfo == nil {
		return nil
	}

	result := &ExtractedTypes{}

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}

		// Check for json.NewEncoder(w).Encode(v) - response
		if e.isJSONEncode(call) {
			if t := e.extractEncodeType(call); t != nil {
				result.ResponseTypes = append(result.ResponseTypes, t)
			}
		}

		// Check for json.Unmarshal(data, &v) - request
		if e.isJSONUnmarshal(call) {
			if t := e.extractUnmarshalType(call); t != nil {
				result.RequestTypes = append(result.RequestTypes, t)
			}
		}

		// Check for json.NewDecoder(r).Decode(&v) - request
		if e.isJSONDecode(call) {
			if t := e.extractDecodeType(call); t != nil {
				result.RequestTypes = append(result.RequestTypes, t)
			}
		}

		// Check for c.BodyParser(&v) - Fiber request
		if e.isFiberBodyParser(call) {
			if t := e.extractBodyParserType(call); t != nil {
				result.RequestTypes = append(result.RequestTypes, t)
			}
		}

		// Check for c.JSON(status, v) - Fiber response
		if e.isFiberJSON(call) {
			if t := e.extractFiberJSONType(call); t != nil {
				result.ResponseTypes = append(result.ResponseTypes, t)
			}
		}

		// Check for c.ShouldBindJSON(&v) - Gin request
		if e.isGinBindJSON(call) {
			if t := e.extractBindJSONType(call); t != nil {
				result.RequestTypes = append(result.RequestTypes, t)
			}
		}

		// Check for c.JSON(status, v) - Gin response
		if e.isGinJSON(call) {
			if t := e.extractGinJSONType(call); t != nil {
				result.ResponseTypes = append(result.ResponseTypes, t)
			}
		}

		// Check for c.Bind(&v) - Echo request
		if e.isEchoBind(call) {
			if t := e.extractEchoBindType(call); t != nil {
				result.RequestTypes = append(result.RequestTypes, t)
			}
		}

		// Check for c.JSON(status, v) - Echo response
		if e.isEchoJSON(call) {
			if t := e.extractEchoJSONType(call); t != nil {
				result.ResponseTypes = append(result.ResponseTypes, t)
			}
		}

		// Check for render.JSON or render.Render - Chi response
		if e.isChiRender(call) {
			if t := e.extractChiRenderType(call); t != nil {
				result.ResponseTypes = append(result.ResponseTypes, t)
			}
		}

		return true
	})

	return result
}

// ExtractFromFuncLit extracts types from an inline function
func (e *TypeExtractor) ExtractFromFuncLit(fn *ast.FuncLit) *ExtractedTypes {
	if fn.Body == nil || e.typeInfo == nil {
		return nil
	}

	result := &ExtractedTypes{}

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}

		if e.isJSONEncode(call) {
			if t := e.extractEncodeType(call); t != nil {
				result.ResponseTypes = append(result.ResponseTypes, t)
			}
		}

		if e.isJSONUnmarshal(call) {
			if t := e.extractUnmarshalType(call); t != nil {
				result.RequestTypes = append(result.RequestTypes, t)
			}
		}

		if e.isJSONDecode(call) {
			if t := e.extractDecodeType(call); t != nil {
				result.RequestTypes = append(result.RequestTypes, t)
			}
		}

		return true
	})

	return result
}

// isJSONEncode checks if call is json.NewEncoder(...).Encode(...)
func (e *TypeExtractor) isJSONEncode(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Encode" {
		return false
	}

	// Check if receiver is json.NewEncoder(...)
	innerCall, ok := sel.X.(*ast.CallExpr)
	if !ok {
		return false
	}

	innerSel, ok := innerCall.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	return innerSel.Sel.Name == "NewEncoder"
}

// extractEncodeType extracts the type being encoded
func (e *TypeExtractor) extractEncodeType(call *ast.CallExpr) types.Type {
	if len(call.Args) == 0 {
		return nil
	}
	return e.typeInfo.TypeOf(call.Args[0])
}

// isJSONUnmarshal checks if call is json.Unmarshal(data, &v)
func (e *TypeExtractor) isJSONUnmarshal(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	return sel.Sel.Name == "Unmarshal"
}

// extractUnmarshalType extracts the type being unmarshaled into
func (e *TypeExtractor) extractUnmarshalType(call *ast.CallExpr) types.Type {
	if len(call.Args) < 2 {
		return nil
	}

	// The second arg is usually &v, so we want the element type
	t := e.typeInfo.TypeOf(call.Args[1])
	if ptr, ok := t.(*types.Pointer); ok {
		return ptr.Elem()
	}
	return t
}

// isJSONDecode checks if call is json.NewDecoder(...).Decode(&v)
func (e *TypeExtractor) isJSONDecode(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Decode" {
		return false
	}

	innerCall, ok := sel.X.(*ast.CallExpr)
	if !ok {
		return false
	}

	innerSel, ok := innerCall.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}

	return innerSel.Sel.Name == "NewDecoder"
}

// extractDecodeType extracts the type being decoded into
func (e *TypeExtractor) extractDecodeType(call *ast.CallExpr) types.Type {
	if len(call.Args) == 0 {
		return nil
	}

	t := e.typeInfo.TypeOf(call.Args[0])
	if ptr, ok := t.(*types.Pointer); ok {
		return ptr.Elem()
	}
	return t
}

// isFiberBodyParser checks for c.BodyParser(&v)
func (e *TypeExtractor) isFiberBodyParser(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	return sel.Sel.Name == "BodyParser"
}

// extractBodyParserType extracts the type from BodyParser
func (e *TypeExtractor) extractBodyParserType(call *ast.CallExpr) types.Type {
	if len(call.Args) == 0 {
		return nil
	}

	t := e.typeInfo.TypeOf(call.Args[0])
	if ptr, ok := t.(*types.Pointer); ok {
		return ptr.Elem()
	}
	return t
}

// isFiberJSON checks for c.JSON(v) in Fiber
func (e *TypeExtractor) isFiberJSON(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	// Fiber's JSON takes just the value (status is set via Status())
	return sel.Sel.Name == "JSON" && len(call.Args) == 1
}

// extractFiberJSONType extracts the type from Fiber's JSON
func (e *TypeExtractor) extractFiberJSONType(call *ast.CallExpr) types.Type {
	if len(call.Args) == 0 {
		return nil
	}
	return e.typeInfo.TypeOf(call.Args[0])
}

// isGinBindJSON checks for c.ShouldBindJSON or c.BindJSON
func (e *TypeExtractor) isGinBindJSON(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	name := sel.Sel.Name
	return name == "ShouldBindJSON" || name == "BindJSON" || name == "ShouldBind" || name == "Bind"
}

// extractBindJSONType extracts the type from Gin's bind
func (e *TypeExtractor) extractBindJSONType(call *ast.CallExpr) types.Type {
	if len(call.Args) == 0 {
		return nil
	}

	t := e.typeInfo.TypeOf(call.Args[0])
	if ptr, ok := t.(*types.Pointer); ok {
		return ptr.Elem()
	}
	return t
}

// isGinJSON checks for c.JSON(status, v) in Gin
func (e *TypeExtractor) isGinJSON(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	// Gin's JSON takes status code and value
	return sel.Sel.Name == "JSON" && len(call.Args) == 2
}

// extractGinJSONType extracts the type from Gin's JSON
func (e *TypeExtractor) extractGinJSONType(call *ast.CallExpr) types.Type {
	if len(call.Args) < 2 {
		return nil
	}
	return e.typeInfo.TypeOf(call.Args[1])
}

// isEchoBind checks for c.Bind(&v) in Echo
func (e *TypeExtractor) isEchoBind(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	name := sel.Sel.Name
	return name == "Bind" || name == "BindJSON" || name == "BindXML"
}

// extractEchoBindType extracts the type from Echo's Bind
func (e *TypeExtractor) extractEchoBindType(call *ast.CallExpr) types.Type {
	if len(call.Args) == 0 {
		return nil
	}

	t := e.typeInfo.TypeOf(call.Args[0])
	if ptr, ok := t.(*types.Pointer); ok {
		return ptr.Elem()
	}
	return t
}

// isEchoJSON checks for c.JSON(status, v) in Echo
func (e *TypeExtractor) isEchoJSON(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	// Echo's JSON takes status code and value
	return sel.Sel.Name == "JSON" && len(call.Args) == 2
}

// extractEchoJSONType extracts the type from Echo's JSON
func (e *TypeExtractor) extractEchoJSONType(call *ast.CallExpr) types.Type {
	if len(call.Args) < 2 {
		return nil
	}
	return e.typeInfo.TypeOf(call.Args[1])
}

// isChiRender checks for render.JSON or render.Render in Chi
func (e *TypeExtractor) isChiRender(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	// Check for render.JSON(w, r, v) or render.Render(w, r, v)
	if ident, ok := sel.X.(*ast.Ident); ok {
		if ident.Name == "render" {
			return sel.Sel.Name == "JSON" || sel.Sel.Name == "Render"
		}
	}
	return false
}

// extractChiRenderType extracts the type from Chi's render
func (e *TypeExtractor) extractChiRenderType(call *ast.CallExpr) types.Type {
	// render.JSON(w, r, v) - third arg is the value
	if len(call.Args) < 3 {
		return nil
	}
	return e.typeInfo.TypeOf(call.Args[2])
}

// TypeToSchemaInfo converts a types.Type to schema information
func TypeToSchemaInfo(t types.Type) (typeName, pkgPath string) {
	switch typ := t.(type) {
	case *types.Named:
		typeName = typ.Obj().Name()
		if typ.Obj().Pkg() != nil {
			pkgPath = typ.Obj().Pkg().Path()
		}
	case *types.Pointer:
		return TypeToSchemaInfo(typ.Elem())
	case *types.Slice:
		elemName, elemPkg := TypeToSchemaInfo(typ.Elem())
		return "[]" + elemName, elemPkg
	case *types.Map:
		return "map", ""
	case *types.Basic:
		return typ.Name(), ""
	case *types.Struct:
		return "struct", ""
	}
	return "", ""
}

// IsExportedType checks if a type should be exported to schema
func IsExportedType(t types.Type) bool {
	switch typ := t.(type) {
	case *types.Named:
		return typ.Obj().Exported()
	case *types.Pointer:
		return IsExportedType(typ.Elem())
	case *types.Slice:
		return IsExportedType(typ.Elem())
	case *types.Struct:
		return true // Anonymous structs are included inline
	case *types.Basic:
		return false // Basic types don't need schemas
	case *types.Map:
		return true
	}
	return false
}

// GetTypeName returns a display name for a type
func GetTypeName(t types.Type) string {
	switch typ := t.(type) {
	case *types.Named:
		return typ.Obj().Name()
	case *types.Pointer:
		return GetTypeName(typ.Elem())
	case *types.Slice:
		return "[]" + GetTypeName(typ.Elem())
	case *types.Map:
		return "map[" + GetTypeName(typ.Key()) + "]" + GetTypeName(typ.Elem())
	case *types.Basic:
		return typ.Name()
	case *types.Struct:
		return "object"
	case *types.Interface:
		if typ.Empty() {
			return "any"
		}
		return "object"
	}
	return "unknown"
}

// CollectTypesFromPackage collects all exported struct types from a package
func CollectTypesFromPackage(pkg *packages.Package) map[string]types.Type {
	result := make(map[string]types.Type)

	if pkg.TypesInfo == nil {
		return result
	}

	for ident, obj := range pkg.TypesInfo.Defs {
		if obj == nil {
			continue
		}

		typeName, ok := obj.(*types.TypeName)
		if !ok {
			continue
		}

		// Only exported types
		if !typeName.Exported() {
			continue
		}

		// Skip aliases and type parameters
		if typeName.IsAlias() {
			continue
		}

		// Only struct types (or types wrapping structs)
		underlying := typeName.Type().Underlying()
		if _, isStruct := underlying.(*types.Struct); isStruct {
			result[ident.Name] = typeName.Type()
		}
	}

	return result
}

// FindTypeByName finds a type by name in a package
func FindTypeByName(pkg *packages.Package, name string) types.Type {
	if pkg.TypesInfo == nil {
		return nil
	}

	for ident, obj := range pkg.TypesInfo.Defs {
		if obj == nil {
			continue
		}

		typeName, ok := obj.(*types.TypeName)
		if !ok {
			continue
		}

		if ident.Name == name {
			return typeName.Type()
		}
	}

	return nil
}

// TypeNameFromExpr extracts a type name from an AST expression
func TypeNameFromExpr(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.StarExpr:
		return TypeNameFromExpr(e.X)
	case *ast.ArrayType:
		return "[]" + TypeNameFromExpr(e.Elt)
	case *ast.MapType:
		return "map[" + TypeNameFromExpr(e.Key) + "]" + TypeNameFromExpr(e.Value)
	}
	return ""
}

// ExtractMapLiteralFields extracts field names from a map literal like map[string]any{"key": value}
func ExtractMapLiteralFields(lit *ast.CompositeLit) []string {
	var fields []string

	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			continue
		}

		// Extract key if it's a string literal
		if key, ok := kv.Key.(*ast.BasicLit); ok {
			fields = append(fields, strings.Trim(key.Value, `"`))
		}
	}

	return fields
}
