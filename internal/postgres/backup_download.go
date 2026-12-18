package postgres

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/nais/cli/internal/naisapi"
	"github.com/nais/cli/internal/naisapi/gql"
)

// BackupDownload holds temporary signed URLs for every file in a standalone backup.
type BackupDownload struct {
	Backup    string                `json:"backup"`
	ExpiresAt time.Time             `json:"expires_at"`
	Files     []*BackupDownloadFile `json:"files"`
}

// BackupDownloadFile is one file of a standalone backup. Key is the path relative to the
// backup archive root; the layout must be preserved for barman-cloud restores.
type BackupDownloadFile struct {
	Key       string `json:"key"`
	URL       string `json:"url"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
}

// CreateBackupDownload requests short-lived signed URLs for a completed backup.
func CreateBackupDownload(ctx context.Context, team, environment, name string) (*BackupDownload, error) {
	_ = `# @genqlient
		mutation CreatePostgresBackupDownload($input: CreatePostgresBackupDownloadInput!) {
			createPostgresBackupDownload(input: $input) {
				backup { name }
				expiresAt
				files { key url sizeBytes sha256 }
			}
		}
	`
	client, err := naisapi.GraphqlClient(ctx)
	if err != nil {
		return nil, err
	}
	resp, err := gql.CreatePostgresBackupDownload(ctx, client, gql.CreatePostgresBackupDownloadInput{
		Name: name, TeamSlug: team, EnvironmentName: environment,
	})
	if err != nil {
		return nil, err
	}
	payload := resp.CreatePostgresBackupDownload
	download := &BackupDownload{Backup: payload.Backup.Name, ExpiresAt: payload.ExpiresAt}
	for _, f := range payload.Files {
		download.Files = append(download.Files, &BackupDownloadFile{
			Key: f.Key, URL: f.Url, SizeBytes: int64(f.SizeBytes), SHA256: f.Sha256,
		})
	}
	return download, nil
}

// BackupFileResult reports what happened to one file during a download.
type BackupFileResult struct {
	File    *BackupDownloadFile
	Skipped bool // already present with the expected size and checksum
}

// DownloadBackupFiles downloads files into dir, preserving each key as a relative path.
// Files already present with the expected size and SHA-256 are skipped, so an interrupted
// download can be resumed by requesting new URLs and running again. Each file is written to
// a temporary file and only renamed into place after its size and checksum are verified.
// All file access goes through an [os.Root], so symlinks cannot redirect reads or writes
// outside dir.
func DownloadBackupFiles(ctx context.Context, httpClient *http.Client, dir string, files []*BackupDownloadFile, progress func(BackupFileResult)) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	for _, f := range files {
		local := filepath.FromSlash(f.Key)
		if !filepath.IsLocal(local) {
			return fmt.Errorf("refusing to write backup file outside the target directory: %q", f.Key)
		}
		if ok, err := fileMatches(root, local, f.SizeBytes, f.SHA256); err != nil {
			return fmt.Errorf("checking %s: %w", f.Key, err)
		} else if ok {
			progress(BackupFileResult{File: f, Skipped: true})
			continue
		}
		if err := downloadFile(ctx, httpClient, root, f, local); err != nil {
			return fmt.Errorf("downloading %s: %w", f.Key, err)
		}
		progress(BackupFileResult{File: f})
	}
	return nil
}

func fileMatches(root *os.Root, name string, size int64, sha string) (bool, error) {
	file, err := root.Open(name)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || info.Size() != size {
		return false, nil
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return false, err
	}
	return hex.EncodeToString(hash.Sum(nil)) == sha, nil
}

func downloadFile(ctx context.Context, httpClient *http.Client, root *os.Root, f *BackupDownloadFile, name string) (err error) {
	if err := root.MkdirAll(filepath.Dir(name), 0o750); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.URL, nil)
	if err != nil {
		return err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusBadRequest {
			return fmt.Errorf("object storage returned %s; the download URLs may have expired, run the command again to resume", resp.Status)
		}
		return fmt.Errorf("object storage returned %s", resp.Status)
	}

	suffix := make([]byte, 8)
	if _, err := rand.Read(suffix); err != nil {
		return err
	}
	tmpName := filepath.Join(filepath.Dir(name), "."+filepath.Base(name)+"."+hex.EncodeToString(suffix)+".part")
	tmp, err := root.OpenFile(tmpName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = root.Remove(tmpName)
		}
	}()
	hash := sha256.New()
	written, err := io.Copy(io.MultiWriter(tmp, hash), resp.Body)
	if err != nil {
		return err
	}
	if written != f.SizeBytes {
		return fmt.Errorf("size mismatch: got %d bytes, want %d", written, f.SizeBytes)
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != f.SHA256 {
		return fmt.Errorf("checksum mismatch: got sha256 %s, want %s", got, f.SHA256)
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return root.Rename(tmpName, name)
}
