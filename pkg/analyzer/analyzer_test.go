package analyzer

import (
	"testing"
)

func TestGoTypeToJSONType(t *testing.T) {
	tests := []struct {
		goType   string
		wantJSON string
	}{
		{"int", "integer"},
		{"int64", "integer"},
		{"float64", "number"},
		{"bool", "boolean"},
		{"string", "string"},
		{"[]string", "array"},
		{"MyStruct", "object"},
	}

	for _, tt := range tests {
		t.Run(tt.goType, func(t *testing.T) {
			got := goTypeToJSONType(tt.goType)
			if got != tt.wantJSON {
				t.Errorf("goTypeToJSONType(%q) = %q, want %q", tt.goType, got, tt.wantJSON)
			}
		})
	}
}

func TestTypeToString(t *testing.T) {
	// This test verifies the typeToString function handles nil gracefully
	result := typeToString(nil)
	if result != "" {
		t.Errorf("typeToString(nil) = %q, want empty string", result)
	}
}

func TestParseRouterAnnotation(t *testing.T) {
	tests := []struct {
		input      string
		wantMethod string
		wantPath   string
	}{
		{"/users [get]", "GET", "/users"},
		{"/users/{id} [delete]", "DELETE", "/users/{id}"},
		{"/api/v1/items [post]", "POST", "/api/v1/items"},
		{"/health [head]", "HEAD", "/health"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			method, path := parseRouterAnnotation(tt.input)
			if method != tt.wantMethod {
				t.Errorf("parseRouterAnnotation(%q) method = %q, want %q", tt.input, method, tt.wantMethod)
			}
			if path != tt.wantPath {
				t.Errorf("parseRouterAnnotation(%q) path = %q, want %q", tt.input, path, tt.wantPath)
			}
		})
	}
}

func TestParseParamAnnotation(t *testing.T) {
	tests := []struct {
		input    string
		wantName string
		wantIn   string
		wantReq  bool
	}{
		{`id path string true "User ID"`, "id", "path", true},
		{`limit query int false "Page limit"`, "limit", "query", false},
		{`Authorization header string true "Bearer token"`, "Authorization", "header", true},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			param := parseParamAnnotation(tt.input)
			if param == nil {
				t.Fatal("parseParamAnnotation returned nil")
			}
			if param.Name != tt.wantName {
				t.Errorf("Name = %q, want %q", param.Name, tt.wantName)
			}
			if param.In != tt.wantIn {
				t.Errorf("In = %q, want %q", param.In, tt.wantIn)
			}
			if param.Required != tt.wantReq {
				t.Errorf("Required = %v, want %v", param.Required, tt.wantReq)
			}
		})
	}
}

func TestParseResponseAnnotation(t *testing.T) {
	tests := []struct {
		input      string
		wantStatus int
		wantDesc   string
	}{
		{`200 {object} Response "Success"`, 200, "Success"},
		{`201 {object} User "Created"`, 201, "Created"},
		{`404 {object} Error "Not found"`, 404, "Not found"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			status, resp := parseResponseAnnotation(tt.input)
			if status != tt.wantStatus {
				t.Errorf("status = %d, want %d", status, tt.wantStatus)
			}
			if resp.Description != tt.wantDesc {
				t.Errorf("description = %q, want %q", resp.Description, tt.wantDesc)
			}
		})
	}
}
