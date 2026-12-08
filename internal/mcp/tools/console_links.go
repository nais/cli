package tools

import (
	"net/url"
	"slices"

	"github.com/nais/cli/internal/vulnerability"
)

type consoleLinks struct {
	baseURL string
}

func (c consoleLinks) workloadVulnerabilities(team string, workload VulnerabilityWorkload) string {
	kind, ok := consoleWorkloadKind(workload.Kind)
	if !ok {
		return ""
	}
	return c.page("team", team, workload.Environment, kind, workload.Name, "vulnerabilities")
}

func (c consoleLinks) teamVulnerability(team, identifier string) string {
	return c.page("team", team, "vulnerabilities", identifier)
}

func (c consoleLinks) page(segments ...string) string {
	if c.baseURL == "" || slices.Contains(segments, "") {
		return ""
	}
	link, err := url.JoinPath(c.baseURL, segments...)
	if err != nil {
		return ""
	}
	return link
}

func consoleWorkloadKind(kind vulnerability.WorkloadKind) (string, bool) {
	switch kind {
	case vulnerability.WorkloadApplication:
		return "app", true
	case vulnerability.WorkloadJob:
		return "job", true
	default:
		return "", false
	}
}
