package command

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nais/cli/internal/flags"
	"github.com/nais/cli/internal/naisapi/gql"
	"github.com/nais/cli/internal/postgres"
	"github.com/nais/naistrix"
)

const completedBackup = `{"name":"orders-backup","sourcePostgres":"orders","phase":"COMPLETED","retentionDays":30,"createdAt":"2026-11-20T10:00:00Z","completedAt":"2026-11-20T10:05:00Z","expiresAt":"2099-01-01T00:00:00Z","sizeBytes":75000000,"majorVersion":"18","diskSize":"20Gi","errorMessage":null,"teamEnvironment":{"environment":{"name":"dev-gcp"}}}`

const backupObjectContent = "backup bytes"

type backupAPI struct {
	operations     []string
	variables      map[string]map[string]any
	objectRequests int
}

func runBackupCommand(t *testing.T, backup string, args ...string) (*backupAPI, string, error) {
	t.Helper()
	stdin, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stdin
	os.Stdin = stdin
	t.Cleanup(func() { os.Stdin = previous; _ = stdin.Close() })
	api := &backupAPI{variables: map[string]map[string]any{}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			api.objectRequests++
			_, _ = w.Write([]byte(backupObjectContent))
			return
		}
		var request struct {
			OperationName string         `json:"operationName"`
			Variables     map[string]any `json:"variables"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("decoding request: %v", err)
		}
		api.operations = append(api.operations, request.OperationName)
		api.variables[request.OperationName] = request.Variables
		w.Header().Set("Content-Type", "application/json")
		switch request.OperationName {
		case "GetTeamPostgreses":
			_, _ = w.Write([]byte(`{"data":{"team":{"postgreses":{"nodes":[{"name":"orders","teamEnvironment":{"environment":{"name":"dev-gcp"}}}],"pageInfo":{"hasNextPage":false}}}}}`))
		case "GetTeamPostgresBackups":
			_, _ = w.Write([]byte(`{"data":{"team":{"postgresBackups":{"nodes":[` + backup + `],"pageInfo":{"hasNextPage":false}}}}}`))
		case "GetPostgresBackup":
			_, _ = w.Write([]byte(`{"data":{"team":{"environment":{"postgresBackup":` + backup + `}}}}`))
		case "CreatePostgresBackup":
			_, _ = w.Write([]byte(`{"data":{"createPostgresBackup":{"backup":` + backup + `}}}`))
		case "CreatePostgresBackupDownload":
			sum := sha256.Sum256([]byte(backupObjectContent))
			file := func(key string) string {
				return fmt.Sprintf(`{"key":%q,"url":"http://%s/objects/%s","sizeBytes":%d,"sha256":%q}`, key, r.Host, key, len(backupObjectContent), hex.EncodeToString(sum[:]))
			}
			_, _ = w.Write([]byte(`{"data":{"createPostgresBackupDownload":{"backup":{"name":"orders-backup"},"expiresAt":"2099-01-01T00:00:00Z","files":[` +
				file("pg-orders-main/base/1/data.tar.lz4") + `,` + file("nais-backup.json") + `]}}}`))
		case "DeletePostgresBackup":
			_, _ = w.Write([]byte(`{"data":{"deletePostgresBackup":{"deletionRequested":true}}}`))
		case "CreatePostgres":
			_, _ = w.Write([]byte(`{"data":{"createPostgres":{"postgres":{"name":"orders-restored"}}}}`))
		default:
			t.Errorf("unexpected operation %s", request.OperationName)
		}
	}))
	defer server.Close()
	t.Setenv("NAIS_API_LOCAL_HOST", strings.TrimPrefix(server.URL, "http://"))
	t.Setenv("HOME", t.TempDir())
	config := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(config, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	app, global, err := naistrix.NewApplication("postgres-backup-test", "Test Postgres backups", "test", naistrix.ApplicationWithWriter(&out))
	if err != nil {
		t.Fatal(err)
	}
	additional := &flags.AdditionalFlags{}
	if err := app.AddGlobalFlags(additional); err != nil {
		t.Fatal(err)
	}
	if err := app.AddCommand(Postgres(&flags.GlobalFlags{GlobalFlags: global, AdditionalFlags: additional})); err != nil {
		t.Fatal(err)
	}
	err = app.Run(naistrix.RunWithArgs(append([]string{"--config", config, "--no-colors", "postgres", "backup"}, args...)))
	return api, out.String(), err
}

func (a *backupAPI) called(operation string) bool {
	_, ok := a.variables[operation]
	return ok
}

func TestBackupList(t *testing.T) {
	api, out, err := runBackupCommand(t, completedBackup, "list", "-t", "my-team", "-e", "dev-gcp", "--postgres", "orders")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"orders-backup", "dev-gcp", "completed", "71.5 MiB"} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q does not contain %q", out, want)
		}
	}
	filter, _ := api.variables["GetTeamPostgresBackups"]["filter"].(map[string]any)
	if filter["sourcePostgres"] != "orders" || len(filter["environments"].([]any)) != 1 {
		t.Errorf("filter = %v", filter)
	}
}

func TestBackupCreate(t *testing.T) {
	for _, tt := range []struct {
		name      string
		args      []string
		wantError string
		check     func(t *testing.T, input map[string]any)
	}{
		{
			name: "defaults name and leaves retention to the API",
			check: func(t *testing.T, input map[string]any) {
				if !strings.HasPrefix(input["name"].(string), "orders-") || input["sourcePostgres"] != "orders" || input["environmentName"] != "dev-gcp" || input["teamSlug"] != "my-team" {
					t.Errorf("input = %v", input)
				}
				if input["retentionDays"] != nil {
					t.Errorf("retentionDays = %v, want omitted", input["retentionDays"])
				}
			},
		},
		{
			name: "explicit name and retention are sent", args: []string{"--name", "before-migration", "--retention-days", "365"},
			check: func(t *testing.T, input map[string]any) {
				if input["name"] != "before-migration" || input["retentionDays"] != float64(365) {
					t.Errorf("input = %v", input)
				}
			},
		},
		{name: "retention out of range is rejected", args: []string{"--retention-days", "731"}, wantError: "between 1 and 730"},
		{name: "invalid name is rejected", args: []string{"--name", "Bad_Name"}, wantError: "lowercase"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api, out, err := runBackupCommand(t, completedBackup, append([]string{"create", "orders", "-t", "my-team", "-e", "dev-gcp", "--yes"}, tt.args...)...)
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("error = %v, want %q", err, tt.wantError)
				}
				if api.called("CreatePostgresBackup") {
					t.Error("rejected input must not create a backup")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			input, _ := api.variables["CreatePostgresBackup"]["input"].(map[string]any)
			tt.check(t, input)
			if !strings.Contains(out, "nais postgres backup list --postgres orders") || !strings.HasSuffix(strings.TrimSpace(out), "-t my-team -e dev-gcp") {
				t.Errorf("output = %q", out)
			}
		})
	}
}

func TestBackupRestore(t *testing.T) {
	for _, tt := range []struct {
		name      string
		backup    string
		args      []string
		wantError string
		check     func(t *testing.T, input map[string]any)
	}{
		{
			name: "restores with the backup's version and lets the API pick defaults", backup: completedBackup,
			check: func(t *testing.T, input map[string]any) {
				if input["backupName"] != "orders-backup" || input["majorVersion"] != "18" || input["name"] != "orders-restored" || input["environmentName"] != "dev-gcp" {
					t.Errorf("input = %v", input)
				}
				for _, omitted := range []string{"highAvailability", "cpu", "memory", "diskSize", "recovery"} {
					if _, set := input[omitted]; set {
						t.Errorf("%s must be omitted", omitted)
					}
				}
			},
		},
		{
			name: "explicit overrides are sent", backup: completedBackup, args: []string{"--high-availability", "true", "--cpu", "1", "--memory", "4Gi", "--disk-size", "50Gi"},
			check: func(t *testing.T, input map[string]any) {
				if input["highAvailability"] != true || input["cpu"] != "1" || input["memory"] != "4Gi" || input["diskSize"] != "50Gi" {
					t.Errorf("input = %v", input)
				}
			},
		},
		{name: "backup in progress cannot be restored", backup: strings.Replace(completedBackup, `"COMPLETED"`, `"CREATING"`, 1), wantError: `argument "backup"`},
		{name: "expired backup cannot be restored", backup: strings.Replace(completedBackup, `"2099-01-01T00:00:00Z"`, `"2020-01-01T00:00:00Z"`, 1), wantError: `argument "backup"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			api, out, err := runBackupCommand(t, tt.backup, append([]string{"restore", "orders-backup", "orders-restored", "-t", "my-team", "--yes"}, tt.args...)...)
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) {
					t.Fatalf("error = %v, want %q", err, tt.wantError)
				}
				if api.called("CreatePostgres") {
					t.Error("unrestorable backup must not create a Postgres")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			input, _ := api.variables["CreatePostgres"]["input"].(map[string]any)
			tt.check(t, input)
			if !strings.Contains(out, "Started restoring postgres") {
				t.Errorf("output = %q", out)
			}
		})
	}
}

