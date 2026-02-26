package schema

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"reflect"
	"strconv"
	"strings"

	"github.com/bitnob/apidocs/pkg/analyzer"
	"golang.org/x/tools/go/packages"
)

// Generator converts Go types to OpenAPI schemas
type Generator struct {
	pkg     *packages.Package
	schemas map[string]*analyzer.Schema
	seen    map[string]bool // Prevent infinite recursion
}

// NewGenerator creates a new schema generator
func NewGenerator(pkg *packages.Package) *Generator {
	return &Generator{
		pkg:     pkg,
		schemas: make(map[string]*analyzer.Schema),
		seen:    make(map[string]bool),
	}
}

// Generate creates schemas from all types used in endpoints
func (g *Generator) Generate(endpoints []analyzer.Endpoint) map[string]*analyzer.Schema {
	// Collect all type references from endpoints
	for _, ep := range endpoints {
		if ep.RequestBody != nil {
			for _, mt := range ep.RequestBody.Content {
				if mt.Schema != nil && mt.Schema.GoType != "" {
					g.generateFromTypeName(mt.Schema.GoType, mt.Schema.GoPackage)
				}
			}
		}

		for _, resp := range ep.Responses {
			for _, mt := range resp.Content {
				if mt.Schema != nil && mt.Schema.GoType != "" {
					g.generateFromTypeName(mt.Schema.GoType, mt.Schema.GoPackage)
				}
			}
		}
	}

	return g.schemas
}

// GenerateFromType creates a schema from a Go type
func (g *Generator) GenerateFromType(t types.Type) *analyzer.Schema {
	return g.typeToSchema(t, "")
}

// generateFromTypeName generates schema from a type name
func (g *Generator) generateFromTypeName(typeName, pkgPath string) *analyzer.Schema {
	key := pkgPath + "." + typeName
	if g.seen[key] {
		return &analyzer.Schema{Ref: "#/components/schemas/" + typeName}
	}
	g.seen[key] = true

	// Find the type in the package
	if g.pkg.TypesInfo == nil {
		return nil
	}

	for ident, obj := range g.pkg.TypesInfo.Defs {
		if obj == nil {
			continue
		}

		typeName, ok := obj.(*types.TypeName)
		if !ok || typeName.Name() != typeName.Name() {
			continue
		}

		if ident.Name == typeName.Name() {
			schema := g.typeToSchema(typeName.Type(), typeName.Name())
			if schema != nil {
				g.schemas[typeName.Name()] = schema
			}
			return schema
		}
	}

	return nil
}

// typeToSchema converts a Go type to an OpenAPI schema
func (g *Generator) typeToSchema(t types.Type, name string) *analyzer.Schema {
	switch typ := t.(type) {
	case *types.Basic:
		return g.basicToSchema(typ)

	case *types.Named:
		return g.namedToSchema(typ, name)

	case *types.Pointer:
		schema := g.typeToSchema(typ.Elem(), name)
		if schema != nil {
			schema.Nullable = true
		}
		return schema

	case *types.Slice:
		return g.sliceToSchema(typ)

	case *types.Array:
		return g.arrayToSchema(typ)

	case *types.Map:
		return g.mapToSchema(typ)

	case *types.Struct:
		return g.structToSchema(typ, name)

	case *types.Interface:
		// Interface becomes any object
		return &analyzer.Schema{Type: "object"}

	default:
		return &analyzer.Schema{Type: "object"}
	}
}

// basicToSchema converts basic Go types
func (g *Generator) basicToSchema(t *types.Basic) *analyzer.Schema {
	schema := &analyzer.Schema{}

	switch t.Kind() {
	case types.Bool:
		schema.Type = "boolean"

	case types.Int, types.Int8, types.Int16, types.Int32,
		types.Uint, types.Uint8, types.Uint16, types.Uint32:
		schema.Type = "integer"
		schema.Format = "int32"

	case types.Int64, types.Uint64:
		schema.Type = "integer"
		schema.Format = "int64"

	case types.Float32:
		schema.Type = "number"
		schema.Format = "float"

	case types.Float64:
		schema.Type = "number"
		schema.Format = "double"

	case types.String:
		schema.Type = "string"

	default:
		schema.Type = "string"
	}

	return schema
}

