package spec

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// ValidationError represents a spec validation error
type ValidationError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

func (e ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Path, e.Message)
}

// ValidationResult contains validation results
type ValidationResult struct {
	Valid    bool              `json:"valid"`
	Errors   []ValidationError `json:"errors,omitempty"`
	Warnings []ValidationError `json:"warnings,omitempty"`
}

// Validator validates OpenAPI specifications
type Validator struct {
	spec   *OpenAPI
	errors []ValidationError
	warns  []ValidationError
}

// NewValidator creates a new validator
func NewValidator() *Validator {
	return &Validator{}
}

// ValidateFile validates an OpenAPI spec file
func (v *Validator) ValidateFile(path string) (*ValidationResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	ext := strings.ToLower(filepath.Ext(path))
	var spec OpenAPI

	switch ext {
	case ".json":
		if err := json.Unmarshal(data, &spec); err != nil {
			return nil, fmt.Errorf("failed to parse JSON: %w", err)
		}
	case ".yaml", ".yml":
		if err := yaml.Unmarshal(data, &spec); err != nil {
			return nil, fmt.Errorf("failed to parse YAML: %w", err)
		}
	default:
		return nil, errors.New("unsupported file format (use .json, .yaml, or .yml)")
	}

	return v.Validate(&spec), nil
}

// Validate validates an OpenAPI document
func (v *Validator) Validate(spec *OpenAPI) *ValidationResult {
	v.spec = spec
	v.errors = nil
	v.warns = nil

	v.validateOpenAPIVersion()
	v.validateInfo()
	v.validateServers()
	v.validatePaths()
	v.validateComponents()
	v.validateTags()

	return &ValidationResult{
		Valid:    len(v.errors) == 0,
		Errors:   v.errors,
		Warnings: v.warns,
	}
}

// addError adds a validation error
func (v *Validator) addError(path, message string) {
	v.errors = append(v.errors, ValidationError{Path: path, Message: message})
}

// addWarning adds a validation warning
func (v *Validator) addWarning(path, message string) {
	v.warns = append(v.warns, ValidationError{Path: path, Message: message})
}

// validateOpenAPIVersion checks the OpenAPI version
func (v *Validator) validateOpenAPIVersion() {
	if v.spec.OpenAPI == "" {
		v.addError("openapi", "openapi version is required")
		return
	}

	if !strings.HasPrefix(v.spec.OpenAPI, "3.") {
		v.addError("openapi", "only OpenAPI 3.x is supported")
	}
}

// validateInfo checks the Info section
func (v *Validator) validateInfo() {
	if v.spec.Info.Title == "" {
		v.addError("info.title", "title is required")
	}

	if v.spec.Info.Version == "" {
		v.addError("info.version", "version is required")
	}

	if v.spec.Info.Contact != nil {
		if v.spec.Info.Contact.Email != "" && !isValidEmail(v.spec.Info.Contact.Email) {
			v.addWarning("info.contact.email", "email format appears invalid")
		}
	}
}

// validateServers checks the Servers section
func (v *Validator) validateServers() {
	for i, server := range v.spec.Servers {
		path := fmt.Sprintf("servers[%d]", i)
		if server.URL == "" {
			v.addError(path+".url", "url is required")
		}
	}
}

// validatePaths checks the Paths section
func (v *Validator) validatePaths() {
	if len(v.spec.Paths) == 0 {
		v.addWarning("paths", "no paths defined")
		return
	}

	operationIDs := make(map[string]string)

	for path, item := range v.spec.Paths {
		pathPrefix := fmt.Sprintf("paths[%s]", path)

		// Validate path format
		if !strings.HasPrefix(path, "/") {
			v.addError(pathPrefix, "path must start with /")
		}

		// Validate operations
		operations := map[string]*Operation{
			"get":     item.Get,
			"post":    item.Post,
			"put":     item.Put,
			"delete":  item.Delete,
			"patch":   item.Patch,
			"head":    item.Head,
			"options": item.Options,
		}

		for method, op := range operations {
			if op == nil {
				continue
			}
			v.validateOperation(pathPrefix+"."+method, op, path, operationIDs)
		}
	}
}

