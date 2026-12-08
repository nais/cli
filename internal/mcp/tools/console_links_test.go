package tools

import (
	"testing"

	"github.com/nais/cli/internal/vulnerability"
)

func TestConsoleLinks(t *testing.T) {
	console := consoleLinks{baseURL: "https://console.example.com/"}
	app := VulnerabilityWorkload{Kind: vulnerability.WorkloadApplication, Name: "my app", Environment: "dev"}
	job := VulnerabilityWorkload{Kind: vulnerability.WorkloadJob, Name: "batch", Environment: "prod"}

	for name, tc := range map[string]struct{ got, want string }{
		"application":    {console.workloadVulnerabilities("team", app), "https://console.example.com/team/team/dev/app/my%20app/vulnerabilities"},
		"job":            {console.workloadVulnerabilities("team", job), "https://console.example.com/team/team/prod/job/batch/vulnerabilities"},
		"vulnerability":  {console.teamVulnerability("team", "CVE-2026-1"), "https://console.example.com/team/team/vulnerabilities/CVE-2026-1"},
		"no console":     {consoleLinks{}.workloadVulnerabilities("team", app), ""},
		"unknown kind":   {console.workloadVulnerabilities("team", VulnerabilityWorkload{Name: "x", Environment: "dev"}), ""},
		"no identifier":  {console.teamVulnerability("team", ""), ""},
		"no environment": {console.workloadVulnerabilities("team", VulnerabilityWorkload{Kind: vulnerability.WorkloadJob, Name: "x"}), ""},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: got %q, want %q", name, tc.got, tc.want)
		}
	}
}
