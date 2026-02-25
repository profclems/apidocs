package spec

import (
	"testing"
)

func TestValidatorBasic(t *testing.T) {
	v := NewValidator()

	// Valid spec
	spec := &OpenAPI{
		OpenAPI: "3.1.0",
		Info: Info{
			Title:   "Test API",
			Version: "1.0.0",
		},
		Paths: map[string]PathItem{
			"/users": {
				Get: &Operation{
					Summary: "List users",
					Responses: map[string]Response{
						"200": {Description: "OK"},
					},
				},
			},
		},
	}

	result := v.Validate(spec)
	if !result.Valid {
		t.Errorf("expected valid spec, got errors: %v", result.Errors)
	}
}

func TestValidatorMissingRequired(t *testing.T) {
	v := NewValidator()

	// Missing openapi version
	spec := &OpenAPI{
		Info: Info{
			Title:   "Test API",
			Version: "1.0.0",
		},
		Paths: make(map[string]PathItem),
	}

	result := v.Validate(spec)
	if result.Valid {
		t.Error("expected invalid spec due to missing openapi version")
	}

	// Check for specific error
	found := false
	for _, err := range result.Errors {
		if err.Path == "openapi" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected error for missing openapi field")
	}
}

func TestValidatorInvalidPath(t *testing.T) {
	v := NewValidator()

	spec := &OpenAPI{
		OpenAPI: "3.1.0",
		Info: Info{
			Title:   "Test API",
			Version: "1.0.0",
		},
		Paths: map[string]PathItem{
			"users": { // Missing leading /
				Get: &Operation{
					Responses: map[string]Response{
						"200": {Description: "OK"},
					},
				},
			},
		},
	}

	result := v.Validate(spec)
	if result.Valid {
		t.Error("expected invalid spec due to path not starting with /")
	}
}

func TestValidatorDuplicateOperationID(t *testing.T) {
	v := NewValidator()

	spec := &OpenAPI{
		OpenAPI: "3.1.0",
		Info: Info{
			Title:   "Test API",
			Version: "1.0.0",
		},
		Paths: map[string]PathItem{
			"/users": {
				Get: &Operation{
					OperationID: "listUsers",
					Responses: map[string]Response{
						"200": {Description: "OK"},
					},
				},
			},
			"/people": {
				Get: &Operation{
					OperationID: "listUsers", // Duplicate!
					Responses: map[string]Response{
						"200": {Description: "OK"},
					},
				},
			},
		},
	}

	result := v.Validate(spec)
	if result.Valid {
		t.Error("expected invalid spec due to duplicate operationId")
	}
}

func TestValidatorPathParameterRequired(t *testing.T) {
	v := NewValidator()

	spec := &OpenAPI{
		OpenAPI: "3.1.0",
		Info: Info{
			Title:   "Test API",
			Version: "1.0.0",
		},
		Paths: map[string]PathItem{
			"/users/{id}": {
				Get: &Operation{
					Parameters: []Parameter{
						{
							Name:     "id",
							In:       "path",
							Required: false, // Should be true for path params
						},
					},
					Responses: map[string]Response{
						"200": {Description: "OK"},
					},
				},
			},
		},
	}

	result := v.Validate(spec)
	if result.Valid {
		t.Error("expected invalid spec due to non-required path parameter")
	}
}

func TestValidatorMissingResponse(t *testing.T) {
	v := NewValidator()

	spec := &OpenAPI{
		OpenAPI: "3.1.0",
		Info: Info{
			Title:   "Test API",
			Version: "1.0.0",
		},
		Paths: map[string]PathItem{
			"/users": {
				Get: &Operation{
					Summary:   "List users",
					Responses: map[string]Response{}, // Empty!
				},
			},
		},
	}

	result := v.Validate(spec)
	if result.Valid {
		t.Error("expected invalid spec due to missing responses")
	}
}

func TestIsValidEmail(t *testing.T) {
	tests := []struct {
		email string
		valid bool
	}{
		{"test@example.com", true},
		{"user.name@domain.org", true},
		{"invalid", false},
		{"@missing.com", false},
		{"missing@", false},
		{"no@dot", false},
	}

	for _, tt := range tests {
		t.Run(tt.email, func(t *testing.T) {
			got := isValidEmail(tt.email)
			if got != tt.valid {
				t.Errorf("isValidEmail(%q) = %v, want %v", tt.email, got, tt.valid)
			}
		})
	}
}