// validateOperation checks an operation
func (v *Validator) validateOperation(path string, op *Operation, urlPath string, operationIDs map[string]string) {
	// Check for duplicate operationId
	if op.OperationID != "" {
		if existing, ok := operationIDs[op.OperationID]; ok {
			v.addError(path+".operationId",
				fmt.Sprintf("duplicate operationId %q (also at %s)", op.OperationID, existing))
		}
		operationIDs[op.OperationID] = path
	}

	// Validate responses
	if len(op.Responses) == 0 {
		v.addError(path+".responses", "at least one response is required")
	}

	for code, resp := range op.Responses {
		responsePath := fmt.Sprintf("%s.responses[%s]", path, code)
		if resp.Description == "" {
			v.addError(responsePath+".description", "description is required")
		}
	}

	// Validate parameters
	for i, param := range op.Parameters {
		paramPath := fmt.Sprintf("%s.parameters[%d]", path, i)
		v.validateParameter(paramPath, param, urlPath)
	}

	// Validate request body
	if op.RequestBody != nil {
		v.validateRequestBody(path+".requestBody", op.RequestBody)
	}

	// Validate security references
	for i, sec := range op.Security {
		secPath := fmt.Sprintf("%s.security[%d]", path, i)
		for name := range sec {
			if v.spec.Components == nil || v.spec.Components.SecuritySchemes == nil {
				v.addError(secPath, fmt.Sprintf("security scheme %q not defined", name))
				continue
			}
			if _, ok := v.spec.Components.SecuritySchemes[name]; !ok {
				v.addError(secPath, fmt.Sprintf("security scheme %q not defined", name))
			}
		}
	}
}

// validateParameter checks a parameter
func (v *Validator) validateParameter(path string, param Parameter, urlPath string) {
	if param.Name == "" {
		v.addError(path+".name", "name is required")
	}

	validIn := map[string]bool{"query": true, "header": true, "path": true, "cookie": true}
	if !validIn[param.In] {
		v.addError(path+".in", fmt.Sprintf("invalid location %q (must be query, header, path, or cookie)", param.In))
	}

	// Path parameters must be required
	if param.In == "path" && !param.Required {
		v.addError(path+".required", "path parameters must be required")
	}

	// Check path parameter exists in URL
	if param.In == "path" {
		expected := "{" + param.Name + "}"
		if !strings.Contains(urlPath, expected) {
			v.addWarning(path, fmt.Sprintf("path parameter %q not found in path %q", param.Name, urlPath))
		}
	}
}

// validateRequestBody checks a request body
func (v *Validator) validateRequestBody(path string, body *RequestBody) {
	if len(body.Content) == 0 {
		v.addError(path+".content", "at least one media type is required")
	}
}

// validateComponents checks the Components section
func (v *Validator) validateComponents() {
	if v.spec.Components == nil {
		return
	}

	// Validate schema references
	for name, schema := range v.spec.Components.Schemas {
		path := fmt.Sprintf("components.schemas[%s]", name)
		v.validateSchema(path, schema)
	}
}

// validateSchema checks a schema
func (v *Validator) validateSchema(path string, schema *Schema) {
	if schema == nil {
		return
	}

	// Check $ref
	if schema.Ref != "" {
		refName := strings.TrimPrefix(schema.Ref, "#/components/schemas/")
		if v.spec.Components == nil || v.spec.Components.Schemas == nil {
			v.addError(path+".$ref", fmt.Sprintf("referenced schema %q not found", refName))
		} else if _, ok := v.spec.Components.Schemas[refName]; !ok {
			v.addError(path+".$ref", fmt.Sprintf("referenced schema %q not found", refName))
		}
		return
	}

	// Validate array items
	if schema.Type == "array" && schema.Items == nil {
		v.addError(path+".items", "items is required for array type")
	}

	// Validate nested schemas
	if schema.Items != nil {
		v.validateSchema(path+".items", schema.Items)
	}

	for name, prop := range schema.Properties {
		v.validateSchema(fmt.Sprintf("%s.properties[%s]", path, name), prop)
	}

	for i, s := range schema.AllOf {
		v.validateSchema(fmt.Sprintf("%s.allOf[%d]", path, i), s)
	}

	for i, s := range schema.OneOf {
		v.validateSchema(fmt.Sprintf("%s.oneOf[%d]", path, i), s)
	}

	for i, s := range schema.AnyOf {
		v.validateSchema(fmt.Sprintf("%s.anyOf[%d]", path, i), s)
	}
}

// validateTags checks tag references
func (v *Validator) validateTags() {
	definedTags := make(map[string]bool)
	for _, tag := range v.spec.Tags {
		definedTags[tag.Name] = true
	}

	usedTags := make(map[string]bool)
	for _, item := range v.spec.Paths {
		operations := []*Operation{item.Get, item.Post, item.Put, item.Delete, item.Patch, item.Head, item.Options}
		for _, op := range operations {
			if op == nil {
				continue
			}
			for _, tag := range op.Tags {
				usedTags[tag] = true
			}
		}
	}

	// Warn about undefined tags used in operations
	for tag := range usedTags {
		if !definedTags[tag] {
			v.addWarning("tags", fmt.Sprintf("tag %q used in operations but not defined in tags section", tag))
		}
	}

	// Warn about unused defined tags
	for tag := range definedTags {
		if !usedTags[tag] {
			v.addWarning("tags", fmt.Sprintf("tag %q defined but not used in any operation", tag))
		}
	}
}

// isValidEmail performs basic email validation
func isValidEmail(email string) bool {
	at := strings.Index(email, "@")
	if at < 1 {
		return false
	}
	dot := strings.LastIndex(email, ".")
	return dot > at+1 && dot < len(email)-1
}
