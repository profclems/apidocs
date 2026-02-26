package export

import (
	"encoding/json"
	"strings"

	"github.com/bitnob/apidocs/pkg/spec"
)

// PostmanCollection represents a Postman Collection v2.1
type PostmanCollection struct {
	Info     PostmanInfo       `json:"info"`
	Item     []PostmanItem     `json:"item"`
	Auth     *PostmanAuth      `json:"auth,omitempty"`
	Event    []PostmanEvent    `json:"event,omitempty"`
	Variable []PostmanVariable `json:"variable,omitempty"`
}

// PostmanInfo contains collection metadata
type PostmanInfo struct {
	PostmanID   string `json:"_postman_id,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Schema      string `json:"schema"`
}

// PostmanItem represents a request or folder
type PostmanItem struct {
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Item        []PostmanItem     `json:"item,omitempty"`
	Request     *PostmanRequest   `json:"request,omitempty"`
	Response    []PostmanResponse `json:"response,omitempty"`
}

// PostmanRequest represents an HTTP request
type PostmanRequest struct {
	Method      string          `json:"method"`
	Header      []PostmanHeader `json:"header,omitempty"`
	Body        *PostmanBody    `json:"body,omitempty"`
	URL         PostmanURL      `json:"url"`
	Description string          `json:"description,omitempty"`
}

// PostmanHeader represents a request header
type PostmanHeader struct {
	Key         string `json:"key"`
	Value       string `json:"value"`
	Type        string `json:"type,omitempty"`
	Description string `json:"description,omitempty"`
	Disabled    bool   `json:"disabled,omitempty"`
}

// PostmanBody represents a request body
type PostmanBody struct {
	Mode    string              `json:"mode"`
	Raw     string              `json:"raw,omitempty"`
	Options *PostmanBodyOptions `json:"options,omitempty"`
}

// PostmanBodyOptions contains body options
type PostmanBodyOptions struct {
	Raw PostmanRawOptions `json:"raw,omitempty"`
}

// PostmanRawOptions contains raw body options
type PostmanRawOptions struct {
	Language string `json:"language"`
}

// PostmanURL represents a request URL
type PostmanURL struct {
	Raw      string            `json:"raw"`
	Protocol string            `json:"protocol,omitempty"`
	Host     []string          `json:"host,omitempty"`
	Port     string            `json:"port,omitempty"`
	Path     []string          `json:"path,omitempty"`
	Query    []PostmanQuery    `json:"query,omitempty"`
	Variable []PostmanVariable `json:"variable,omitempty"`
}

// PostmanQuery represents a query parameter
type PostmanQuery struct {
	Key         string `json:"key"`
	Value       string `json:"value"`
	Description string `json:"description,omitempty"`
	Disabled    bool   `json:"disabled,omitempty"`
}

// PostmanVariable represents a variable
type PostmanVariable struct {
	Key         string `json:"key"`
	Value       string `json:"value"`
	Type        string `json:"type,omitempty"`
	Description string `json:"description,omitempty"`
}

// PostmanResponse represents a saved response
type PostmanResponse struct {
	Name   string `json:"name"`
	Status string `json:"status,omitempty"`
	Code   int    `json:"code,omitempty"`
	Body   string `json:"body,omitempty"`
}

// PostmanAuth represents authentication
type PostmanAuth struct {
	Type   string            `json:"type"`
	Bearer []PostmanVariable `json:"bearer,omitempty"`
	APIKey []PostmanVariable `json:"apikey,omitempty"`
}

// PostmanEvent represents a script event
type PostmanEvent struct {
	Listen string        `json:"listen"`
	Script PostmanScript `json:"script"`
}

// PostmanScript represents a script
type PostmanScript struct {
	Type string   `json:"type"`
	Exec []string `json:"exec"`
}

// ToPostman converts an OpenAPI spec to a Postman Collection
func ToPostman(s *spec.OpenAPI) *PostmanCollection {
	collection := &PostmanCollection{
		Info: PostmanInfo{
			Name:        s.Info.Title,
			Description: s.Info.Description,
			Schema:      "https://schema.getpostman.com/json/collection/v2.1.0/collection.json",
		},
	}

	// Add base URL variable
	if len(s.Servers) > 0 {
		collection.Variable = append(collection.Variable, PostmanVariable{
			Key:   "baseUrl",
			Value: s.Servers[0].URL,
			Type:  "string",
		})
	}

	// Group requests by tag
	groups := make(map[string]*PostmanItem)

	for path, pathItem := range s.Paths {
		addOperation(groups, path, "GET", pathItem.Get)
		addOperation(groups, path, "POST", pathItem.Post)
		addOperation(groups, path, "PUT", pathItem.Put)
		addOperation(groups, path, "DELETE", pathItem.Delete)
		addOperation(groups, path, "PATCH", pathItem.Patch)
		addOperation(groups, path, "HEAD", pathItem.Head)
		addOperation(groups, path, "OPTIONS", pathItem.Options)
	}

	// Convert groups to items
	for _, group := range groups {
		collection.Item = append(collection.Item, *group)
	}

	return collection
}

// addOperation adds an operation to the appropriate group
func addOperation(groups map[string]*PostmanItem, path, method string, op *spec.Operation) {
	if op == nil {
		return
	}

	tag := "default"
	if len(op.Tags) > 0 {
		tag = op.Tags[0]
	}

	group, ok := groups[tag]
	if !ok {
		group = &PostmanItem{
			Name: tag,
			Item: []PostmanItem{},
		}
		groups[tag] = group
	}

	item := PostmanItem{
		Name:        op.Summary,
		Description: op.Description,
		Request:     buildRequest(path, method, op),
	}

	group.Item = append(group.Item, item)
}

// buildRequest creates a Postman request from an operation
func buildRequest(path, method string, op *spec.Operation) *PostmanRequest {
	req := &PostmanRequest{
		Method:      method,
		Description: op.Description,
		URL:         buildURL(path, op),
	}

	// Add headers
	req.Header = append(req.Header, PostmanHeader{
		Key:   "Content-Type",
		Value: "application/json",
	})

	// Add request body
	if op.RequestBody != nil {
		for _, mt := range op.RequestBody.Content {
			if mt.Schema != nil {
				example := generateExample(mt.Schema)
				exampleJSON, _ := json.MarshalIndent(example, "", "  ")
				req.Body = &PostmanBody{
					Mode: "raw",
					Raw:  string(exampleJSON),
					Options: &PostmanBodyOptions{
						Raw: PostmanRawOptions{Language: "json"},
					},
				}
				break
			}
		}
	}

	return req
}

// buildURL creates a Postman URL from path and operation
func buildURL(path string, op *spec.Operation) PostmanURL {
	url := PostmanURL{
		Raw:  "{{baseUrl}}" + path,
		Path: splitPath(path),
	}

	// Add path variables
	for _, p := range op.Parameters {
		if p.In == "path" {
			url.Variable = append(url.Variable, PostmanVariable{
				Key:         p.Name,
				Value:       "",
				Description: p.Description,
			})
		} else if p.In == "query" {
			url.Query = append(url.Query, PostmanQuery{
				Key:         p.Name,
				Value:       "",
				Description: p.Description,
			})
		}
	}

	return url
}

// splitPath splits a path into segments
func splitPath(path string) []string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			// Convert {param} to :param for Postman
			if strings.HasPrefix(p, "{") && strings.HasSuffix(p, "}") {
				p = ":" + p[1:len(p)-1]
			}
			result = append(result, p)
		}
	}
	return result
}

// generateExample creates an example value from a schema
func generateExample(s *spec.Schema) any {
	if s == nil {
		return nil
	}

	if s.Example != nil {
		return s.Example
	}

	switch s.Type {
	case "string":
		return "string"
	case "integer":
		return 0
	case "number":
		return 0.0
	case "boolean":
		return true
	case "array":
		if s.Items != nil {
			return []any{generateExample(s.Items)}
		}
		return []any{}
	case "object":
		obj := make(map[string]any)
		for name, prop := range s.Properties {
			obj[name] = generateExample(prop)
		}
		return obj
	default:
		return nil
	}
}

// ToJSON returns the collection as JSON
func (c *PostmanCollection) ToJSON() ([]byte, error) {
	return json.MarshalIndent(c, "", "  ")
}