func TestDefaultBackupName(t *testing.T) {
	now := time.Date(2026, 11, 30, 14, 1, 0, 0, time.UTC)
	for _, tt := range []struct{ source, want string }{
		{"orders", "orders-20261130-1401"},
		{"My_DB", "my-db-20261130-1401"},
		{"---", "backup-20261130-1401"},
		{strings.Repeat("a", 70), strings.Repeat("a", 49) + "-20261130-1401"},
	} {
		if got := defaultBackupName(tt.source, now); got != tt.want {
			t.Errorf("defaultBackupName(%q) = %q, want %q", tt.source, got, tt.want)
		}
	}
}

func TestBackupDelete(t *testing.T) {
	api, out, err := runBackupCommand(t, completedBackup, "delete", "orders-backup", "-t", "my-team", "--yes")
	if err != nil {
		t.Fatal(err)
	}
	input, _ := api.variables["DeletePostgresBackup"]["input"].(map[string]any)
	if input["name"] != "orders-backup" || input["teamSlug"] != "my-team" || input["environmentName"] != "dev-gcp" {
		t.Errorf("input = %v", input)
	}
	if !strings.Contains(out, `Started deleting backup "orders-backup" in "dev-gcp"`) {
		t.Errorf("output = %q", out)
	}
}

func TestBackupDeleteWithoutConfirmationNeverDeletes(t *testing.T) {
	api, _, err := runBackupCommand(t, completedBackup, "delete", "orders-backup", "-t", "my-team", "-e", "dev-gcp")
	if err == nil {
		t.Fatal("expected deletion without --yes in a non-interactive run to fail")
	}
	if api.called("DeletePostgresBackup") {
		t.Error("unconfirmed deletion must not reach the API")
	}
}

