#!/usr/bin/env bash
#MISE description="Generate the CLI documentation archive"
#USAGE flag "--output-dir <dir>" help="Destination directory" default="dist"
set -euo pipefail

output_dir="${usage_output_dir:?}"
mkdir -p "$output_dir"
work=$(mktemp -d "$output_dir/.cli-docs.XXXXXX")
trap 'rm -rf -- "$work"' EXIT

go run ./cmd/gen_docs -format json -output-dir "$work"
cp docs/_index.md docs/_configuration.md "$work/"
tar -czf "$work/cli-docs.tar.gz" -C "$work" cli.json _index.md _configuration.md
mv "$work/cli-docs.tar.gz" "$output_dir/cli-docs.tar.gz"
