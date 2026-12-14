package cloudsql

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nais/cli/internal/cloudsql/command/flag"
	"github.com/nais/cli/internal/naisapi/gql"
	"github.com/nais/naistrix"
)

func TestSecretAccessAuditReason(t *testing.T) {
	const stop = "test stops after audited request"
	for _, tt := range []struct {
		name, reason, wantReason, wantError string
		run                                 func(context.Context, *flag.CloudSQL, *naistrix.OutputWriter) error
	}{
		{
			name:       "prepare uses a built-in reason without a flag",
			wantReason: "nais cloudsql prepare: Preparing database for IAM user access",
			wantError:  stop,
			run: func(ctx context.Context, fl *flag.CloudSQL, out *naistrix.OutputWriter) error {
				return PrepareAccess(ctx, "app", "team", "dev", &flag.Prepare{CloudSQL: fl}, out)
			},
		},
		{
			name:      "psql still requires a reason",
			wantError: "use --reason flag",
			run: func(ctx context.Context, fl *flag.CloudSQL, out *naistrix.OutputWriter) error {
				return RunPSQL(ctx, "app", "team", "dev", &flag.Psql{CloudSQL: fl}, out)
			},
		},
		{
			name:       "psql includes the user's reason",
			reason:     "Investigating issue",
			wantReason: "nais cloudsql psql: Investigating issue",
			wantError:  stop,
			run: func(ctx context.Context, fl *flag.CloudSQL, out *naistrix.OutputWriter) error {
				return RunPSQL(ctx, "app", "team", "dev", &flag.Psql{CloudSQL: fl}, out)
			},
		},
		{
			name:       "proxy includes the user's reason",
			reason:     "Checking database connectivity",
			wantReason: "nais cloudsql proxy: Checking database connectivity",
			wantError:  stop,
			run: func(ctx context.Context, fl *flag.CloudSQL, out *naistrix.OutputWriter) error {
				return RunProxy(ctx, "app", "team", "dev", &flag.Proxy{CloudSQL: fl}, out)
			},
		},
		{
			name:      "command prefix does not count toward the minimum length",
			reason:    "short",
			wantError: "reason must be at least 10 characters",
			run: func(ctx context.Context, fl *flag.CloudSQL, out *naistrix.OutputWriter) error {
				return RunProxy(ctx, "app", "team", "dev", &flag.Proxy{CloudSQL: fl}, out)
			},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request struct {
					OperationName string `json:"operationName"`
					Variables     struct {
						Input gql.ViewSecretValuesInput `json:"input"`
					} `json:"variables"`
				}
				if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
					t.Errorf("decoding request: %v", err)
				}
				if tt.wantReason == "" {
					t.Error("invalid reason should not reach the API")
				}
				if request.OperationName != "ViewSecretValues" {
					t.Errorf("operation = %q, want ViewSecretValues", request.OperationName)
				}
				if got := request.Variables.Input.Reason; got != tt.wantReason {
					t.Errorf("audit reason = %q, want %q", got, tt.wantReason)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"errors":[{"message":"`+stop+`"}]}`)
			}))
			defer server.Close()
			t.Setenv("NAIS_API_LOCAL_HOST", strings.TrimPrefix(server.URL, "http://"))

			out := naistrix.NewOutputWriter(io.Discard, io.Discard, new(naistrix.Count))
			if err := tt.run(t.Context(), &flag.CloudSQL{Reason: tt.reason}, out); err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Errorf("error = %v, want %q", err, tt.wantError)
			}
		})
	}
}
