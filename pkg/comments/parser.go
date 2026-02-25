// Package comments provides natural language comment parsing for API documentation
package comments

import (
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// ParsedComment contains extracted API documentation from comments
type ParsedComment struct {
	// Summary is a brief description (first line)
	Summary string

	// Description is a detailed description (remaining lines)
	Description string

	// Method is the HTTP method (GET, POST, etc.)
	Method string

	// Path is the URL path
	Path string

	// Tags for grouping
	Tags []string

	// OperationID is a unique identifier
	OperationID string

	// Parameters extracted from comments
	Parameters []ParsedParameter

	// Responses extracted from comments
	Responses []ParsedResponse

	// Security requirements
	Security []string

	// Deprecated flag
	Deprecated bool

	// RequestBody description
	RequestBodyDesc string

	// Examples
	Examples map[string]string
}

// ParsedParameter represents a parameter from comments
type ParsedParameter struct {
	Name        string
	In          string // path, query, header, cookie
	Type        string
	Required    bool
	Description string
	Example     string
}

// ParsedResponse represents a response from comments
type ParsedResponse struct {
	Status      int
	Description string
	Type        string
}

// Parser parses comments into structured documentation
type Parser struct {
	// Patterns for natural language parsing
	returnPatterns   []*regexp.Regexp
	paramPatterns    []*regexp.Regexp
	securityPatterns []*regexp.Regexp
	methodPatterns   []*regexp.Regexp
}

// NewParser creates a new comment parser
func NewParser() *Parser {
	p := &Parser{}

	// Patterns for "Returns X on Y" / "Returns X if Y"
	p.returnPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^returns?\s+(\d{3})\s+(?:on|if|when|for)\s+(.+)$`),
		regexp.MustCompile(`(?i)^returns?\s+(?:a?\s*)?(\d{3})\s+(?:status\s+)?(?:code\s+)?(?:on|if|when|for)\s+(.+)$`),
		regexp.MustCompile(`(?i)^(?:responds?\s+with|sends?)\s+(\d{3})\s+(?:on|if|when|for)\s+(.+)$`),
		regexp.MustCompile(`(?i)^(\d{3})\s*[-:]\s*(.+)$`),
		// "Returns the user" (without status code)
		regexp.MustCompile(`(?i)^returns?\s+(?:the\s+)?(.+)$`),
	}

	// Patterns for parameter descriptions
	p.paramPatterns = []*regexp.Regexp{
		// "id (path): User ID"
		regexp.MustCompile(`(?i)^(\w+)\s*\((\w+)\)\s*[:]\s*(.+)$`),
		// "Query param 'page': Page number"
		regexp.MustCompile(`(?i)^(?:query|path|header)\s+(?:param(?:eter)?)\s+['"]?(\w+)['"]?\s*[:]\s*(.+)$`),
	}

	// Patterns for security requirements
	p.securityPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^(?:requires?|needs?)\s+(?:an?\s+)?(\w+)\s*(?:auth(?:entication)?|token|key)?$`),
		regexp.MustCompile(`(?i)^(?:auth(?:enticated)?|protected|secured?)(?:\s+(?:by|with|using)\s+(\w+))?$`),
	}

	// Patterns for HTTP methods in comments
	p.methodPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^(GET|POST|PUT|DELETE|PATCH|HEAD|OPTIONS)\s+(/\S*)(?:\s+(.+))?$`),
	}

	return p
}

// Parse parses a comment block into structured documentation
func (p *Parser) Parse(comments []string) *ParsedComment {
	result := &ParsedComment{
		Responses: []ParsedResponse{},
		Examples:  make(map[string]string),
	}

	// Check for YAML frontmatter
	if yamlContent, remaining := p.extractYAMLFrontmatter(comments); yamlContent != "" {
		p.parseYAMLFrontmatter(result, yamlContent)
		comments = remaining
	}

	// Track which lines are already used
	var descriptionLines []string
	summarySet := false

	for _, line := range comments {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Try swaggo-style annotations first
		if strings.HasPrefix(line, "@") {
			p.parseSwaggoAnnotation(result, line)
			continue
		}

		// Try natural language patterns
		if p.parseReturnPattern(result, line) {
			continue
		}

		if p.parseParamPattern(result, line) {
			continue
		}

		if p.parseSecurityPattern(result, line) {
			continue
		}

		if p.parseMethodPattern(result, line) {
			continue
		}

		// Check for deprecation
		if p.parseDeprecation(result, line) {
			continue
		}

		// Use first non-pattern line as summary
		if !summarySet && result.Summary == "" {
			result.Summary = line
			summarySet = true
			continue
		}

		// Remaining lines are description
		descriptionLines = append(descriptionLines, line)
	}

	// Join description lines
	if len(descriptionLines) > 0 {
		result.Description = strings.Join(descriptionLines, "\n")
	}

	return result
}

