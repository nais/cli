package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateJekyllPages(t *testing.T) {
	dir := t.TempDir()
	if err := generate(dir); err != nil {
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
