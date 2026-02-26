package config

import (
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Config represents the apidocs configuration
type Config struct {
	Version string `yaml:"version"`

	// Input configuration
	Input InputConfig `yaml:"input"`

	// OpenAPI metadata
	Info InfoConfig `yaml:"info"`

	// Server configuration
	Servers []ServerConfig `yaml:"servers"`

	// Security schemes
	Security map[string]SecurityScheme `yaml:"security"`

	// Documentation output
	Docs DocsConfig `yaml:"docs"`

	// Portal configuration
	Portal PortalConfig `yaml:"portal"`

	// Code samples
	Samples SamplesConfig `yaml:"samples"`

	// Output formats
	Output OutputConfig `yaml:"output"`
}

// InputConfig configures which packages to analyze
type InputConfig struct {
	Packages []string `yaml:"packages"`
	Exclude  []string `yaml:"exclude"`
}

// InfoConfig contains OpenAPI info section
type InfoConfig struct {
	Title       string        `yaml:"title"`
	Version     string        `yaml:"version"`
	Description string        `yaml:"description"`
	Contact     ContactConfig `yaml:"contact"`
	License     LicenseConfig `yaml:"license"`
}

// ContactConfig contains contact information
type ContactConfig struct {
	Name  string `yaml:"name"`
	Email string `yaml:"email"`
	URL   string `yaml:"url"`
}

// LicenseConfig contains license information
type LicenseConfig struct {
	Name string `yaml:"name"`
	URL  string `yaml:"url"`
}

// ServerConfig defines an API server
type ServerConfig struct {
	URL         string `yaml:"url"`
	Description string `yaml:"description"`
}

// SecurityScheme defines an authentication scheme
type SecurityScheme struct {
	Type         string `yaml:"type"`
	Scheme       string `yaml:"scheme,omitempty"`
	BearerFormat string `yaml:"bearerFormat,omitempty"`
	In           string `yaml:"in,omitempty"`
	Name         string `yaml:"name,omitempty"`
}

// DocsConfig configures documentation generation
type DocsConfig struct {
	Theme     string       `yaml:"theme"`
	Output    string       `yaml:"output"`
	Logo      string       `yaml:"logo"`
	Favicon   string       `yaml:"favicon"`
	Colors    ColorsConfig `yaml:"colors"`
	CustomCSS string       `yaml:"customCss"`
}

// ColorsConfig defines the color scheme
type ColorsConfig struct {
	Primary    string `yaml:"primary"`
	Background string `yaml:"background"`
}

// PortalConfig configures developer portal generation
type PortalConfig struct {
	Enabled   bool            `yaml:"enabled"`
	Output    string          `yaml:"output"`
	Guides    []GuideConfig   `yaml:"guides"`
	Changelog ChangelogConfig `yaml:"changelog"`
}

// GuideConfig defines a documentation guide
type GuideConfig struct {
	Title string `yaml:"title"`
	Path  string `yaml:"path"`
}

// ChangelogConfig configures changelog generation
type ChangelogConfig struct {
	Enabled bool   `yaml:"enabled"`
	Source  string `yaml:"source"`
}

// SamplesConfig configures code sample generation
type SamplesConfig struct {
	Languages      []string `yaml:"languages"`
	Authentication []string `yaml:"authentication"`
}

// OutputConfig configures output file paths
type OutputConfig struct {
	OpenAPI    string `yaml:"openapi"`
	Postman    string `yaml:"postman"`
	TypeScript string `yaml:"typescript"`
}

// DefaultConfig returns a config with sensible defaults
func DefaultConfig() *Config {
	return &Config{
		Version: "1",
		Input: InputConfig{
			Packages: []string{"./..."},
			Exclude:  []string{"*_test.go", "vendor/*"},
		},
		Info: InfoConfig{
			Title:   "API Documentation",
			Version: "1.0.0",
		},
		Docs: DocsConfig{
			Theme:  "scalar",
			Output: "./docs",
		},
		Output: OutputConfig{
			OpenAPI: "openapi.yaml",
		},
		Samples: SamplesConfig{
			Languages: []string{"curl", "go", "javascript", "python"},
		},
	}
}

// Load reads configuration from file or returns defaults
func Load(path string) (*Config, error) {
	cfg := DefaultConfig()

	if path == "" {
		// Try default locations
		for _, name := range []string{"apidocs.yaml", "apidocs.yml", ".apidocs.yaml", ".apidocs.yml"} {
			if _, err := os.Stat(name); err == nil {
				path = name
				break
			}
		}
	}

	if path == "" {
		return cfg, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}

	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	// Resolve relative paths
	dir := filepath.Dir(path)
	cfg.resolvePaths(dir)

	return cfg, nil
}

// resolvePaths converts relative paths to absolute
func (c *Config) resolvePaths(baseDir string) {
	resolve := func(p string) string {
		if p == "" || filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(baseDir, p)
	}

	c.Docs.Output = resolve(c.Docs.Output)
	c.Docs.Logo = resolve(c.Docs.Logo)
	c.Docs.Favicon = resolve(c.Docs.Favicon)
	c.Docs.CustomCSS = resolve(c.Docs.CustomCSS)
	c.Portal.Output = resolve(c.Portal.Output)
	c.Output.OpenAPI = resolve(c.Output.OpenAPI)
	c.Output.Postman = resolve(c.Output.Postman)
	c.Output.TypeScript = resolve(c.Output.TypeScript)

	for i := range c.Portal.Guides {
		c.Portal.Guides[i].Path = resolve(c.Portal.Guides[i].Path)
	}
}

// Save writes configuration to a file
func (c *Config) Save(path string) error {
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}