func TestBackupNamesOffersOnlyRestorableBackupsForRestore(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	version, future, past := "18", now.Add(time.Hour), now.Add(-time.Hour)
	backups := []postgres.Backup{
		{Name: "ready", Phase: gql.PostgresBackupPhaseCompleted, MajorVersion: &version, ExpiresAt: &future},
		{Name: "creating", Phase: gql.PostgresBackupPhaseCreating},
		{Name: "expired", Phase: gql.PostgresBackupPhaseCompleted, MajorVersion: &version, ExpiresAt: &past},
		{Name: "ready", Phase: gql.PostgresBackupPhaseCompleted, MajorVersion: &version},
	}
	if got := backupNames(backups, true, now); !slices.Equal(got, []string{"ready"}) {
		t.Errorf("restore choices = %v", got)
	}
	if got := backupNames(backups, false, now); !slices.Equal(got, []string{"ready", "creating", "expired"}) {
		t.Errorf("delete choices = %v", got)
	}
}

func TestBackupDownload(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	api, out, err := runBackupCommand(t, completedBackup, "download", "orders-backup", "-t", "my-team", "--dir", dir)
	if err != nil {
		t.Fatal(err)
	}
	input, _ := api.variables["CreatePostgresBackupDownload"]["input"].(map[string]any)
	if input["name"] != "orders-backup" || input["teamSlug"] != "my-team" || input["environmentName"] != "dev-gcp" {
		t.Errorf("input = %v", input)
	}
	for _, key := range []string{"pg-orders-main/base/1/data.tar.lz4", "nais-backup.json"} {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(key)))
		if err != nil || string(got) != backupObjectContent {
			t.Errorf("%s = %q, %v", key, got, err)
		}
	}
	if !strings.Contains(out, "Downloaded 2 files and verified 0 already present files") {
		t.Errorf("output = %q", out)
	}
}

func TestBackupDownloadJSONPrintsURLsWithoutDownloading(t *testing.T) {
	api, out, err := runBackupCommand(t, completedBackup, "download", "orders-backup", "-t", "my-team", "-e", "dev-gcp", "-o", "json")
	if err != nil {
		t.Fatal(err)
	}
	var got postgres.BackupDownload
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if got.Backup != "orders-backup" || len(got.Files) != 2 || got.Files[0].URL == "" || got.Files[0].SHA256 == "" {
		t.Errorf("output = %+v", got)
	}
	if api.objectRequests != 0 {
		t.Errorf("-o json downloaded %d objects, want none", api.objectRequests)
	}
}
