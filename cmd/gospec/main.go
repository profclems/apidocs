package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bitnob/gospec/internal/config"
	"github.com/bitnob/gospec/pkg/analyzer"
	"github.com/bitnob/gospec/pkg/analyzer/router"
	"github.com/bitnob/gospec/pkg/export"
	"github.com/bitnob/gospec/pkg/migrate"
	"github.com/bitnob/gospec/pkg/portal"
	"github.com/bitnob/gospec/pkg/spec"
	"github.com/bitnob/gospec/pkg/templates"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

var (
	version = "dev"
	commit  = "none"
)

func main() {
	rootCmd := &cobra.Command{
		Use:     "gospec",
		Short:   "GoSpec - Fast OpenAPI 3.1 documentation generator for Go",
		Long:    `GoSpec generates OpenAPI 3.1 specifications from Go source code with smart inference, multiple UI themes, and developer portal generation.`,
		Version: fmt.Sprintf("%s (%s)", version, commit),
	}

	// Global flags
	rootCmd.PersistentFlags().StringP("config", "c", "", "config file (default: gospec.yaml)")
	rootCmd.PersistentFlags().BoolP("verbose", "v", false, "verbose output")

	// Add commands
	rootCmd.AddCommand(
		initCmd(),
		generateCmd(),
		docsCmd(),
		portalCmd(),
		serveCmd(),
		validateCmd(),
		exportCmd(),
		migrateCmd(),
	)

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func initCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create a gospec.yaml configuration file",
		Long:  `Creates a gospec.yaml configuration file with sensible defaults.`,
		Example: `  gospec init
  gospec init --title "My API" --version "2.0.0"`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runInit(cmd)
		},
	}

	cmd.Flags().String("title", "My API", "API title")
	cmd.Flags().String("version", "1.0.0", "API version")
	cmd.Flags().String("description", "", "API description")

	return cmd
}

func generateCmd() *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   "generate [packages...]",
		Short: "Generate OpenAPI specification from Go source",
		Long:  `Analyzes Go source code and generates an OpenAPI 3.1 specification.`,
		Example: `  gospec generate ./...
  gospec generate ./cmd/api/... -o openapi.yaml
  gospec generate ./internal/handlers/... --config gospec.yaml`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(cmd.Flag("config").Value.String())
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			if output != "" {
				cfg.Output.OpenAPI = output
			}

			verbose, _ := cmd.Flags().GetBool("verbose")
			return runGenerate(cfg, args, verbose)
		},
	}

	cmd.Flags().StringVarP(&output, "output", "o", "openapi.yaml", "output file path")

	return cmd
}

func docsCmd() *cobra.Command {
	var (
		output string
		theme  string
	)

	cmd := &cobra.Command{
		Use:   "docs [packages...]",
		Short: "Generate documentation site",
		Long:  `Generates a static documentation site with the specified theme.`,
		Example: `  gospec docs ./... -o ./docs --theme scalar
  gospec docs ./cmd/api/... --theme swagger`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(cmd.Flag("config").Value.String())
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			if output != "" {
				cfg.Docs.Output = output
			}
			if theme != "" {
				cfg.Docs.Theme = theme
			}

			verbose, _ := cmd.Flags().GetBool("verbose")
			return runDocs(cfg, args, verbose)
		},
	}

	cmd.Flags().StringVarP(&output, "output", "o", "./docs", "output directory")
	cmd.Flags().StringVar(&theme, "theme", "scalar", "UI theme (swagger, scalar, redoc, minimal)")

	return cmd
}

func portalCmd() *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   "portal [packages...]",
		Short: "Generate a multi-page developer portal",
		Long:  `Generates a complete developer documentation portal with guides, changelog, and API reference.`,
		Example: `  gospec portal ./... -o ./portal
  gospec portal ./cmd/api/... --config gospec.yaml`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(cmd.Flag("config").Value.String())
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			if output != "" {
				cfg.Portal.Output = output
			}

			verbose, _ := cmd.Flags().GetBool("verbose")
			return runPortal(cfg, args, verbose)
		},
	}

	cmd.Flags().StringVarP(&output, "output", "o", "./portal", "output directory")

	return cmd
}

