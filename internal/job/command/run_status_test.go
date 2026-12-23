package command

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nais/cli/internal/flags"
	"github.com/nais/naistrix"
)

func TestRunStatus(t *testing.T) {
	for _, tt := range []struct {
		name            string
		args            []string
		completion      bool
		want, wantError string
	}{
		{name: "latest run", args: []string{"batch"}, want: "new"},
		{name: "named run", args: []string{"batch", "--run-name", "old"}, want: "old"},
		{name: "reject positional run", args: []string{"batch", "old"}, wantError: "Expected exactly 1 argument"},
		{name: "complete job", args: []string{"ba"}, completion: true, want: "batch\n"},
		{name: "complete run", args: []string{"batch", "--run-name", ""}, completion: true, want: "new\nold\n"},
		{name: "complete before job", args: []string{"--run-name", ""}, completion: true, want: "Provide a job name"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					OperationName string
					Variables     struct{ Team, Env, Job, ID string }
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				switch req.OperationName {
				case "GetJobNames":
					_, _ = io.WriteString(w, `{"data":{"team":{"jobs":{"nodes":[{"name":"batch","teamEnvironment":{"environment":{"name":"dev"}}}]}}}}`)
				case "FindJobRuns":
					if v := req.Variables; v.Team != "my-team" || v.Env != "dev" || v.Job != "batch" {
						t.Errorf("unexpected run lookup: %+v", v)
					}
					_, _ = io.WriteString(w, `{"data":{"team":{"environment":{"job":{"runs":{"nodes":[{"id":"new","name":"new"},{"id":"old","name":"old"}]}}}}}}`)
				case "GetJobRunDetails":
					_, _ = fmt.Fprintf(w, `{"data":{"node":{"__typename":"JobRun","name":%q,"status":{"state":"RUNNING"},"instances":{"nodes":[]}}}}`, req.Variables.ID)
				default:
					t.Errorf("unexpected operation: %s", req.OperationName)
				}
			}))
			defer server.Close()
			t.Setenv("NAIS_API_LOCAL_HOST", strings.TrimPrefix(server.URL, "http://"))
			t.Setenv("HOME", t.TempDir())
			var output bytes.Buffer
			app, global, err := naistrix.NewApplication("test", "Job run status", "test", naistrix.ApplicationWithWriter(&output))
			if err != nil {
				t.Fatal(err)
			}
			global.Config = filepath.Join(t.TempDir(), "config.yaml")
			additional := &flags.AdditionalFlags{}
			if err := app.AddGlobalFlags(additional); err != nil {
				t.Fatal(err)
			}
			if err := app.AddCommand(Job(&flags.GlobalFlags{GlobalFlags: global, AdditionalFlags: additional})); err != nil {
				t.Fatal(err)
			}
			args := []string{"job", "run", "status", "-t", "my-team", "-e", "dev", "-o", "json"}
			if tt.completion {
				args = append([]string{"__complete"}, args...)
			}
			err = app.Run(naistrix.RunWithArgs(append(args, tt.args...)))
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Errorf("got %v, want %s", err, tt.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tt.completion {
				if !strings.Contains(output.String(), tt.want) {
					t.Errorf("completion = %q, want %q", output.String(), tt.want)
				}
				return
			}
			var status struct{ Run string }
			if err := json.Unmarshal(output.Bytes(), &status); err != nil {
				t.Fatal(err)
			}
			if status.Run != tt.want {
				t.Errorf("run = %q, want %q", status.Run, tt.want)
			}
		})
	}
}
