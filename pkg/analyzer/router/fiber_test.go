package router

import (
	"testing"
)

func TestConvertFiberPath(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"/users", "/users"},
		{"/users/:id", "/users/{id}"},
		{"/users/:id/posts", "/users/{id}/posts"},
		{"/users/:id/posts/:postId", "/users/{id}/posts/{postId}"},
		{"/files/:path?", "/files/{path}"},
		{"/api/v1/:resource/:id", "/api/v1/{resource}/{id}"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := convertFiberPath(tt.input)
			if got != tt.want {
				t.Errorf("convertFiberPath(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestFiberMethodFromSelector(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"Get", "GET"},
		{"Post", "POST"},
		{"Put", "PUT"},
		{"Delete", "DELETE"},
		{"Patch", "PATCH"},
		{"Head", "HEAD"},
		{"Options", "OPTIONS"},
		{"All", "ALL"},
		{"Unknown", ""},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := fiberMethodFromSelector(tt.input)
			if got != tt.want {
				t.Errorf("fiberMethodFromSelector(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestGenerateOperationID(t *testing.T) {
	tests := []struct {
		method string
		path   string
		want   string
	}{
		{"GET", "/users", "getUsers"},
		{"POST", "/users", "postUsers"},
		{"GET", "/users/{id}", "getUsersId"},
		{"DELETE", "/users/{id}/posts/{postId}", "deleteUsersIdPostsPostId"},
		{"GET", "/", "getRoot"},
		{"GET", "/api/agents/", "getApiAgentsById"},
		{"GET", "/api/agents", "getApiAgents"},
	}

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			got := generateOperationID(tt.method, tt.path)
			if got != tt.want {
				t.Errorf("generateOperationID(%q, %q) = %q, want %q", tt.method, tt.path, got, tt.want)
			}
		})
	}
}

func TestHandlerToSummary(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"CreateUser", "Create User"},
		{"GetAllUsers", "Get All Users"},
		{"handler.DeletePost", "Delete Post"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := handlerToSummary(tt.input)
			if got != tt.want {
				t.Errorf("handlerToSummary(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}

func TestGoTypeToJSONType(t *testing.T) {
	tests := []struct {
		goType   string
		wantJSON string
	}{
		{"int", "integer"},
		{"int32", "integer"},
		{"int64", "integer"},
		{"float32", "number"},
		{"float64", "number"},
		{"bool", "boolean"},
		{"string", "string"},
		{"[]byte", "array"},
		{"map[string]any", "object"},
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

func TestHttpStatusText(t *testing.T) {
	tests := []struct {
		code int
		want string
	}{
		{200, "OK"},
		{201, "Created"},
		{204, "No Content"},
		{400, "Bad Request"},
		{401, "Unauthorized"},
		{403, "Forbidden"},
		{404, "Not Found"},
		{500, "Internal Server Error"},
		{999, "Response"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			got := httpStatusText(tt.code)
			if got != tt.want {
				t.Errorf("httpStatusText(%d) = %q, want %q", tt.code, got, tt.want)
			}
		})
	}
}
