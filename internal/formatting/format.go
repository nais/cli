package formatting

import (
	"fmt"

	"github.com/nais/cli/internal/naisapi/gql"
)

func ColoredSeverityString(s string, severity gql.Severity) string {
	level := "info"

	switch severity {
	case gql.SeverityCritical:
		level = "error"
	case gql.SeverityWarning:
		level = "warn"
	}

	return fmt.Sprintf("<%v>%v</%v>", level, s, level)
}

func ColoredVulnerabilitySeverityString(s string, severity gql.VulnerabilitySeverity) string {
	var level string
	switch severity {
	case gql.VulnerabilitySeverityCritical:
		level = "error"
	case gql.VulnerabilitySeverityHigh:
		level = "warn"
	case gql.VulnerabilitySeverityMedium:
		level = "info"
	default:
		return s
	}
	return fmt.Sprintf("<%s>%s</%s>", level, s, level)
}
