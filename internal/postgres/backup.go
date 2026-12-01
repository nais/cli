package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/nais/cli/internal/naisapi"
	"github.com/nais/cli/internal/naisapi/gql"
)

// Backup is a standalone Postgres backup, independent of the source database's recovery window.
type Backup struct {
	Name           string                  `json:"name"`
	Environment    string                  `json:"environment"`
	SourcePostgres string                  `json:"source_postgres"`
	Phase          gql.PostgresBackupPhase `json:"phase"`
	RetentionDays  int                     `json:"retention_days"`
	CreatedAt      time.Time               `json:"created_at"`
	CompletedAt    *time.Time              `json:"completed_at,omitempty"`
	ExpiresAt      *time.Time              `json:"expires_at,omitempty"`
	SizeBytes      *int                    `json:"size_bytes,omitempty"`
	MajorVersion   *string                 `json:"major_version,omitempty"`
	DiskSize       *string                 `json:"disk_size,omitempty"`
	ErrorMessage   *string                 `json:"error_message,omitempty"`
}

// Restorable reports why the backup cannot be restored, or nil if it can.
func (b Backup) Restorable(now time.Time) error {
	switch {
	case b.Phase != gql.PostgresBackupPhaseCompleted:
		return fmt.Errorf("backup %q is %s; only completed backups can be restored", b.Name, BackupPhaseLabel(b.Phase))
	case b.MajorVersion == nil || *b.MajorVersion == "":
		return fmt.Errorf("backup %q has no recorded PostgreSQL version and cannot be restored", b.Name)
	case b.ExpiresAt != nil && !b.ExpiresAt.After(now):
		return fmt.Errorf("backup %q has expired", b.Name)
	}
	return nil
}

// BackupPhaseLabel returns the user-facing name of a backup phase.
func BackupPhaseLabel(phase gql.PostgresBackupPhase) string {
	switch phase {
	case gql.PostgresBackupPhaseCompleted:
		return "completed"
	case gql.PostgresBackupPhaseFailed:
		return "failed"
	case gql.PostgresBackupPhaseCreating:
		return "creating"
	}
	return "preparing"
}

var _ = `# @genqlient
		fragment PostgresBackupFields on PostgresBackup {
			name sourcePostgres phase retentionDays createdAt completedAt expiresAt
			sizeBytes majorVersion diskSize errorMessage
			teamEnvironment { environment { name } }
		}
`

// GetTeamBackups returns the team's standalone backups, newest first.
func GetTeamBackups(ctx context.Context, team string, environments []string, sourcePostgres string) ([]Backup, error) {
	_ = `# @genqlient
		query GetTeamPostgresBackups($team: Slug!, $after: Cursor, $filter: PostgresBackupFilter) {
			team(slug: $team) {
				postgresBackups(first: 100, after: $after, filter: $filter) {
					nodes {
						...PostgresBackupFields
					}
					pageInfo { hasNextPage endCursor }
				}
			}
		}
	`
	client, err := naisapi.GraphqlClient(ctx)
	if err != nil {
		return nil, err
	}
	filter := &gql.PostgresBackupFilter{Environments: environments}
	if sourcePostgres != "" {
		filter.SourcePostgres = &sourcePostgres
	}
	var ret []Backup
	var after *string
	for {
		resp, err := gql.GetTeamPostgresBackups(ctx, client, team, after, filter)
		if err != nil {
			return nil, err
		}
		for _, node := range resp.Team.PostgresBackups.Nodes {
			ret = append(ret, backupFromFields(node.PostgresBackupFields))
		}
		page := resp.Team.PostgresBackups.PageInfo
		if !page.HasNextPage {
			break
		}
		if page.EndCursor == nil || after != nil && *page.EndCursor == *after {
			return nil, fmt.Errorf("backup list has another page but no new cursor")
		}
		after = page.EndCursor
	}
	return ret, nil
}

// GetBackup returns a single standalone backup.
func GetBackup(ctx context.Context, team, environment, name string) (Backup, error) {
	_ = `# @genqlient
		query GetPostgresBackup($team: Slug!, $environment: String!, $name: String!) {
			team(slug: $team) { environment(name: $environment) { postgresBackup(name: $name) {
				...PostgresBackupFields
			} } }
		}
	`
	client, err := naisapi.GraphqlClient(ctx)
	if err != nil {
		return Backup{}, err
	}
	resp, err := gql.GetPostgresBackup(ctx, client, team, environment, name)
	if err != nil {
		return Backup{}, fmt.Errorf("fetching backup %q: %w", name, err)
	}
	return backupFromFields(resp.Team.Environment.PostgresBackup.PostgresBackupFields), nil
}

// CreateBackup requests a standalone backup; it completes asynchronously.
func CreateBackup(ctx context.Context, input gql.CreatePostgresBackupInput) (Backup, error) {
	_ = `# @genqlient
		mutation CreatePostgresBackup($input: CreatePostgresBackupInput!) {
			createPostgresBackup(input: $input) { backup { ...PostgresBackupFields } }
		}
	`
	client, err := naisapi.GraphqlClient(ctx)
	if err != nil {
		return Backup{}, err
	}
	resp, err := gql.CreatePostgresBackup(ctx, client, input)
	if err != nil {
		return Backup{}, err
	}
	return backupFromFields(resp.CreatePostgresBackup.Backup.PostgresBackupFields), nil
}

// DeleteBackup requests deletion of a standalone backup; cleanup is asynchronous.
func DeleteBackup(ctx context.Context, input gql.DeletePostgresBackupInput) (bool, error) {
	_ = `# @genqlient
		mutation DeletePostgresBackup($input: DeletePostgresBackupInput!) {
			deletePostgresBackup(input: $input) { deletionRequested }
		}
	`
	client, err := naisapi.GraphqlClient(ctx)
	if err != nil {
		return false, err
	}
	resp, err := gql.DeletePostgresBackup(ctx, client, input)
	if err != nil {
		return false, err
	}
	return resp.DeletePostgresBackup.DeletionRequested, nil
}

func backupFromFields(b gql.PostgresBackupFields) Backup {
	return Backup{
		Name: b.Name, Environment: b.TeamEnvironment.Environment.Name, SourcePostgres: b.SourcePostgres,
		Phase: b.Phase, RetentionDays: b.RetentionDays, CreatedAt: b.CreatedAt,
		CompletedAt: b.CompletedAt, ExpiresAt: b.ExpiresAt, SizeBytes: b.SizeBytes,
		MajorVersion: b.MajorVersion, DiskSize: b.DiskSize, ErrorMessage: b.ErrorMessage,
	}
}
