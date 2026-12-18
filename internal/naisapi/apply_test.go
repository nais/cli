package naisapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestApplyHTTPError(t *testing.T) {
	const badRequest = "apply failed with HTTP 400 Bad Request"
	const disallowed = badRequest + ": disallowed resource types"

	for _, tt := range []struct {
		name string
		body string
		want string
	}{
		{
			name: "disallowed resource",
			body: `{"error":"disallowed resource types: resources[0]: monitoring.coreos.com/v1alpha1/ScrapeConfig is not an allowed resource type"}`,
			want: disallowed,
		},
		{
			name: "disallowed resource with extra detail",
			body: `{"error":"disallowed resource types: resources[0]: sensitive-value\u001b[31m"}`,
			want: disallowed,
		},
		{
			name: "another summary and multiple resource details",
			body: `{"error":"invalid resources: resources[12]: sensitive-value, resources[13]: another-value"}`,
			want: badRequest + ": invalid resources",
		},
		{
			name: "control character in summary",
			body: `{"error":"invalid\u001b[31m resources: resources[0]: sensitive-value"}`,
			want: badRequest,
		},
		{
			name: "non-resource error with multiple colons",
			body: `{"error":"invalid manifest value: field: sensitive-value"}`,
			want: badRequest + ": invalid manifest value",
		},
		{
			name: "no colon",
			body: `{"error":"invalid manifest value"}`,
			want: badRequest,
		},
		{
			name: "empty summary",
			body: `{"error":" : sensitive-value"}`,
			want: badRequest,
		},
		{
			name: "plain text",
			body: "disallowed resource types: resources[0]: sensitive-value",
			want: badRequest,
		},
		{
			name: "oversized JSON error",
			body: `{"error":"disallowed resource types: resources[0]: ` + strings.Repeat("a", 4<<10) + `"}`,
			want: badRequest,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := applyHTTPError(http.StatusBadRequest, strings.NewReader(tt.body)).Error(); got != tt.want {
				t.Errorf("applyHTTPError() = %q, want %q", got, tt.want)
			}
		})
	}
}