// ParseText parses a comment text string
func (p *Parser) ParseText(text string) *ParsedComment {
	// Split into lines
	lines := strings.Split(text, "\n")

	// Clean up lines
	var cleaned []string
	for _, line := range lines {
		line = strings.TrimPrefix(line, "//")
		line = strings.TrimPrefix(line, "/*")
		line = strings.TrimSuffix(line, "*/")
		line = strings.TrimSpace(line)
		cleaned = append(cleaned, line)
	}

	return p.Parse(cleaned)
}

// extractYAMLFrontmatter extracts YAML frontmatter from comments
func (p *Parser) extractYAMLFrontmatter(comments []string) (string, []string) {
	if len(comments) == 0 {
		return "", comments
	}

	// Check for frontmatter start
	first := strings.TrimSpace(comments[0])
	if first != "---" {
		return "", comments
	}

	// Find end of frontmatter
	var yamlLines []string
	endIndex := -1

	for i := 1; i < len(comments); i++ {
		line := strings.TrimSpace(comments[i])
		if line == "---" {
			endIndex = i
			break
		}
		yamlLines = append(yamlLines, comments[i])
	}

	if endIndex == -1 {
		return "", comments
	}

	yamlContent := strings.Join(yamlLines, "\n")
	remaining := comments[endIndex+1:]

	return yamlContent, remaining
}

// parseYAMLFrontmatter parses YAML frontmatter into the result
func (p *Parser) parseYAMLFrontmatter(result *ParsedComment, content string) {
	var frontmatter struct {
		Summary     string   `yaml:"summary"`
		Description string   `yaml:"description"`
		Tags        []string `yaml:"tags"`
		OperationID string   `yaml:"operationId"`
		Deprecated  bool     `yaml:"deprecated"`
		Security    []string `yaml:"security"`
	}

	if err := yaml.Unmarshal([]byte(content), &frontmatter); err != nil {
		return
	}

	if frontmatter.Summary != "" {
		result.Summary = frontmatter.Summary
	}
	if frontmatter.Description != "" {
		result.Description = frontmatter.Description
	}
	if len(frontmatter.Tags) > 0 {
		result.Tags = frontmatter.Tags
	}
	if frontmatter.OperationID != "" {
		result.OperationID = frontmatter.OperationID
	}
	if frontmatter.Deprecated {
		result.Deprecated = true
	}
	if len(frontmatter.Security) > 0 {
		result.Security = frontmatter.Security
	}
}

// parseSwaggoAnnotation handles swaggo-style @ annotations
func (p *Parser) parseSwaggoAnnotation(result *ParsedComment, line string) {
	parts := strings.SplitN(line, " ", 2)
	if len(parts) < 1 {
		return
	}

	annotation := strings.ToLower(parts[0])
	value := ""
	if len(parts) > 1 {
		value = strings.TrimSpace(parts[1])
	}

	switch annotation {
	case "@summary":
		result.Summary = value
	case "@description":
		if result.Description != "" {
			result.Description += "\n" + value
		} else {
			result.Description = value
		}
	case "@tags":
		for _, tag := range strings.Split(value, ",") {
			tag = strings.TrimSpace(tag)
			if tag != "" {
				result.Tags = append(result.Tags, tag)
			}
		}
	case "@id", "@operationid":
		result.OperationID = value
	case "@deprecated":
		result.Deprecated = true
	case "@param":
		if param := p.parseSwaggoParam(value); param != nil {
			result.Parameters = append(result.Parameters, *param)
		}
	case "@success", "@failure", "@response":
		if resp := p.parseSwaggoResponse(value); resp != nil {
			result.Responses = append(result.Responses, *resp)
		}
	case "@router":
		p.parseSwaggoRouter(result, value)
	case "@security":
		// Parse security scheme name
		name := strings.Fields(value)
		if len(name) > 0 {
			result.Security = append(result.Security, name[0])
		}
	}
}

// parseSwaggoParam parses @Param annotation
func (p *Parser) parseSwaggoParam(value string) *ParsedParameter {
	// Format: name location type required "description"
	parts := strings.Fields(value)
	if len(parts) < 4 {
		return nil
	}

	param := &ParsedParameter{
		Name:     parts[0],
		In:       parts[1],
		Type:     parts[2],
		Required: parts[3] == "true",
	}

	// Extract description from quotes
	if idx := strings.Index(value, `"`); idx > 0 {
		if end := strings.LastIndex(value, `"`); end > idx {
			param.Description = value[idx+1 : end]
		}
	}

	return param
}