// namedToSchema handles named types
func (g *Generator) namedToSchema(t *types.Named, name string) *analyzer.Schema {
	typeName := t.Obj().Name()
	pkgPath := ""
	if t.Obj().Pkg() != nil {
		pkgPath = t.Obj().Pkg().Path()
	}

	// Handle well-known types
	switch pkgPath + "." + typeName {
	case "time.Time":
		return &analyzer.Schema{Type: "string", Format: "date-time"}
	case "time.Duration":
		return &analyzer.Schema{Type: "string", Format: "duration"}
	case "github.com/google/uuid.UUID":
		return &analyzer.Schema{Type: "string", Format: "uuid"}
	case "encoding/json.RawMessage":
		return &analyzer.Schema{Type: "object"}
	}

	// Check if we've already processed this type
	if _, ok := g.schemas[typeName]; ok {
		return &analyzer.Schema{Ref: "#/components/schemas/" + typeName}
	}

	// Process the underlying type
	underlying := t.Underlying()
	schema := g.typeToSchema(underlying, typeName)

	// For basic type aliases (string, int, etc.), check for const enum values
	if schema != nil && (schema.Type == "string" || schema.Type == "integer" || schema.Type == "number") {
		enumValues := g.extractConstEnumValues(t)
		if len(enumValues) > 0 {
			schema.Enum = enumValues
			schema.Title = typeName
		}
	}

	if schema != nil && schema.Type == "object" {
		// Store named types as components
		g.schemas[typeName] = schema
		return &analyzer.Schema{Ref: "#/components/schemas/" + typeName}
	}

	return schema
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
func (g *Generator) extractConstEnumValues(t *types.Named) []any {
	if g.pkg == nil {
		return nil
	}

	typeName := t.Obj().Name()
	var values []any

	// Scan all files in the package for const declarations
	for _, file := range g.pkg.Syntax {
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
								if val := g.extractConstValue(valueSpec.Values[i]); val != nil {
									values = append(values, val)
								}
							}
						}
					}
				} else {
					// No explicit type - check if the const's type matches via type info
					for i, name := range valueSpec.Names {
						if name.Name == "_" {
							continue
						}
						if obj := g.pkg.TypesInfo.Defs[name]; obj != nil {
							if constObj, ok := obj.(*types.Const); ok {
								if named, ok := constObj.Type().(*types.Named); ok {
									if named.Obj().Name() == typeName {
										if i < len(valueSpec.Values) {
											if val := g.extractConstValue(valueSpec.Values[i]); val != nil {
												values = append(values, val)
											}
										} else {
											// iota-style: get value from type info
											if val := g.extractConstValueFromType(constObj); val != nil {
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
func (g *Generator) extractConstValue(expr ast.Expr) any {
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
			if i, err := strconv.ParseInt(v.Value, 0, 64); err == nil {
				return i
			}
		}
		// Float literal
		if v.Kind == token.FLOAT {
			if f, err := strconv.ParseFloat(v.Value, 64); err == nil {
				return f
			}
		}
	case *ast.Ident:
		// Could be iota or another const - use type info
		if obj := g.pkg.TypesInfo.Uses[v]; obj != nil {
			if constObj, ok := obj.(*types.Const); ok {
				return g.extractConstValueFromType(constObj)
			}
		}
	case *ast.BinaryExpr:
		// For iota expressions like `iota + 1`, get evaluated value from type info
		if tv, ok := g.pkg.TypesInfo.Types[expr]; ok {
			if tv.Value != nil {
				return constValueToAny(tv.Value)
			}
		}
	}
	return nil
}

// extractConstValueFromType gets the const value from type info
func (g *Generator) extractConstValueFromType(c *types.Const) any {
	if c.Val() == nil {
		return nil
	}
	return constValueToAny(c.Val())
}

// constValueToAny converts a constant.Value to any
func constValueToAny(v constant.Value) any {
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

// sliceToSchema handles slice types
func (g *Generator) sliceToSchema(t *types.Slice) *analyzer.Schema {
	// Special case for []byte
	if basic, ok := t.Elem().(*types.Basic); ok && basic.Kind() == types.Byte {
		return &analyzer.Schema{Type: "string", Format: "byte"}
	}

	items := g.typeToSchema(t.Elem(), "")
	return &analyzer.Schema{
		Type:  "array",
		Items: items,
	}
}

// arrayToSchema handles array types
func (g *Generator) arrayToSchema(t *types.Array) *analyzer.Schema {
	items := g.typeToSchema(t.Elem(), "")
	length := int(t.Len())
	return &analyzer.Schema{
		Type:     "array",
		Items:    items,
		MinItems: &length,
		MaxItems: &length,
	}
}

// mapToSchema handles map types
func (g *Generator) mapToSchema(t *types.Map) *analyzer.Schema {
	// OpenAPI represents maps as objects with additionalProperties
	valueSchema := g.typeToSchema(t.Elem(), "")
	return &analyzer.Schema{
		Type:                 "object",
		AdditionalProperties: valueSchema,
	}
}

// structToSchema handles struct types
func (g *Generator) structToSchema(t *types.Struct, name string) *analyzer.Schema {
	schema := &analyzer.Schema{
		Type:       "object",
		Title:      name,
		Properties: make(map[string]*analyzer.Schema),
	}

	for i := range t.NumFields() {
		field := t.Field(i)
		tag := t.Tag(i)

		// Skip unexported fields
		if !field.Exported() {
			continue
		}

		// Parse struct tag
		jsonName, jsonOpts := parseJSONTag(tag)
		if jsonName == "-" {
			continue
		}
		if jsonName == "" {
			jsonName = field.Name()
		}

		// Generate field schema
		fieldSchema := g.typeToSchema(field.Type(), "")
		if fieldSchema == nil {
			continue
		}

		// Apply tag modifiers
		applyTagModifiers(fieldSchema, tag)

		// Check for omitempty -> nullable
		if strings.Contains(jsonOpts, "omitempty") {
			fieldSchema.Nullable = true
		} else {
			// Non-omitempty fields are required
			schema.Required = append(schema.Required, jsonName)
		}

		schema.Properties[jsonName] = fieldSchema
	}

	return schema
}

// parseJSONTag extracts the JSON field name and options from a struct tag
func parseJSONTag(tag string) (name string, opts string) {
	jsonTag := reflect.StructTag(tag).Get("json")
	if jsonTag == "" {
		return "", ""
	}

	parts := strings.SplitN(jsonTag, ",", 2)
	name = parts[0]
	if len(parts) > 1 {
		opts = parts[1]
	}
	return name, opts
}

// applyTagModifiers applies validation and other tags to schema
func applyTagModifiers(schema *analyzer.Schema, tag string) {
	st := reflect.StructTag(tag)

	// Parse validate tag
	validateTag := st.Get("validate")
	if validateTag != "" {
		parseValidateTag(schema, validateTag)
	}

	// Parse binding tag (gin-style)
	bindingTag := st.Get("binding")
	if bindingTag != "" {
		parseValidateTag(schema, bindingTag)
	}

	// Parse example tag
	if example := st.Get("example"); example != "" {
		schema.Example = example
	}

	// Parse description from doc tag
	if desc := st.Get("doc"); desc != "" {
		schema.Description = desc
	}

	// Parse enum tag
	if enum := st.Get("enum"); enum != "" {
		values := strings.Split(enum, ",")
		schema.Enum = make([]any, len(values))
		for i, v := range values {
			schema.Enum[i] = strings.TrimSpace(v)
		}
	}
}

// parseValidateTag parses validator library tags
func parseValidateTag(schema *analyzer.Schema, tag string) {
	rules := strings.Split(tag, ",")

	for _, rule := range rules {
		parts := strings.SplitN(rule, "=", 2)
		name := parts[0]
		value := ""
		if len(parts) > 1 {
			value = parts[1]
		}

		switch name {
		case "required":
			// Handled at struct level

		case "min":
			if schema.Type == "string" {
				if v, err := strconv.Atoi(value); err == nil {
					schema.MinLength = &v
				}
			} else if schema.Type == "integer" || schema.Type == "number" {
				if v, err := strconv.ParseFloat(value, 64); err == nil {
					schema.Minimum = &v
				}
			} else if schema.Type == "array" {
				if v, err := strconv.Atoi(value); err == nil {
					schema.MinItems = &v
				}
			}

		case "max":
			if schema.Type == "string" {
				if v, err := strconv.Atoi(value); err == nil {
					schema.MaxLength = &v
				}
			} else if schema.Type == "integer" || schema.Type == "number" {
				if v, err := strconv.ParseFloat(value, 64); err == nil {
					schema.Maximum = &v
				}
			} else if schema.Type == "array" {
				if v, err := strconv.Atoi(value); err == nil {
					schema.MaxItems = &v
				}
			}

		case "gte":
			if v, err := strconv.ParseFloat(value, 64); err == nil {
				schema.Minimum = &v
			}

		case "lte":
			if v, err := strconv.ParseFloat(value, 64); err == nil {
				schema.Maximum = &v
			}

		case "email":
			schema.Format = "email"

		case "url", "uri":
			schema.Format = "uri"

		case "uuid":
			schema.Format = "uuid"

		case "datetime":
			schema.Format = "date-time"

		case "oneof":
			values := strings.Fields(value)
			schema.Enum = make([]any, len(values))
			for i, v := range values {
				schema.Enum[i] = v
			}
		}
	}
}

// GenerateFromAST generates schema from an AST type spec
func (g *Generator) GenerateFromAST(spec *ast.TypeSpec) *analyzer.Schema {
	if g.pkg.TypesInfo == nil {
		return nil
	}

	obj := g.pkg.TypesInfo.Defs[spec.Name]
	if obj == nil {
		return nil
	}

	return g.typeToSchema(obj.Type(), spec.Name.Name)
}
