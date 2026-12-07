package command

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/nais/cli/internal/naisapi/gql"
	"github.com/nais/cli/internal/postgres"
	"github.com/nais/cli/internal/postgres/command/flag"
	"github.com/nais/cli/internal/validation"
	"github.com/nais/naistrix"
	"github.com/nais/naistrix/input"
	"github.com/nais/naistrix/output"
)

func backupCommand(parent *flag.Postgres) *naistrix.Command {
	return &naistrix.Command{
		Name:  "backup",
		Title: "Manage standalone Postgres backups.",
		Description: "Standalone backups are kept for a chosen number of days, independent of the database's point-in-time recovery window, " +
			"and remain available after the source database is deleted.",
		SubCommands: []*naistrix.Command{
			backupListCommand(parent),
			backupCreateCommand(parent),
			backupRestoreCommand(parent),
			backupDownloadCommand(parent),
			backupDeleteCommand(parent),
		},
	}
}

func backupListCommand(parent *flag.Postgres) *naistrix.Command {
	f := &flag.BackupList{Postgres: parent}
	return &naistrix.Command{
		Name: "list", Title: "List standalone Postgres backups for a team.", Flags: f,
		Description: "List the team's standalone Postgres backups, newest first, including backups of deleted databases.",
		Examples: []naistrix.CommandExample{
			{Description: "List all backups for a team.", Command: "-t my-team"},
			{Description: "List backups of one database in an environment.", Command: "-t my-team -e dev-gcp --postgres my-postgres"},
		},
		ValidateFlagsFunc: validation.RequireTeamFlag(f),
		RunFunc: func(ctx context.Context, _ *naistrix.Arguments, out *naistrix.OutputWriter) error {
			var environments []string
			if f.Environment != "" {
				environments = []string{string(f.Environment)}
			}
			backups, err := postgres.GetTeamBackups(ctx, f.Team, environments, f.Source)
			if err != nil {
				return err
			}
			if f.Output == "json" {
				return out.JSON(output.JSONWithPrettyOutput()).Render(backups)
			}
			if len(backups) == 0 {
				out.Println("No Postgres backups found.")
				return nil
			}
			type row struct {
				Name        string
				Environment string
				Postgres    string
				Status      string
				Size        string
				Created     string
				Expires     string
			}
			rows := make([]row, 0, len(backups))
			for _, b := range backups {
				rows = append(rows, row{
					b.Name, b.Environment, b.SourcePostgres, postgres.BackupPhaseLabel(b.Phase),
					formatBackupSize(b.SizeBytes), formatBackupTime(&b.CreatedAt), formatBackupTime(b.ExpiresAt),
				})
			}
			return out.Table().Render(rows)
		},
	}
}

func backupCreateCommand(parent *flag.Postgres) *naistrix.Command {
	f := &flag.BackupCreate{Postgres: parent}
	return &naistrix.Command{
		Name: "create", Title: "Create a standalone backup of a Postgres instance.", Flags: f,
		Description: "Request a standalone backup of a Postgres database. The backup is copied and verified asynchronously, " +
			"and kept for the requested number of days after it completes.",
		Args: []naistrix.Argument{{Name: "postgres", Prompt: "Name of the Postgres instance to back up", ChoicesFunc: postgresNameChoices(parent)}},
		Examples: []naistrix.CommandExample{
			{Description: "Back up a Postgres with the default name and retention.", Command: "my-postgres -t my-team -e dev-gcp"},
			{Description: "Back up a Postgres and keep the backup for a year.", Command: "my-postgres -t my-team -e dev-gcp --name before-migration --retention-days 365"},
		},
		ValidateFlagsFunc: naistrix.ValidateFlagsFuncs(validation.RequireTeamFlag(f), func(context.Context) error {
			if f.RetentionDays != 0 && (f.RetentionDays < 1 || f.RetentionDays > 730) {
				return fmt.Errorf("--retention-days must be between 1 and 730")
			}
			return validateBackupName(f.Name)
		}),
		RunFunc: func(ctx context.Context, args *naistrix.Arguments, out *naistrix.OutputWriter) error {
			source := args.Get("postgres")
			env, err := resolvePostgresEnvironment(ctx, f.Team, source, string(f.Environment))
			if err != nil {
				return err
			}
			name := f.Name
			if name == "" {
				name = defaultBackupName(source, time.Now())
			}
			retention := "30 days (default)"
			var retentionDays *int
			if f.RetentionDays != 0 {
				retention, retentionDays = fmt.Sprintf("%d days", f.RetentionDays), &f.RetentionDays
			}
			rows := instanceTarget(name, f.Team, env)
			rows = append(rows, []string{"Backup of", source}, []string{"Retention", retention + " after completion"})
			out.Infoln("Create a standalone backup with this configuration:")
			if err := out.Table(output.TableWithMargins()).Render(rows); err != nil {
				return err
			}
			if err := confirm(ctx, f.Yes, "Create backup?"); err != nil {
				return err
			}
			created, err := postgres.CreateBackup(ctx, gql.CreatePostgresBackupInput{
				Name: name, SourcePostgres: source, TeamSlug: f.Team, EnvironmentName: env, RetentionDays: retentionDays,
			})
			if err != nil {
				return err
			}
			printPostgresHeading(out, created.Name, env)
			out.Println("Started backup. Run this command to check status:")
			out.Println(postgresCommandLine("nais postgres backup list --postgres "+quoteShellArgument(source), f.Team, env, f.Config))
			return nil
		},
	}
}

