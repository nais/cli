# Nais MCP Server

The Nais MCP (Model Context Protocol) server allows LLMs and AI assistants to interact with the Nais platform. It provides dynamic access to the Nais GraphQL API through schema exploration and query execution tools.

## Quick Start

### Installation

Ensure you're authenticated with the Nais CLI:

```bash
nais login -n
```

### Configuration

Add to your MCP settings file:

**GitHub Copilot CLI** (`~/.mcp/config.json`):
```json
{
  "mcpServers": {
    "nais": {
      "command": "nais",
      "args": ["alpha", "mcp", "serve"],
			"tools": ["*"]
    }
  }
}
```

**Zed** (`~/.config/zed/settings.json`):
```json
{
  "context_servers": {
    "nais": {
      "enabled": true,
      "command": "nais",
      "args": ["alpha", "mcp", "serve"]
    }
  }
}
```

**VS Code** (with Cline extension):

1. Open the command palette
2. Select "MCP: Add Server..."
3. Select "Command (stdio)"
4. Insert `nais` in the command input and press Enter
5. Insert `alpha mcp serve` in the args input and press Enter
6. When prompted for a name, insert `nais`
7. Select if you want to add it as a Global or Workspace MCP server

**IntelliJ IDEA** (with GitHub Copilot):

See [GitHub Copilot MCP documentation](https://docs.github.com/en/copilot/how-tos/provide-context/use-mcp/extend-copilot-chat-with-mcp?tool=jetbrains) for setup instructions.

Local server configuration:
```json
{
  "servers": {
    "nais": {
      "command": "nais",
      "args": [
        "alpha",
        "mcp",
        "serve"
      ]
    }
  }
}
```

## Available Tools

### Context & Execution
- `get_nais_context` - Get current user, teams, and console URL patterns
- `execute_graphql` - Execute GraphQL queries against the Nais API
- `validate_graphql` - Validate a GraphQL query without executing it

### Vulnerability Remediation
- `get_workload_vulnerability_report` - Start here when asked to fix or investigate vulnerabilities. Returns a compact package-grouped overview for an application or job.
- `get_workload_vulnerability_status` - After deploy, check the intended new digest and scan readiness without fetching individual findings.

```json
{
  "team": "nais",
  "name": "oracleverk"
}
```

Optionally set `kind` to `application` or `job`, or filter with
`"environments": ["prod-gcp"]`. If both workload kinds match, the tool requires
an explicit `kind` rather than choosing a target.

The report retrieves every finding page, but by default returns only an overview
per installed package PURL: finding counts, distinct vulnerability counts with a
severity breakdown, reported fix versions, counts without known fixes and counts
with suppressions. `findings`, `suppressed` and `without_known_fix` count
image/PURL/vulnerability occurrences, deduplicated across workloads sharing an
image. `unique_vulnerability_count` and `by_severity` count distinct
vulnerability identifiers, each at the highest severity seen, so `by_severity`
sums to `unique_vulnerability_count`, not `findings`. A package's suppression count means suppression in
at least one selected workload, not all. Reported fix versions may
span release branches; the tool does not pick an upgrade by string ordering.

Set `"include_details": true` when individual advisories, EPSS/known-exploited signals or suppression
reasons are needed. This adds full findings alongside the same package overview.

Image digests, per-workload coverage and overview counts, and latest deployment
metadata are included in either mode. Both overview and finding reads include
suppressions by default (`include_suppressed: true`). Set `suppressed` to `exclude`
or `only` to change both selections. `only` also returns `suppressed_filter: "ONLY"`;
`include_suppressed: true` alone does not distinguish all findings from only
assessed findings. Detailed findings retain
team/environment/workload/image/package identity and each workload's assessment.
Shared images are grouped by image name and digest,
falling back to name and tag with a warning when the digest is unavailable.
For such a tag-only workload, findings must all belong to one image digest: the
digest from matching scanned coverage when there is one, otherwise the first
finding's digest. The workload's warning names the scanned digest when coverage
provides it. If the tag moves while the report is read, it fails and asks
for a retry instead of mixing images.
If scanned coverage describes a different image, that workload gets a warning
and no findings.
Finding fetches check workload and image identity on every page, including empty
pages. The selected workloads and images are checked again before returning.
Detected changes fail the report; these checks are not an atomic snapshot.

The report accepts `severities`, `package` (PURL or package key), `package_type`,
`only_with_fix` and `only_known_exploited`. These filters apply to overview counts,
package summaries and details, not scan coverage. `labels` accepts `KEY=VALUE`
strings and narrows the selected workloads. All labels must match.

Each workload's `overview.facets` contains `counts_by_severity`,
`fixable_findings`, `known_exploited_findings` and `package_types` (`value`/`count`).
These count workload/package/vulnerability occurrences over the full filtered
selection, regardless of pagination or `include_details`. They use the same
filters as the overview, including suppression and the selected `package_type`.
Existing `overview.counts_by_severity` still counts unique vulnerabilities.
Facets are workload scoped, not deduplicated across workloads sharing an image.
The status tool does not fetch facets.

CLI `vulns summary` includes finding facets alongside unique counts.
`vulns list summary` uses the finding-based table without an extra flag.
JSON includes unique vulnerability counts and a separate `facets` object.
With `--package` or `--package-type`, the workload table hides rows with zero
matching findings. Without a package filter, it still shows all workloads.
JSON retains all selected workloads and their scan coverage.
`list all` and `search` JSON are unchanged.

Compare deployed versions with the current source and build configuration before
upgrading: source may already be fixed and only need a rebuild/deploy. Latest
deployment metadata is not proof of the scanned image's source commit. A complete
report means all pages were retrieved, not that scanning is current or the image
is vulnerability-free. Non-SCANNED coverage and scan errors produce warnings.
SCANNED can retain previous findings after a failed rescan; inspect `coverage.error`
and `coverage.scanned_at`, not just the status.

After source changes, run project tests and relevant security analysis (for Go,
consider `govulncheck`). Check advisory preconditions and reachable vulnerable
code before claiming irrelevance. No known fix, low severity, passing tests
or no detected call path alone justifies suppression.

For post-deploy verification, call `get_workload_vulnerability_status`:

```json
{
  "team": "nais",
  "name": "oracleverk",
  "environments": ["dev-gcp", "prod-gcp"],
  "expected_digest": "sha256:<digest-from-the-new-build>"
}
```

Use the digest of the intended **new** image from the build/deploy output, not the
pre-fix report. The tool returns `digest_unavailable`, `not_deployed`, `scan_pending`,
`scan_unavailable`, `scan_error` or `scan_ready` per group. It verifies all
explicitly requested environments exist and preserves every workload's coverage,
even when images are shared. Use separate calls when environments should have
different digests.

`verified: true` means every selected workload uses the expected digest, has
matching SCANNED coverage, a nonzero successful scan timestamp and no current
scan error. SCANNED after a failed rescan returns `scan_error`, preserving the
last successful timestamp and latest error, not `verified: true`.
Coverage for a different image never verifies the expected image.

The status tool fetches neither findings nor counts. Use the report for those.
Verification does **not** mean zero vulnerabilities, no suppressions, freshness
against the latest advisory database or verified source provenance.
Two discovery passes check that selected workloads and deployed images have
not changed; the status uses the latest pass's coverage. Detected changes fail
without partial results. These checks are not an atomic snapshot.
The tool does not rescan, wait or poll. Repeat it after a reasonable delay if
the rollout or scan is pending.

For mixed states within a shared image, the group shows the first applicable
state in this order: `digest_unavailable`, `not_deployed`, `scan_error`,
`scan_unavailable`, `scan_pending`, `scan_ready`. Workload coverage and warnings
retain the other conditions; no ready workload can hide an unready one.

Both tools only read Nais data. They do not change source, build, deploy or suppress
findings. Require evidence and explicit approval for suppression. With
`include_details`, each finding has a `suppression_command`: the `nais vulnerability
suppress` command to run once the developer has approved the state and reason. `STATE` is
`not-affected` (the workload is not affected), `false-positive` (the finding is wrong) or
`accepted-risk` (the team accepts the risk). Add `--yes` when running it non-interactively,
for example from an agent or script. For a finding that already has an assessment, the
command includes `--overwrite`: with `--yes`, existing assessments are only changed when
`--overwrite` is set. `nais vulnerability suppress --help`
describes the command.

#### Major-version migration

The vulnerability CLI commands keep their names but now use findings exclusively:
`nais vulns summary`, `nais vulns list summary`, `nais vulns list all` and
`nais vulns search`. The `--summary-mode`, `--list-mode` and `--search-mode` flags
are removed. Ordering, output, team/environment, `--my-teams`, `--all-teams` and
`--references` flags remain on the commands that support them.
The commands also accept `--severity` (repeatable), `--package`, `--package-type`,
`--only-with-fix`, `--only-known-exploited`, `--label` (repeatable) and
`--suppressed=exclude|include|only`. CLI defaults to `exclude`; MCP report defaults
to `include`. JSON identifies an `only` selection with `suppressed_filter: "ONLY"`.

Scripts must migrate from legacy risk-score/SBOM summaries and CVSS-oriented
list/search records to the findings, advisory and coverage JSON fields. CLI reads
exclude suppressed findings by default; the MCP report includes them by default. These counts are not
interchangeable.

The MCP payloads no longer expose legacy image IDs/tags, SBOM summaries, priority
buckets or reported latest versions. Status returns coverage, not vulnerability
counts. Deploy the findings/coverage API contract before releasing this CLI.
Rollback uses the previous CLI release.

#### Current API gaps

The report exposes advisory aliases when available, but not withdrawal metadata
or a verified image-to-source
build relationship. The MCP does not guess these values or fetch external
advisories automatically. In particular, an unknown fix version is not evidence
that a finding is unfixable or should be suppressed. Latest deployment metadata
remains context, not image build provenance.

#### Fresh-session acceptance check

With the local MCP binary configured and an application repository open, start a
fresh agent session and ask only: "Fix vulnerabilities in this app."
Check that it calls the report tool, resolves application vs job and environments,
compares deployed packages with the checkout before editing, and requests detail
only as needed. After an approved deploy, it should check the intended new digest
using the status tool and distinguish missing/stale scan data from zero findings.
Unit tests and direct tool calls do not establish this agent-routing behavior.

### Schema Exploration
- `schema_list_types` - List all types in the API schema
- `schema_get_type` - Get details about a specific type
- `schema_list_queries` - List all available query operations
- `schema_list_mutations` - List all mutation operations (read-only server)
- `schema_get_field` - Get details about a specific field
- `schema_get_enum` - Get enum values and descriptions
- `schema_search` - Search the schema by name or description
- `schema_get_implementors` - Get types implementing an interface
- `schema_get_union_types` - Get member types of a union

## Recommended Agent Prompt

Add this to your `AGENTS.md` or system prompt to help the LLM use the Nais MCP effectively:

```markdown
You have access to the Nais MCP server for interacting with the Nais platform.

**Initial Setup:**
1. Prefer a matching task-specific tool. Infer team/name from the repository's Nais manifests; do not assume the repository name or that an "app" is an Application.
2. For vulnerability remediation or triage, start with `get_workload_vulnerability_report`; no context or schema lookup is needed when the target is known
   - Start with the compact overview; request `include_details: true` only as needed
   - After deploy, use `get_workload_vulnerability_status` with the intended new digest
3. Use `get_nais_context` when discovering accessible teams or generating console links. Ask if the target remains ambiguous.
4. For tasks without a matching tool, explore the schema (`schema_list_queries`, `schema_get_type`), construct a query and call `execute_graphql`

**Query Guidelines:**
- Use pagination with reasonable page sizes (20-50 items, max 100)
- Filter queries when possible (by team, environment, name)
- Use `__typename` for union/interface types
- Include `pageInfo { hasNextPage endCursor }` for paginated results

All MCP operations are read-only and use the user's authenticated identity. Suppression changes
only happen through the suggested CLI commands, after the developer approves them.
```

## Adding Task-Specific Tools

- Add a tool for a recurring user task, not for each API field. Keep schema exploration and `execute_graphql` as the fallback.
- Follow `registerVulnerabilityTools`: explicit registration, typed input/output and a thin handler for validation, rate limiting and client creation.
- Keep API retrieval and aggregation in ordinary functions accepting `graphql.Client`. Reuse the existing generated client and fragments for shared selections. Do not introduce a registry, workflow engine or generic pagination framework in anticipation of future tools.
- Keep tool descriptions focused on when to call the tool, its result and safety limits. Put longer examples and workflows here, not in every tool's prompt.
- Default to compact, actionable results with details on request. Fail incomplete retrieval; distinguish unavailable data from an empty result.
- Test behavior with small fakes: target selection, pagination, aggregation and failure semantics. Avoid tests that restate schemas or the MCP library's behavior.
- Keep reads separate from changes. New tools must not silently add deployment, mutation or suppression behavior.

## Command Reference

```bash
nais alpha mcp serve [flags]
```

| Flag | Default | Description |
|------|---------|-------------|
| `--transport`, `-t` | `stdio` | Transport: `stdio`, `http`, or `sse` |
| `--listen`, `-l` | `127.0.0.1:8080` | Listen address (for http/sse) |
| `--rate-limit`, `-r` | `10` | Max requests per minute (0 = unlimited) |
| `--log-file` | - | Write logs to file instead of stderr |

## Resources

The server exposes these resources:

- `nais://schema` - Complete Nais GraphQL API schema
- `nais://api-best-practices` - API usage guidelines (pagination, optimization, rate limiting)
