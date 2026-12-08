package tools

import (
	"regexp"
	"strings"
)

func suppressionCommand(f FindingReportDetails) string {
	target := strings.Join([]string{
		shellQuote(f.Identifier), shellQuote(f.WorkloadName),
		"-t", shellQuote(f.Team), "-e", shellQuote(f.Environment), "--package", shellQuote(f.PackageKey),
	}, " ")
	if f.Suppression != nil {
		return "nais vulnerability unsuppress " + target
	}
	return "nais vulnerability suppress " + target + " --state STATE --reason 'REASON'"
}

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9._:/@%+=,-]+$`)

func shellQuote(s string) string {
	if shellSafe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