func backupRestoreCommand(parent *flag.Postgres) *naistrix.Command {
	f := &flag.BackupRestore{Postgres: parent}
	return &naistrix.Command{
		Name: "restore", Title: "Restore a standalone backup to a new Postgres instance.", Flags: f,
		Description: "Create a new Postgres from a completed standalone backup. " +
			"The new database is created in the same team and environment as the backup, with the backup's PostgreSQL version and extensions. " +
			"Existing databases are not changed and no applications are moved to the new database. " +
			"High availability is off and CPU and memory use platform defaults unless set; the disk defaults to the backup's size and cannot be smaller. " +
			"Restoring continues asynchronously.",
		Args: []naistrix.Argument{
			{Name: "backup", Prompt: "Select a completed backup to restore", ChoicesFunc: backupNameChoices(parent, true)},
			{Name: "postgres", Prompt: "Name of the new Postgres instance"},
		},
		Examples: []naistrix.CommandExample{
			{Description: "Restore a backup to a new Postgres.", Command: "my-backup my-restored-postgres -t my-team -e dev-gcp"},
			{Description: "Restore with high availability and more resources.", Command: "my-backup my-restored-postgres -t my-team -e dev-gcp --high-availability true --cpu 500m --memory 2Gi"},
		},
		ValidateFlagsFunc: validation.RequireTeamFlag(f),
		RunFunc: func(ctx context.Context, args *naistrix.Arguments, out *naistrix.OutputWriter) error {
			backupName, name := args.Get("backup"), args.Get("postgres")
			highAvailability, err := parseHighAvailability(f.HighAvailability)
			if err != nil {
				return err
			}
			env, err := resolveBackupEnvironment(ctx, f.Team, backupName, string(f.Environment))
			if err != nil {
				return err
			}
			backup, err := postgres.GetBackup(ctx, f.Team, env, backupName)
			if err != nil {
				return err
			}
			if err := backup.Restorable(time.Now()); err != nil {
				return err
			}
			rows := instanceTarget(name, f.Team, env)
			rows = append(rows,
				[]string{"Restore from", fmt.Sprintf("%s (backup of %s, %s)", backup.Name, backup.SourcePostgres, formatBackupTime(backup.CompletedAt))},
				[]string{"Version", *backup.MajorVersion + " (same as backup)"},
				[]string{"High availability", defaultSetting("false", highAvailabilityValue(highAvailability))},
				[]string{"CPU", defaultSetting("platform default", f.CPU)},
				[]string{"Memory", defaultSetting("platform default", f.Memory)},
				[]string{"Disk size", cloneSetting(deref(backup.DiskSize), f.DiskSize)},
			)
			out.Infoln("Restore backup to a new Postgres with this configuration. No applications are moved:")
			if err := out.Table(output.TableWithMargins()).Render(rows); err != nil {
				return err
			}
			if err := confirm(ctx, f.Yes, "Restore to a new Postgres?"); err != nil {
				return err
			}
			created, err := postgres.CreateInstance(ctx, gql.CreatePostgresInput{
				Name: name, TeamSlug: f.Team, EnvironmentName: env, MajorVersion: *backup.MajorVersion,
				HighAvailability: highAvailability,
				Cpu:              optional(f.CPU), Memory: optional(f.Memory), DiskSize: optional(f.DiskSize),
				BackupName: &backup.Name,
			})
			if err != nil {
				return err
			}
			printPostgresHeading(out, created, env)
			out.Println("Started restoring postgres. Run this command to check status:")
			out.Println(postgresGetCommandLine(created, f.Team, env, f.Config))
			return nil
		},
	}
}

