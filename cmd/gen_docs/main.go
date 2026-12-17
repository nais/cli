package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/nais/cli/internal/application"
	"github.com/nais/naistrix"
)

func main() {
	outputDir := flag.String("output-dir", "docs", "Directory for the Markdown export")
	flag.Parse()

	app, _, err := application.New(os.Stdout)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if err := app.GenerateDocs(naistrix.GenerateDocsWithStrictMode(), naistrix.GenerateDocsWithTargetDir(*outputDir)); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Println("Documentation generated successfully")
}
