package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nais/naistrix/clidoc"
)

func TestGenerateJSON(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "export")
	if err := generate(dir, "json"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "cli.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc clidoc.Document
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.SchemaVersion != clidoc.SchemaVersion || doc.Name != "nais" || len(doc.Commands) == 0 || len(doc.Configuration.Keys) == 0 {
		t.Fatal("expected a versioned CLI export with commands and configuration keys")
	}
}

func TestGenerateJekyllPages(t *testing.T) {
	dir := t.TempDir()
	if err := generate(dir, "markdown"); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{
		"configuration.md":      "## Configuration keys",
		"nais_secret.md":        "[nais secret create](nais_secret_create)",
		"nais_secret_create.md": "parent: nais secret",
	} {
		page, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(page), want) {
			t.Errorf("%s is missing %q", file, want)
		}
	}
}