func backupDownloadCommand(parent *flag.Postgres) *naistrix.Command {
	f := &flag.BackupDownload{Postgres: parent}
	return &naistrix.Command{
		Name: "download", Title: "Download a standalone Postgres backup.", Flags: f,
		Description: "Download every file in a completed standalone backup directly from object storage, " +
			"preserving the archive layout (base backup, required WAL and nais-backup.json). " +
			"Each file's size and SHA-256 checksum are verified before it is kept. " +
			"Files already present with the right checksum are skipped, so an interrupted download can be resumed by running the command again. " +
			"With --output json, the signed URLs and checksums are printed instead, for copying the backup with your own tools. " +
			"The URLs are valid for one hour and every request is recorded in the team's activity log.",
		Args: []naistrix.Argument{{Name: "backup", Prompt: "Select a completed backup to download", ChoicesFunc: backupNameChoices(parent, true)}},
		Examples: []naistrix.CommandExample{
			{Description: "Download a backup to ./my-backup.", Command: "my-backup -t my-team -e dev-gcp"},
			{Description: "Download a backup to a chosen directory.", Command: "my-backup -t my-team -e dev-gcp --dir /backups/my-backup"},
			{Description: "Print signed URLs and checksums without downloading.", Command: "my-backup -t my-team -e dev-gcp -o json"},
		},
		ValidateFlagsFunc: naistrix.ValidateFlagsFuncs(validation.RequireTeamFlag(f), func(context.Context) error {
			if f.Output != "" && f.Output != "json" {
				return fmt.Errorf("--output must be json")
			}
			return nil
		}),
		RunFunc: func(ctx context.Context, args *naistrix.Arguments, out *naistrix.OutputWriter) error {
			name := args.Get("backup")
			env, err := resolveBackupEnvironment(ctx, f.Team, name, string(f.Environment))
			if err != nil {
				return err
			}
			download, err := postgres.CreateBackupDownload(ctx, f.Team, env, name)
			if err != nil {
				return err
			}
			if f.Output == "json" {
				return out.JSON(output.JSONWithPrettyOutput()).Render(download)
			}

			dir := f.Dir
			if dir == "" {
				dir = name
			}
			var total int64
			for _, file := range download.Files {
				total += file.SizeBytes
			}
			rows := instanceTarget(name, f.Team, env)
			rows = append(rows,
				[]string{"Directory", dir},
				[]string{"Files", fmt.Sprintf("%d (%s)", len(download.Files), formatByteCount(total))},
			)
			out.Infoln("Downloading backup:")
			if err := out.Table(output.TableWithMargins()).Render(rows); err != nil {
				return err
			}

			var downloaded, skipped int
			err = postgres.DownloadBackupFiles(ctx, &http.Client{}, dir, download.Files, func(r postgres.BackupFileResult) {
				if r.Skipped {
					skipped++
					out.Printf("Already present  %s\n", r.File.Key)
					return
				}
				downloaded++
				out.Printf("Downloaded       %s (%s)\n", r.File.Key, formatByteCount(r.File.SizeBytes))
			})
			if err != nil {
				return err
			}
			out.Printf("Downloaded %d files and verified %d already present files in %s.\n", downloaded, skipped, dir)
			return nil
		},
	}
}

func backupDeleteCommand(parent *flag.Postgres) *naistrix.Command {
	f := &flag.BackupDelete{Postgres: parent}
	return &naistrix.Command{
		Name: "delete", Title: "Delete a standalone Postgres backup.", Flags: f,
		Description: "Irreversibly delete a standalone backup. Databases already restored from it are not affected. Cleanup continues asynchronously.",
		Args:        []naistrix.Argument{{Name: "backup", Prompt: "Name of the backup to delete", ChoicesFunc: backupNameChoices(parent, false)}},
		Examples: []naistrix.CommandExample{
			{Description: "Delete a backup.", Command: "my-backup -t my-team -e dev-gcp"},
		},
		ValidateFlagsFunc: validation.RequireTeamFlag(f),
		RunFunc: func(ctx context.Context, args *naistrix.Arguments, out *naistrix.OutputWriter) error {
			name := args.Get("backup")
			env, err := resolveBackupEnvironment(ctx, f.Team, name, string(f.Environment))
			if err != nil {
				return err
			}
			if err := out.Table(output.TableWithMargins()).Render(instanceTarget(name, f.Team, env)); err != nil {
				return err
			}
			if !f.Yes {
				ok, err := input.Confirm(ctx, fmt.Sprintf("Irreversibly delete backup %q for %q in %q?", name, f.Team, env))
				if err != nil {
					return err
				}
				if !ok {
					return fmt.Errorf("cancelled by user")
				}
			}
			requested, err := postgres.DeleteBackup(ctx, gql.DeletePostgresBackupInput{Name: name, TeamSlug: f.Team, EnvironmentName: env})
			if err != nil {
				return err
			}
			if !requested {
				return fmt.Errorf("backup %q deletion was not requested", name)
			}
			out.Printf("Started deleting backup %q in %q.\n", name, env)
			return nil
		},
	}
}

