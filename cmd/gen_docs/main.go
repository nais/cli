package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/nais/cli/internal/application"
	"github.com/nais/cli/internal/jekyll"
)

func main() {
	outputDir := flag.String("output-dir", "docs", "Directory for generated files")
	format := flag.String("format", "markdown", "Output format: markdown or json")
	flag.Parse()

	if err := generate(*outputDir, *format); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Documentation generated successfully")
}

func generate(dir, format string) error {
	app, _, err := application.New(os.Stdout)
	if err != nil {
		return err
	}
	doc, err := app.Documentation()
	if err != nil {
		return err
	}
	switch format {
	case "markdown":
		return jekyll.Render(doc, dir)
	case "json":
		data, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return err
		}
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, "cli.json"), append(data, '\n'), 0o600)
	default:
		return fmt.Errorf("unsupported documentation format: %q", format)
	}
}
