package main

import (
	"fmt"
	"os"

	"github.com/bitnob/gospec/internal/config"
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

			return runGenerate(cfg, args)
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

			return runDocs(cfg, args)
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

// Command implementations (stubs for now)

func runGenerate(cfg *config.Config, packages []string) error {
	fmt.Printf("Generating OpenAPI spec from %v...\n", packages)
	fmt.Printf("Output: %s\n", cfg.Output.OpenAPI)
	// TODO: Implement analyzer
	return nil
}

func runDocs(cfg *config.Config, packages []string) error {
	fmt.Printf("Generating documentation from %v...\n", packages)
	fmt.Printf("Theme: %s\n", cfg.Docs.Theme)
	fmt.Printf("Output: %s\n", cfg.Docs.Output)
	// TODO: Implement docs generator
	return nil
}

func runServe(cfg *config.Config, packages []string, port int, hotReload bool) error {
	fmt.Printf("Starting server on port %d...\n", port)
	fmt.Printf("Hot reload: %v\n", hotReload)
	// TODO: Implement dev server
	return nil
}

func runValidate(specFile string) error {
	fmt.Printf("Validating %s...\n", specFile)
	// TODO: Implement validator
	return nil
}

func runMigrate(from string, packages []string) error {
	fmt.Printf("Migrating from %s...\n", from)
	// TODO: Implement migrator
	return nil
}
