package tools

import "testing"

func TestSuppressionCommand(t *testing.T) {
	finding := FindingReportDetails{Identifier: "CVE-2026-1", WorkloadName: "app", Team: "team", Environment: "dev", PackageKey: "pkg:maven/com.google.guava/guava"}
	if got, want := suppressionCommand(finding), "nais vulnerability suppress CVE-2026-1 app -t team -e dev --package pkg:maven/com.google.guava/guava --state STATE --reason 'REASON'"; got != want {
		t.Errorf("suppress command = %q, want %q", got, want)
	}

	finding.Suppression = &FindingReportSuppression{State: "NOT_AFFECTED"}
	finding.PackageKey = "pkg:npm/it's"
	if got, want := suppressionCommand(finding), `nais vulnerability suppress CVE-2026-1 app -t team -e dev --package 'pkg:npm/it'\''s' --state STATE --reason 'REASON'`; got != want {
		t.Errorf("suppress command for assessed finding = %q, want %q", got, want)
	}
}
