package postgres

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testBackupFiles(t *testing.T, contents map[string]string) (*httptest.Server, []*BackupDownloadFile, *int) {
	t.Helper()
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		body, ok := contents[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.Error(w, "SignatureDoesNotMatch", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	var files []*BackupDownloadFile
	for _, key := range []string{"pg-main/base/1/data.tar.lz4", "pg-main/wals/0000000100000000/000000010000000000000001.lz4", "nais-backup.json"} {
		sum := sha256.Sum256([]byte(contents[key]))
		files = append(files, &BackupDownloadFile{
			Key: key, URL: server.URL + "/" + key, SizeBytes: int64(len(contents[key])), SHA256: hex.EncodeToString(sum[:]),
		})
	}
	return server, files, &requests
}

var testBackupContents = map[string]string{
	"pg-main/base/1/data.tar.lz4":                                "base backup",
	"pg-main/wals/0000000100000000/000000010000000000000001.lz4": "wal segment",
	"nais-backup.json":                                           `{"schemaVersion":1}`,
}

func TestDownloadBackupFilesPreservesLayoutAndVerifies(t *testing.T) {
	server, files, _ := testBackupFiles(t, testBackupContents)
	dir := t.TempDir()

	var results []BackupFileResult
	if err := DownloadBackupFiles(t.Context(), server.Client(), dir, files, func(r BackupFileResult) { results = append(results, r) }); err != nil {
		t.Fatal(err)
	}
	for key, want := range testBackupContents {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(key)))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if len(results) != len(files) {
		t.Fatalf("progress reported %d files, want %d", len(results), len(files))
	}
	for _, r := range results {
		if r.Skipped {
			t.Errorf("%s reported as skipped on first download", r.File.Key)
		}
	}
}

func TestDownloadBackupFilesResumesAndReplacesCorruptFiles(t *testing.T) {
	server, files, requests := testBackupFiles(t, testBackupContents)
	dir := t.TempDir()
	if err := DownloadBackupFiles(t.Context(), server.Client(), dir, files, func(BackupFileResult) {}); err != nil {
		t.Fatal(err)
	}
	corrupt := filepath.Join(dir, "pg-main", "base", "1", "data.tar.lz4")
	if err := os.WriteFile(corrupt, []byte("base backuX"), 0o600); err != nil {
		t.Fatal(err)
	}

	*requests = 0
	skipped := map[string]bool{}
	if err := DownloadBackupFiles(t.Context(), server.Client(), dir, files, func(r BackupFileResult) { skipped[r.File.Key] = r.Skipped }); err != nil {
		t.Fatal(err)
	}
	if *requests != 1 {
		t.Errorf("resumed download made %d requests, want 1 for the corrupt file", *requests)
	}
	if skipped["pg-main/base/1/data.tar.lz4"] || !skipped["nais-backup.json"] {
		t.Errorf("skipped = %v, want only intact files skipped", skipped)
	}
	if got, _ := os.ReadFile(corrupt); string(got) != "base backup" {
		t.Errorf("corrupt file not replaced, got %q", got)
	}
}

func TestDownloadBackupFilesNeverFollowsSymlinksOutOfTheTargetDirectory(t *testing.T) {
	for _, tt := range []struct {
		name string
		link string // path inside the target directory replaced by a symlink to outside
	}{
		{name: "symlinked parent directory", link: "pg-main"},
		{name: "symlinked file", link: "nais-backup.json"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server, files, _ := testBackupFiles(t, testBackupContents)
			dir, outside := t.TempDir(), t.TempDir()
			outsideFile := filepath.Join(outside, "victim")
			if err := os.WriteFile(outsideFile, []byte("unrelated"), 0o600); err != nil {
				t.Fatal(err)
			}
			target := outside
			if tt.link == "nais-backup.json" {
				target = outsideFile
			}
			if err := os.Symlink(target, filepath.Join(dir, tt.link)); err != nil {
				t.Skipf("symlinks not supported: %v", err)
			}

			if err := DownloadBackupFiles(t.Context(), server.Client(), dir, files, func(BackupFileResult) {}); err == nil {
				t.Fatal("expected download through a symlink out of the target directory to fail")
			}
			entries, err := os.ReadDir(outside)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 || entries[0].Name() != "victim" {
				t.Errorf("files written outside the target directory: %v", entries)
			}
			if got, _ := os.ReadFile(outsideFile); string(got) != "unrelated" {
				t.Errorf("file outside the target directory was modified: %q", got)
			}
		})
	}
}

func TestDownloadBackupFilesRejectsBadContentAndUnsafePaths(t *testing.T) {
	for _, tt := range []struct {
		name      string
		mutate    func(files []*BackupDownloadFile)
		wantError string
	}{
		{name: "checksum mismatch", mutate: func(f []*BackupDownloadFile) { f[0].SHA256 = strings.Repeat("0", 64) }, wantError: "checksum mismatch"},
		{name: "size mismatch", mutate: func(f []*BackupDownloadFile) { f[0].SizeBytes++ }, wantError: "size mismatch"},
		{name: "expired URL", mutate: func(f []*BackupDownloadFile) { f[0].URL += "-expired" }, wantError: "run the command again to resume"},
		{name: "path traversal", mutate: func(f []*BackupDownloadFile) { f[0].Key = "../escape" }, wantError: "outside the target directory"},
		{name: "absolute path", mutate: func(f []*BackupDownloadFile) { f[0].Key = "/tmp/escape" }, wantError: "outside the target directory"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server, files, _ := testBackupFiles(t, testBackupContents)
			tt.mutate(files)
			dir := t.TempDir()
			err := DownloadBackupFiles(t.Context(), server.Client(), dir, files, func(BackupFileResult) {})
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("error = %v, want %q", err, tt.wantError)
			}
			var leftovers []string
			_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, _ error) error {
				if !d.IsDir() {
					leftovers = append(leftovers, path)
				}
				return nil
			})
			if len(leftovers) != 0 {
				t.Errorf("failed download left files behind: %v", leftovers)
			}
		})
	}
}