// parseSwaggoResponse parses @Success/@Failure annotation
func (p *Parser) parseSwaggoResponse(value string) *ParsedResponse {
	// Format: status {type} "description"
	parts := strings.Fields(value)
	if len(parts) < 1 {
		return nil
	}

	status, err := strconv.Atoi(parts[0])
	if err != nil {
		return nil
	}

	resp := &ParsedResponse{
		Status: status,
	}

	// Extract type if present (e.g., {object} or {User})
	if len(parts) > 1 && strings.HasPrefix(parts[1], "{") {
		resp.Type = strings.Trim(parts[1], "{}")
	}

	// Extract description from quotes
	if idx := strings.Index(value, `"`); idx > 0 {
		if end := strings.LastIndex(value, `"`); end > idx {
			resp.Description = value[idx+1 : end]
		}
	}

	// Default description
	if resp.Description == "" {
		resp.Description = statusText(status)
	}

	return resp
}

// parseSwaggoRouter parses @Router annotation
func (p *Parser) parseSwaggoRouter(result *ParsedComment, value string) {
	// Format: /path [method]
	parts := strings.Fields(value)
	if len(parts) < 2 {
		return
	}

	result.Path = parts[0]
	result.Method = strings.ToUpper(strings.Trim(parts[1], "[]"))
}

// parseReturnPattern tries to match return/response patterns
func (p *Parser) parseReturnPattern(result *ParsedComment, line string) bool {
	for i, pattern := range p.returnPatterns {
		matches := pattern.FindStringSubmatch(line)
		if matches == nil {
			continue
		}

		// Last pattern doesn't have status code
		if i == len(p.returnPatterns)-1 {
			// "Returns the user" - just description, use default 200
			if result.Summary == "" {
				result.Summary = line
			}
			return true
		}

		status, err := strconv.Atoi(matches[1])
		if err != nil {
			continue
		}

		desc := matches[2]
		// Clean up description
		desc = strings.TrimSuffix(desc, ".")
		desc = strings.TrimSpace(desc)

		result.Responses = append(result.Responses, ParsedResponse{
			Status:      status,
			Description: capitalizeFirst(desc),
		})

		return true
	}

	return false
}

// parseParamPattern tries to match parameter patterns
func (p *Parser) parseParamPattern(result *ParsedComment, line string) bool {
	for _, pattern := range p.paramPatterns {
		matches := pattern.FindStringSubmatch(line)
		if matches == nil {
			continue
		}

		var param ParsedParameter

		if len(matches) == 4 {
			// "id (path): User ID"
			param = ParsedParameter{
				Name:        matches[1],
				In:          strings.ToLower(matches[2]),
				Description: matches[3],
				Type:        "string",
			}
		} else if len(matches) == 3 {
			// "Query param 'page': Page number"
			// Would need more context to determine type
			continue
		}

		// Path parameters are required
		if param.In == "path" {
			param.Required = true
		}

		result.Parameters = append(result.Parameters, param)
		return true
	}

	return false
}

// parseSecurityPattern tries to match security patterns
func (p *Parser) parseSecurityPattern(result *ParsedComment, line string) bool {
	for _, pattern := range p.securityPatterns {
		matches := pattern.FindStringSubmatch(line)
		if matches == nil {
			continue
		}

		var security string
		if len(matches) > 1 && matches[1] != "" {
			security = matches[1]
		} else {
			security = "bearerAuth" // default
		}

		result.Security = append(result.Security, security)
		return true
	}

	return false
}

// parseMethodPattern tries to match HTTP method patterns
func (p *Parser) parseMethodPattern(result *ParsedComment, line string) bool {
	for _, pattern := range p.methodPatterns {
		matches := pattern.FindStringSubmatch(line)
		if matches == nil {
			continue
		}

		result.Method = strings.ToUpper(matches[1])
		result.Path = matches[2]

		if len(matches) > 3 && matches[3] != "" {
			result.Summary = matches[3]
		}

		return true
	}

	return false
}

// parseDeprecation checks for deprecation markers
func (p *Parser) parseDeprecation(result *ParsedComment, line string) bool {
	lower := strings.ToLower(line)

	deprecationPhrases := []string{
		"deprecated",
		"obsolete",
		"do not use",
		"will be removed",
		"scheduled for removal",
	}

	for _, phrase := range deprecationPhrases {
		if strings.Contains(lower, phrase) {
			result.Deprecated = true
			return true
		}
	}

	return false
}

// Helper functions

func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func statusText(code int) string {
	texts := map[int]string{
		200: "OK",
		201: "Created",
		204: "No Content",
		400: "Bad Request",
		401: "Unauthorized",
		403: "Forbidden",
		404: "Not Found",
		405: "Method Not Allowed",
		409: "Conflict",
		422: "Unprocessable Entity",
		500: "Internal Server Error",
		502: "Bad Gateway",
		503: "Service Unavailable",
	}

	if text, ok := texts[code]; ok {
		return text
	}
	return "Response"
}
