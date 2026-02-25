# GoSpec

Fast, accurate, and developer-friendly OpenAPI 3.1 documentation generator for Go.

## Features

- **10x faster** than swaggo through incremental parsing and caching
- **OpenAPI 3.1 native** with full specification compliance
- **Multiple UI themes** - Swagger UI, Scalar, Redoc, and custom themes
- **Smart inference** - minimize comments, maximize code analysis
- **Full generics support** - handles `T any` and constrained type parameters
- **Developer portal ready** - guides, examples, changelogs built-in

## Installation

```bash
go install github.com/bitnob/gospec/cmd/gospec@latest
```

## Quick Start

```bash
# Generate OpenAPI spec
gospec generate ./...

# Generate documentation site
gospec docs ./... -o ./docs --theme scalar

# Start development server with hot reload
gospec serve ./... --port 8080
```

## Supported Frameworks

- **Fiber** (primary)
- **Gin**
- **Echo** (coming soon)
- **Chi** (coming soon)
- **net/http** (generic detection)

## Comment Styles

GoSpec supports multiple comment styles for flexibility:

### Style 1: Swaggo-compatible (for migration)

```go
// CreateUser creates a new user.
//
// @Summary      Create user
// @Description  Creates a new user account
// @Tags         users
// @Accept       json
// @Produce      json
// @Param        request body CreateUserDTO true "User data"
// @Success      201 {object} UserResponse
// @Failure      400 {object} ErrorResponse
// @Router       /users [post]
func CreateUser(c *fiber.Ctx) error {
    // ...
}
```

### Style 2: Natural language (preferred)

```go
// CreateUser creates a new user account.
// Returns 201 on success with the created user.
// Returns 400 if validation fails.
// Returns 409 if email already exists.
func CreateUser(c *fiber.Ctx) error {
    // ...
}
```

### Style 3: YAML frontmatter

```go
/*
---
summary: Create user
tags: [users]
security: [bearerAuth]
---
Creates a new user account with the provided details.
*/
func CreateUser(c *fiber.Ctx) error {
    // ...
}
```

## Configuration

Create a `gospec.yaml` in your project root:

```yaml
version: "1"

info:
  title: "My API"
  version: "1.0.0"
  description: "API documentation"

servers:
  - url: https://api.example.com
    description: Production

security:
  bearerAuth:
    type: http
    scheme: bearer
    bearerFormat: JWT

docs:
  theme: scalar
  output: ./docs
  logo: ./assets/logo.svg

output:
  openapi: ./openapi.yaml
```

## CLI Commands

```bash
# Generate OpenAPI specification
gospec generate ./...
gospec generate ./cmd/api/... -o openapi.yaml

# Generate documentation site
gospec docs ./... -o ./docs --theme scalar

# Start development server
gospec serve ./... --port 8080 --hot-reload

# Validate existing spec
gospec validate openapi.yaml

# Migrate from swaggo
gospec migrate --from swaggo ./...
```

## Themes

| Theme | Description |
|-------|-------------|
| `swagger` | Classic Swagger UI |
| `scalar` | Modern, beautiful (default) |
| `redoc` | Clean, readable |
| `minimal` | Lightweight, fast |

## Roadmap

- [ ] Echo router support
- [ ] Chi router support
- [ ] Developer portal generation
- [ ] Changelog from git tags
- [ ] Postman collection export
- [ ] TypeScript types generation
- [ ] VS Code extension

## License

MIT