func serveCmd() *cobra.Command {
	var (
		port      int
		hotReload bool
	)

	cmd := &cobra.Command{
		Use:   "serve [packages...]",
		Short: "Start development server with hot reload",
		Long:  `Starts a local server that watches for changes and regenerates documentation.`,
		Example: `  gospec serve ./... --port 8080
  gospec serve ./cmd/api/... --hot-reload`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.Load(cmd.Flag("config").Value.String())
			if err != nil {
				return fmt.Errorf("failed to load config: %w", err)
			}

			return runServe(cfg, args, port, hotReload)
		},
	}

	cmd.Flags().IntVar(&port, "port", 8080, "server port")
	cmd.Flags().BoolVar(&hotReload, "hot-reload", true, "enable hot reload on file changes")

	return cmd
}

func validateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "validate <spec-file>",
		Short: "Validate an OpenAPI specification",
		Long:  `Validates an OpenAPI specification file against the OpenAPI 3.1 schema.`,
		Example: `  gospec validate openapi.yaml
  gospec validate ./docs/openapi.json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runValidate(args[0])
		},
	}

	return cmd
}

func exportCmd() *cobra.Command {
	var (
		format string
		output string
	)

	cmd := &cobra.Command{
		Use:   "export <spec-file>",
		Short: "Export to other formats",
		Long:  `Exports an OpenAPI spec to Postman Collection or TypeScript types.`,
		Example: `  gospec export openapi.yaml --format postman -o collection.json
  gospec export openapi.yaml --format typescript -o types.ts`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runExport(args[0], format, output)
		},
	}

	cmd.Flags().StringVarP(&format, "format", "f", "postman", "export format (postman, typescript)")
	cmd.Flags().StringVarP(&output, "output", "o", "", "output file path")

	return cmd
}

func migrateCmd() *cobra.Command {
	var from string

	cmd := &cobra.Command{
		Use:     "migrate [packages...]",
		Short:   "Migrate from another documentation tool",
		Long:    `Converts comments from swaggo or other tools to GoSpec format.`,
		Example: `  gospec migrate --from swaggo ./...`,
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runMigrate(from, args)
		},
	}

	cmd.Flags().StringVar(&from, "from", "swaggo", "source format (swaggo)")

	return cmd
}

// Command implementations

func runGenerate(cfg *config.Config, packages []string, verbose bool) error {
	start := time.Now()

	fmt.Printf("Analyzing packages: %v\n", packages)

	// Get working directory
	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get working directory: %w", err)
	}

	// Create analyzer
	a := analyzer.New(analyzer.AnalyzerOptions{
		Patterns: packages,
		Dir:      wd,
		UseCache: true,
		CacheDir: filepath.Join(wd, ".gospec-cache"),
		Verbose:  verbose,
	})

	// Register router detectors
	a.RegisterRouter(router.NewFiberDetector())
	a.RegisterRouter(router.NewGinDetector())
	a.RegisterRouter(router.NewEchoDetector())
	a.RegisterRouter(router.NewChiDetector())
	a.RegisterRouter(router.NewNetHTTPDetector())

	// Run analysis
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	result, err := a.Analyze(ctx)
	if err != nil {
		return fmt.Errorf("analysis failed: %w", err)
	}

	// Print analysis errors/warnings
	for _, e := range result.Errors {
		if e.Type == "warning" {
			fmt.Printf("  warning: %s:%d: %s\n", e.File, e.Line, e.Message)
		} else {
			fmt.Printf("  error: %s:%d: %s\n", e.File, e.Line, e.Message)
		}
	}

	// Build OpenAPI spec
	builder := spec.NewBuilder(cfg, result)
	doc := builder.Build()

	// Determine output format
	var output []byte
	outputPath := cfg.Output.OpenAPI
	if outputPath == "" {
		outputPath = "openapi.yaml"
	}

	if strings.HasSuffix(strings.ToLower(outputPath), ".json") {
		output, err = doc.ToJSON()
	} else {
		output, err = doc.ToYAML()
	}
	if err != nil {
		return fmt.Errorf("failed to serialize spec: %w", err)
	}

	// Write output
	if err := os.WriteFile(outputPath, output, 0644); err != nil {
		return fmt.Errorf("failed to write output: %w", err)
	}

	// Print summary
	fmt.Printf("\nGenerated %s\n", outputPath)
	fmt.Printf("  Packages analyzed: %d\n", result.Stats.PackagesAnalyzed)
	fmt.Printf("  Endpoints found: %d\n", result.Stats.EndpointsFound)
	fmt.Printf("  Schemas generated: %d\n", result.Stats.SchemasGenerated)
	fmt.Printf("  Duration: %s\n", time.Since(start).Round(time.Millisecond))

	if result.Stats.CacheHits > 0 || result.Stats.CacheMisses > 0 {
		fmt.Printf("  Cache: %d hits, %d misses\n", result.Stats.CacheHits, result.Stats.CacheMisses)
	}

	return nil
}

func runDocs(cfg *config.Config, packages []string, verbose bool) error {
	start := time.Now()

	fmt.Printf("Analyzing packages: %v\n", packages)

	// Get working directory
	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get working directory: %w", err)
	}

	// Create analyzer
	a := analyzer.New(analyzer.AnalyzerOptions{
		Patterns: packages,
		Dir:      wd,
		UseCache: true,
		CacheDir: filepath.Join(wd, ".gospec-cache"),
		Verbose:  verbose,
	})

	// Register router detectors
	a.RegisterRouter(router.NewFiberDetector())
	a.RegisterRouter(router.NewGinDetector())
	a.RegisterRouter(router.NewEchoDetector())
	a.RegisterRouter(router.NewChiDetector())
	a.RegisterRouter(router.NewNetHTTPDetector())

	// Run analysis
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	result, err := a.Analyze(ctx)
	if err != nil {
		return fmt.Errorf("analysis failed: %w", err)
	}

	// Build OpenAPI spec
	builder := spec.NewBuilder(cfg, result)
	doc := builder.Build()

	// Generate documentation
	fmt.Printf("\nGenerating documentation...\n")

	engine := templates.NewEngine(cfg, doc)

	// Determine output path
	outputDir := cfg.Docs.Output
	if outputDir == "" {
		outputDir = "./docs"
	}

	outputPath := filepath.Join(outputDir, "index.html")

	if err := engine.GenerateToFile(outputPath); err != nil {
		return fmt.Errorf("failed to generate documentation: %w", err)
	}

	// Also generate the OpenAPI spec in the docs folder
	specPath := filepath.Join(outputDir, "openapi.yaml")
	specOutput, err := doc.ToYAML()
	if err != nil {
		return fmt.Errorf("failed to serialize spec: %w", err)
	}
	if err := os.WriteFile(specPath, specOutput, 0644); err != nil {
		return fmt.Errorf("failed to write spec: %w", err)
	}

	// Print summary
	fmt.Printf("\nGenerated documentation:\n")
	fmt.Printf("  %s\n", outputPath)
	fmt.Printf("  %s\n", specPath)
	fmt.Printf("\n  Endpoints: %d\n", result.Stats.EndpointsFound)
	fmt.Printf("  Schemas: %d\n", result.Stats.SchemasGenerated)
	fmt.Printf("  Duration: %s\n", time.Since(start).Round(time.Millisecond))

	return nil
}

func runPortal(cfg *config.Config, packages []string, verbose bool) error {
	start := time.Now()

	fmt.Printf("Analyzing packages: %v\n", packages)

	// Get working directory
	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get working directory: %w", err)
	}

	// Create analyzer
	a := analyzer.New(analyzer.AnalyzerOptions{
		Patterns: packages,
		Dir:      wd,
		UseCache: true,
		CacheDir: filepath.Join(wd, ".gospec-cache"),
		Verbose:  verbose,
	})

	// Register router detectors
	a.RegisterRouter(router.NewFiberDetector())
	a.RegisterRouter(router.NewGinDetector())
	a.RegisterRouter(router.NewEchoDetector())
	a.RegisterRouter(router.NewChiDetector())
	a.RegisterRouter(router.NewNetHTTPDetector())

	// Run analysis
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	result, err := a.Analyze(ctx)
	if err != nil {
		return fmt.Errorf("analysis failed: %w", err)
	}

	// Build OpenAPI spec
	builder := spec.NewBuilder(cfg, result)
	doc := builder.Build()

	// Generate portal
	fmt.Printf("\nGenerating developer portal...\n")

	gen := portal.NewGenerator(cfg, doc)

	// Determine output path
	outputDir := cfg.Portal.Output
	if outputDir == "" {
		outputDir = "./portal"
	}

	// Convert config guides to portal guides
	var guides []portal.GuideConfig
	for i, g := range cfg.Portal.Guides {
		guides = append(guides, portal.GuideConfig{
			Title: g.Title,
			Path:  g.Path,
			Order: i,
		})
	}

	portalCfg := portal.PortalConfig{
		OutputDir:        outputDir,
		Guides:           guides,
		ChangelogEnabled: cfg.Portal.Changelog.Enabled,
		ChangelogSource:  cfg.Portal.Changelog.Source,
		Logo:             cfg.Docs.Logo,
		Favicon:          cfg.Docs.Favicon,
		CustomCSS:        cfg.Docs.CustomCSS,
		PrimaryColor:     cfg.Docs.Colors.Primary,
		Title:            cfg.Info.Title,
	}

	if err := gen.Generate(portalCfg); err != nil {
		return fmt.Errorf("failed to generate portal: %w", err)
	}

	// Print summary
	fmt.Printf("\nGenerated developer portal:\n")
	fmt.Printf("  %s/index.html\n", outputDir)
	fmt.Printf("  %s/reference.html\n", outputDir)
	if len(guides) > 0 {
		fmt.Printf("  %s/guides/ (%d guides)\n", outputDir, len(guides))
	}
	if cfg.Portal.Changelog.Enabled {
		fmt.Printf("  %s/changelog.html\n", outputDir)
	}
	fmt.Printf("\n  Endpoints: %d\n", result.Stats.EndpointsFound)
	fmt.Printf("  Schemas: %d\n", result.Stats.SchemasGenerated)
	fmt.Printf("  Duration: %s\n", time.Since(start).Round(time.Millisecond))

	return nil
}

func runServe(cfg *config.Config, packages []string, port int, hotReload bool) error {
	fmt.Printf("Starting development server...\n")

	// Generate initial docs to temp directory
	cfg.Docs.Output = filepath.Join(os.TempDir(), "gospec-serve")
	if err := runDocs(cfg, packages, false); err != nil {
		return err
	}

	// Start HTTP server
	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("\n  Server running at http://localhost%s\n", addr)
	if hotReload {
		fmt.Printf("  Hot reload: enabled (refresh browser to regenerate)\n")
	}
	fmt.Printf("  Press Ctrl+C to stop\n\n")

	// Create handler that regenerates on each request if hot reload is enabled
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hotReload && r.URL.Path == "/" {
			// Regenerate docs on each index request
			_ = runDocs(cfg, packages, false)
		}
		http.FileServer(http.Dir(cfg.Docs.Output)).ServeHTTP(w, r)
	})

	return http.ListenAndServe(addr, handler)
}

func runValidate(specFile string) error {
	fmt.Printf("Validating %s...\n", specFile)

	validator := spec.NewValidator()
	result, err := validator.ValidateFile(specFile)
	if err != nil {
		return err
	}

	if result.Valid {
		fmt.Println("\nSpecification is valid!")
	} else {
		fmt.Println("\nValidation failed:")
		for _, e := range result.Errors {
			fmt.Printf("  error: %s: %s\n", e.Path, e.Message)
		}
	}

	if len(result.Warnings) > 0 {
		fmt.Println("\nWarnings:")
		for _, w := range result.Warnings {
			fmt.Printf("  warning: %s: %s\n", w.Path, w.Message)
		}
	}

	if !result.Valid {
		return fmt.Errorf("validation failed with %d errors", len(result.Errors))
	}

	return nil
}

func runExport(specFile, format, output string) error {
	// Load the spec file
	data, err := os.ReadFile(specFile)
	if err != nil {
		return fmt.Errorf("failed to read spec file: %w", err)
	}

	// Parse the spec
	var doc spec.OpenAPI
	if strings.HasSuffix(specFile, ".json") {
		if err := json.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("failed to parse spec: %w", err)
		}
	} else {
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("failed to parse spec: %w", err)
		}
	}

	var outputData []byte

	switch strings.ToLower(format) {
	case "postman":
		collection := export.ToPostman(&doc)
		outputData, err = collection.ToJSON()
		if err != nil {
			return fmt.Errorf("failed to generate Postman collection: %w", err)
		}
		if output == "" {
			output = "postman_collection.json"
		}

	case "typescript", "ts":
		generator := export.NewTypeScriptGenerator(&doc)
		outputData = []byte(generator.Generate())
		if output == "" {
			output = "types.ts"
		}

	default:
		return fmt.Errorf("unknown export format: %s (supported: postman, typescript)", format)
	}

	if err := os.WriteFile(output, outputData, 0644); err != nil {
		return fmt.Errorf("failed to write output: %w", err)
	}

	fmt.Printf("Exported to %s\n", output)
	return nil
}

func runMigrate(from string, packages []string) error {
	fmt.Printf("Migrating from %s...\n", from)

	// Get working directory
	wd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("failed to get working directory: %w", err)
	}

	switch strings.ToLower(from) {
	case "swaggo", "swag":
		migrator := migrate.NewSwaggoMigrator(wd)
		report, err := migrator.Migrate()
		if err != nil {
			return fmt.Errorf("migration failed: %w", err)
		}

		// Print report
		fmt.Println()
		fmt.Println(migrator.GenerateReport())

		// Write config file
		configPath := "gospec.yaml"
		if _, err := os.Stat(configPath); err == nil {
			fmt.Printf("Warning: %s already exists. Generated config saved to gospec.migrated.yaml\n", configPath)
			configPath = "gospec.migrated.yaml"
		}

		if err := os.WriteFile(configPath, []byte(report.GeneratedConfig), 0644); err != nil {
			return fmt.Errorf("failed to write config: %w", err)
		}

		fmt.Printf("\nGenerated configuration: %s\n", configPath)
		fmt.Println("\nNote: GoSpec supports swaggo annotations directly.")
		fmt.Println("Your existing @param, @success, etc. comments will work without changes.")

		return nil

	default:
		return fmt.Errorf("unsupported migration source: %s (supported: swaggo)", from)
	}
}

func runInit(cmd *cobra.Command) error {
	// Check if config already exists
	for _, name := range []string{"gospec.yaml", "gospec.yml"} {
		if _, err := os.Stat(name); err == nil {
			return fmt.Errorf("%s already exists", name)
		}
	}

	title, _ := cmd.Flags().GetString("title")
	version, _ := cmd.Flags().GetString("version")
	description, _ := cmd.Flags().GetString("description")

	configTemplate := `# GoSpec Configuration
