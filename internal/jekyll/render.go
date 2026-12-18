// Package jekyll renders CLI documentation for cli.nais.io.
package jekyll

import (
	_ "embed"
	"fmt"
	"os"
	"slices"
	"strings"
	"text/template"

	"github.com/nais/naistrix/clidoc"
)

//go:embed templates/command.md.tmpl
var commandTemplate string

//go:embed templates/configuration.md.tmpl
var configurationTemplate string

// Render writes command pages and configuration.md to dir.
func Render(doc *clidoc.Document, dir string) error {
	if doc.SchemaVersion != 1 {
		return fmt.Errorf("unsupported CLI documentation schema version: %d", doc.SchemaVersion)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("failed to create target directory %q: %w", dir, err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("failed to open root directory %q: %w", dir, err)
	}
	defer func() { _ = root.Close() }()

	tmpl, err := template.New("command").Funcs(template.FuncMap{"linkify": commandLink}).Parse(commandTemplate)
	if err != nil {
		return fmt.Errorf("failed to parse command template: %w", err)
	}
	if err := writeCommands(root, tmpl, "", activeCommands(doc.Commands)); err != nil {
		return err
	}
	config, err := template.New("configuration").Parse(configurationTemplate)
	if err != nil {
		return fmt.Errorf("failed to parse configuration template: %w", err)
	}
	return writePage(root, "configuration.md", config, struct {
		clidoc.Configuration
		ApplicationName     string
		DefaultsCommandLink string
	}{doc.Configuration, doc.Name, commandLink(doc.Configuration.DefaultsCommand)})
}

func commandLink(path string) string {
	return strings.ReplaceAll(path, " ", "_")
}

func activeCommands(commands []clidoc.Command) []clidoc.Command {
	return slices.DeleteFunc(slices.Clone(commands), func(cmd clidoc.Command) bool {
		return cmd.Deprecation != nil
	})
}

func writeCommands(root *os.Root, tmpl *template.Template, parent string, commands []clidoc.Command) error {
	for _, cmd := range commands {
		cmd.Commands = activeCommands(cmd.Commands)
		data := struct {
			clidoc.Command
			Parent      string
			AliasPrefix string
		}{cmd, parent, strings.TrimSuffix(cmd.FullName, cmd.Name)}
		if err := writePage(root, commandLink(cmd.FullName)+".md", tmpl, data); err != nil {
			return err
		}
		if err := writeCommands(root, tmpl, cmd.FullName, cmd.Commands); err != nil {
			return err
		}
	}
	return nil
}

func writePage(root *os.Root, filename string, tmpl *template.Template, data any) error {
	f, err := root.Create(filename)
	if err != nil {
		return fmt.Errorf("failed to create %q: %w", filename, err)
	}
	if err := tmpl.Execute(f, data); err != nil {
		_ = f.Close()
		return fmt.Errorf("failed to render %q: %w", filename, err)
	}
	return f.Close()
}
