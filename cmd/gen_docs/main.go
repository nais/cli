package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/nais/cli/internal/application"
	"github.com/nais/cli/internal/jekyll"
)

func main() {
	outputDir := flag.String("output-dir", "docs", "Directory for the Markdown export")
	flag.Parse()

	if err := generate(*outputDir); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Documentation generated successfully")
}

func generate(dir string) error {
	app, _, err := application.New(os.Stdout)
	if err != nil {
		return err
	}
	doc, err := app.Documentation()
	if err != nil {
		return err
	}
	return jekyll.Render(doc, dir)
}