# Documentation: https://github.com/bitnob/gospec

version: "1"

# Input packages to analyze
input:
  packages:
    - ./...
  exclude:
    - "*_test.go"
    - "vendor/*"
    - "mocks/*"

# OpenAPI info section
info:
  title: "%s"
  version: "%s"
  description: "%s"
  # contact:
  #   name: API Support
  #   email: support@example.com
  # license:
  #   name: MIT
  #   url: https://opensource.org/licenses/MIT

# API servers
servers:
  - url: http://localhost:8080
    description: Development
  # - url: https://api.example.com
  #   description: Production

# Security schemes
security:
  # bearerAuth:
  #   type: http
  #   scheme: bearer
  #   bearerFormat: JWT
  # apiKey:
  #   type: apiKey
  #   in: header
  #   name: X-API-Key

# Documentation output settings
docs:
  output: ./docs
  # logo: ./assets/logo.svg
  # favicon: ./assets/favicon.ico
  # colors:
  #   primary: "#6366f1"
  #   background: "#ffffff"
  # customCss: ./assets/custom.css

# Code sample configuration
samples:
  languages:
    - curl
    - go
    - javascript
    - python

# Output file paths
output:
  openapi: openapi.yaml
  # postman: postman_collection.json
  # typescript: types.ts
`

	content := fmt.Sprintf(configTemplate, title, version, description)

	if err := os.WriteFile("gospec.yaml", []byte(content), 0644); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	fmt.Println("Created gospec.yaml")
	fmt.Println("\nNext steps:")
	fmt.Println("  1. Edit gospec.yaml to configure your API")
	fmt.Println("  2. Run 'gospec generate ./...' to generate OpenAPI spec")
	fmt.Println("  3. Run 'gospec docs ./...' to generate documentation")

	return nil
}
