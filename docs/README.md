# Nais CLI manual

This directory contains files related to the [Nais CLI manual](https://cli.nais.io).

The manual is generated from Markdown files in this directory and is available in the Nais CLI documentation. All generated files are ignored by git, and is generated in a GitHub workflow. You can still generate and view the Markdown files locally by running the following command:

```bash
mise run generate:docs-jekyll
```

Command pages are generated into `_commands/`, a Jekyll collection displayed under the **Commands** heading in the sidebar. Configuration remains a regular page above the collection. Collection permalinks preserve the existing command URLs.

`cmd/gen_docs` reads command and configuration metadata from `app.Documentation()`
and renders the pages using the templates in `internal/jekyll/templates/`.

### Export command and configuration metadata

From the repository root, run this command to write `cli.json` to a temporary directory:

```bash
dir=$(mktemp -d)
go run ./cmd/gen_docs -format json -output-dir "$dir"
```

### Archive documentation sources

Stable releases include `cli-docs.tar.gz` with `cli.json`, the landing page
(`_index.md`) and the configuration introduction (`_configuration.md`).
Run `mise run generate:docs` to create the archive in `dist/`.

### Preview the manual

You can view the generated HTML documentation locally by using [Jekyll](https://jekyllrb.com/). When installed, run the following commands in this directory:

```bash
mise run generate:docs-jekyll # Generate the Markdown files
bundle install # Install dependencies from Gemfile
bundle exec jekyll serve # Start the Jekyll server
```

There is also a mise task that does all this in one go:

```bash
mise run docs
```

The command will serve the generated docs on http://localhost:4000.
