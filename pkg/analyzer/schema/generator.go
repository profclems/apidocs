package schema

import (
	"go/ast"
	"go/types"
	"reflect"
	"strconv"
	"strings"

	"github.com/bitnob/gospec/pkg/analyzer"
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

	if schema != nil && schema.Type == "object" {
		// Store named types as components
		g.schemas[typeName] = schema
		return &analyzer.Schema{Ref: "#/components/schemas/" + typeName}
	}

	return schema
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
