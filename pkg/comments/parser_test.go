package comments

import (
	"testing"
)

func TestParser_ParseReturnPatterns(t *testing.T) {
	parser := NewParser()

	tests := []struct {
		name     string
		input    []string
		expected []ParsedResponse
	}{
		{
			name:  "Returns 200 on success",
			input: []string{"Returns 200 on success"},
			expected: []ParsedResponse{
				{Status: 200, Description: "Success"},
			},
		},
		{
			name:  "Returns 400 if validation fails",
			input: []string{"Returns 400 if validation fails"},
			expected: []ParsedResponse{
				{Status: 400, Description: "Validation fails"},
			},
		},
		{
			name:  "Returns 201 when created",
			input: []string{"Returns 201 when created"},
			expected: []ParsedResponse{
				{Status: 201, Description: "Created"},
			},
		},
		{
			name:  "Multiple responses",
			input: []string{"Returns 200 on success", "Returns 404 if not found"},
			expected: []ParsedResponse{
				{Status: 200, Description: "Success"},
				{Status: 404, Description: "Not found"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.Parse(tt.input)

			if len(result.Responses) != len(tt.expected) {
				t.Errorf("expected %d responses, got %d", len(tt.expected), len(result.Responses))
				return
			}

			for i, exp := range tt.expected {
				if result.Responses[i].Status != exp.Status {
					t.Errorf("response %d: expected status %d, got %d", i, exp.Status, result.Responses[i].Status)
				}
			}
		})
	}
}

func TestParser_ParseSecurityPatterns(t *testing.T) {
	parser := NewParser()

	tests := []struct {
		name     string
		input    []string
		expected []string
	}{
		{
			name:     "Requires authentication",
			input:    []string{"Requires authentication"},
			expected: []string{"authentication"},
		},
		{
			name:     "Requires bearer auth",
			input:    []string{"Requires bearer auth"},
			expected: []string{"bearer"},
		},
		{
			name:     "Protected",
			input:    []string{"Protected"},
			expected: []string{"bearerAuth"},
		},
		{
			name:     "Authenticated by API key",
			input:    []string{"Authenticated by API"},
			expected: []string{"API"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.Parse(tt.input)

			if len(result.Security) != len(tt.expected) {
				t.Errorf("expected %d security requirements, got %d", len(tt.expected), len(result.Security))
				return
			}

			for i, exp := range tt.expected {
				if result.Security[i] != exp {
					t.Errorf("security %d: expected %q, got %q", i, exp, result.Security[i])
				}
			}
		})
	}
}

func TestParser_ParseYAMLFrontmatter(t *testing.T) {
	parser := NewParser()

	input := []string{
		"---",
		"summary: Create a new user",
		"tags: [users, admin]",
		"deprecated: true",
		"---",
		"Creates a new user in the system.",
	}

	result := parser.Parse(input)

	if result.Summary != "Create a new user" {
		t.Errorf("expected summary %q, got %q", "Create a new user", result.Summary)
	}

	if len(result.Tags) != 2 {
		t.Errorf("expected 2 tags, got %d", len(result.Tags))
	}

	if !result.Deprecated {
		t.Error("expected deprecated to be true")
	}

	if result.Description != "Creates a new user in the system." {
		t.Errorf("expected description %q, got %q", "Creates a new user in the system.", result.Description)
	}
}

func TestParser_ParseSwaggoAnnotations(t *testing.T) {
	parser := NewParser()

	input := []string{
		"@Summary Create a user",
		"@Description Creates a new user account",
		"@Tags users",
		"@Param body body CreateUserRequest true \"User data\"",
		"@Success 201 {object} User \"Created\"",
		"@Failure 400 \"Bad Request\"",
		"@Router /users [post]",
		"@Security bearerAuth",
	}

	result := parser.Parse(input)

	if result.Summary != "Create a user" {
		t.Errorf("expected summary %q, got %q", "Create a user", result.Summary)
	}

	if result.Description != "Creates a new user account" {
		t.Errorf("expected description %q, got %q", "Creates a new user account", result.Description)
	}

	if len(result.Tags) != 1 || result.Tags[0] != "users" {
		t.Errorf("expected tags [users], got %v", result.Tags)
	}

	if len(result.Parameters) != 1 {
		t.Errorf("expected 1 parameter, got %d", len(result.Parameters))
	} else {
		if result.Parameters[0].Name != "body" {
			t.Errorf("expected param name 'body', got %q", result.Parameters[0].Name)
		}
	}

	if len(result.Responses) != 2 {
		t.Errorf("expected 2 responses, got %d", len(result.Responses))
	}

	if result.Method != "POST" {
		t.Errorf("expected method POST, got %q", result.Method)
	}

	if result.Path != "/users" {
		t.Errorf("expected path /users, got %q", result.Path)
	}

	if len(result.Security) != 1 || result.Security[0] != "bearerAuth" {
		t.Errorf("expected security [bearerAuth], got %v", result.Security)
	}
}

func TestParser_ParseMethodPattern(t *testing.T) {
	parser := NewParser()

	tests := []struct {
		name           string
		input          string
		expectedMethod string
		expectedPath   string
	}{
		{
			name:           "GET request",
			input:          "GET /users",
			expectedMethod: "GET",
			expectedPath:   "/users",
		},
		{
			name:           "POST with description",
			input:          "POST /users Creates a new user",
			expectedMethod: "POST",
			expectedPath:   "/users",
		},
		{
			name:           "DELETE endpoint",
			input:          "DELETE /users/{id}",
			expectedMethod: "DELETE",
			expectedPath:   "/users/{id}",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.Parse([]string{tt.input})

			if result.Method != tt.expectedMethod {
				t.Errorf("expected method %q, got %q", tt.expectedMethod, result.Method)
			}

			if result.Path != tt.expectedPath {
				t.Errorf("expected path %q, got %q", tt.expectedPath, result.Path)
			}
		})
	}
}

func TestParser_ParseDeprecation(t *testing.T) {
	parser := NewParser()

	tests := []struct {
		name       string
		input      string
		deprecated bool
	}{
		{"Deprecated marker", "Deprecated: use v2 instead", true},
		{"Obsolete marker", "This endpoint is obsolete", true},
		{"Will be removed", "Will be removed in v3", true},
		{"Normal comment", "Gets a list of users", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parser.Parse([]string{tt.input})

			if result.Deprecated != tt.deprecated {
				t.Errorf("expected deprecated=%v, got %v", tt.deprecated, result.Deprecated)
			}
		})
	}
}
