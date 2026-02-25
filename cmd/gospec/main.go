package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bitnob/gospec/internal/config"
	"github.com/bitnob/gospec/pkg/analyzer"
	"github.com/bitnob/gospec/pkg/analyzer/router"
	"github.com/bitnob/gospec/pkg/spec"
	"github.com/spf13/cobra"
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
		generateCmd(),
		docsCmd(),
		serveCmd(),
		validateCmd(),
		migrateCmd(),
	)

	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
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

func migrateCmd() *cobra.Command {
	var from string

	cmd := &cobra.Command{
		Use:   "migrate [packages...]",
		Short: "Migrate from another documentation tool",
		Long:  `Converts comments from swaggo or other tools to GoSpec format.`,
		Example: `  gospec migrate --from swaggo ./...`,
		Args: cobra.MinimumNArgs(1),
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
	// First generate the spec
	if err := runGenerate(cfg, packages, verbose); err != nil {
		return err
	}

	fmt.Printf("\nGenerating documentation...\n")
	fmt.Printf("  Theme: %s\n", cfg.Docs.Theme)
	fmt.Printf("  Output: %s\n", cfg.Docs.Output)

	// TODO: Implement theme rendering
	fmt.Println("\n(Theme rendering not yet implemented)")

	return nil
}

func runServe(cfg *config.Config, packages []string, port int, hotReload bool) error {
	fmt.Printf("Starting development server...\n")
	fmt.Printf("  Port: %d\n", port)
	fmt.Printf("  Hot reload: %v\n", hotReload)
	fmt.Printf("  Packages: %v\n", packages)

	// TODO: Implement dev server with file watching
	fmt.Println("\n(Development server not yet implemented)")

	return nil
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

func runMigrate(from string, packages []string) error {
	fmt.Printf("Migrating from %s...\n", from)
	fmt.Printf("  Packages: %v\n", packages)

	// TODO: Implement comment migration
	fmt.Println("\n(Migration not yet implemented)")

	return nil
}