// backupNameChoices lists backup names for prompting and completion, newest first, optionally only restorable ones.
func backupNameChoices(f *flag.Postgres, restorableOnly bool) naistrix.ArgumentChoicesFunc {
	return func(ctx context.Context, _ *naistrix.Arguments) ([]string, error) {
		var environments []string
		if f.Environment != "" {
			environments = []string{string(f.Environment)}
		}
		backups, err := postgres.GetTeamBackups(ctx, f.Team, environments, "")
		if err != nil {
			return nil, fmt.Errorf("unable to fetch backup names: %w", err)
		}
		return backupNames(backups, restorableOnly, time.Now()), nil
	}
}

func backupNames(backups []postgres.Backup, restorableOnly bool, now time.Time) []string {
	var names []string
	for _, b := range backups {
		if restorableOnly && b.Restorable(now) != nil || slices.Contains(names, b.Name) {
			continue
		}
		names = append(names, b.Name)
	}
	return names
}

func confirm(ctx context.Context, yes bool, question string) error {
	if yes {
		return nil
	}
	ok, err := input.Confirm(ctx, question, input.ConfirmWithDefaultTrue())
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("cancelled by user")
	}
	return nil
}

func resolveBackupEnvironment(ctx context.Context, team, name, provided string) (string, error) {
	if provided != "" {
		return provided, nil
	}
	backups, err := postgres.GetTeamBackups(ctx, team, nil, "")
	if err != nil {
		return "", fmt.Errorf("fetching environments for backup %q: %w", name, err)
	}
	var envs []string
	for _, b := range backups {
		if b.Name == name {
			envs = append(envs, b.Environment)
		}
	}
	if len(envs) == 0 {
		return "", fmt.Errorf("backup %q not found in team %q", name, team)
	}
	selected, err := input.Select(ctx, fmt.Sprintf("Select environment for %s", name), envs, input.SelectWithAutoSelectSingleOption())
	if errors.Is(err, input.ErrNotInteractive) {
		return "", fmt.Errorf("backup %q: specify environment with -e, --environment (available: %s)", name, strings.Join(envs, ", "))
	}
	return selected, err
}

var backupNamePattern = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)

func validateBackupName(name string) error {
	if name == "" || len(name) <= 253 && backupNamePattern.MatchString(name) {
		return nil
	}
	return fmt.Errorf("--name must be lowercase letters, numbers, hyphens or dots, starting and ending with a letter or number")
}

var nonBackupNameChars = regexp.MustCompile(`[^a-z0-9-]+`)

// defaultBackupName matches the name Console suggests: <postgres>-<YYYYMMDD-HHMM> in UTC, at most 63 characters.
func defaultBackupName(postgresName string, now time.Time) string {
	stamp := now.UTC().Format("20060102-1504")
	prefix := strings.Trim(nonBackupNameChars.ReplaceAllString(strings.ToLower(postgresName), "-"), "-")
	if limit := 63 - len(stamp) - 1; len(prefix) > limit {
		prefix = prefix[:limit]
	}
	prefix = strings.TrimRight(prefix, "-")
	if prefix == "" {
		prefix = "backup"
	}
	return prefix + "-" + stamp
}

func defaultSetting(fallback, explicit string) string {
	if explicit != "" {
		return explicit
	}
	return fallback + " (default)"
}

func formatBackupTime(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return t.In(time.Local).Format("2006-01-02 15:04")
}

func formatBackupSize(size *int) string {
	if size == nil {
		return "-"
	}
	return formatByteCount(int64(*size))
}

func formatByteCount(size int64) string {
	value, units := float64(size), []string{"B", "KiB", "MiB", "GiB", "TiB"}
	i := 0
	for ; value >= 1024 && i < len(units)-1; i++ {
		value /= 1024
	}
	if i == 0 {
		return fmt.Sprintf("%d B", size)
	}
	return fmt.Sprintf("%.1f %s", value, units[i])
}
