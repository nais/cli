package flag

import (
	"context"
	"time"

	"github.com/nais/cli/internal/flags"
	"github.com/nais/cli/internal/labels"
	"github.com/nais/naistrix"
)

type (
	Postgres struct{ *flags.GlobalFlags }
	Access   struct {
		*Postgres
		AccessLevel AccessLevel   `name:"access-level" usage:"Access level: read, write, admin (application database owner privileges), or maintain (instance monitoring and maintenance)."`
		Reason      string        `name:"reason" usage:"Reason for personal access (at least 10 characters); prompted if omitted interactively."`
		TTL         time.Duration `name:"ttl" usage:"Requested lifetime (default 30m, maximum 1h)."`
		Database    string        `name:"database" usage:"Database name for psql (default app)."`
	}
	Proxy struct {
		*Postgres
		AccessLevel    AccessLevel   `name:"access-level" usage:"Access level: read, write, admin (application database owner privileges), or maintain (instance monitoring and maintenance)."`
		Reason         string        `name:"reason" usage:"Reason for personal access (at least 10 characters); prompted if omitted interactively."`
		TTL            time.Duration `name:"ttl" usage:"Requested lifetime (default 30m, maximum 1h)."`
		Host           string        `name:"host" usage:"Local loopback address (default 127.0.0.1)."`
		Port           int           `name:"port" short:"p" usage:"Local port (default random)."`
		Output         ProxyOutput   `name:"output" short:"o" usage:"Format output (human, env, or json)."`
		PrintPassword  bool          `name:"print-password" usage:"Print the database password to stdout (sensitive)."`
		ExitOnStdinEOF bool          `name:"exit-on-stdin-eof" usage:"Stop the proxy when stdin reaches EOF after setup (disabled by default)."`
	}
	InstanceCreate struct {
		*Postgres
		Yes              bool            `name:"yes" short:"y" usage:"Confirm without a prompt."`
		Version          PostgresVersion `name:"version" usage:"PostgreSQL major version (18)."`
		HighAvailability bool            `name:"high-availability" usage:"Enable high availability (third instance and synchronous replication)."`
		CPU              string          `name:"cpu" usage:"Requested CPU, e.g. 100m."`
		Memory           string          `name:"memory" usage:"Requested memory, e.g. 512Mi."`
		DiskSize         string          `name:"disk-size" usage:"Requested disk size, e.g. 10Gi."`
		RecoveryWindow   int             `name:"recovery-window-days" usage:"Point-in-time recovery window in days (2-30). Defaults to the platform default."`
	}
	InstanceClone struct {
		*Postgres
		Yes              bool             `name:"yes" short:"y" usage:"Confirm without a prompt."`
		At               string           `name:"at" usage:"Point in time to clone from, in local time (e.g. \"2026-11-16 12:00\") or RFC 3339 with offset. Defaults to the latest available point, about 10 minutes ago."`
		HighAvailability HighAvailability `name:"high-availability" usage:"Enable or disable high availability (true or false). Defaults to the source's setting."`
		CPU              string           `name:"cpu" usage:"Requested CPU, e.g. 100m. Defaults to the source's request."`
		Memory           string           `name:"memory" usage:"Requested memory, e.g. 512Mi. Defaults to the source's request."`
		DiskSize         string           `name:"disk-size" usage:"Requested disk size, e.g. 10Gi. Defaults to the source's size and must not be smaller."`
	}
	InstanceDelete struct {
		*Postgres
		Yes bool `name:"yes" short:"y" usage:"Confirm irreversible deletion without a prompt."`
	}
	InstanceUpdate struct {
		*Postgres
		Yes              bool             `name:"yes" short:"y" usage:"Confirm without a prompt."`
		HighAvailability HighAvailability `name:"high-availability" usage:"Enable or disable high availability (true or false)."`
		CPU              string           `name:"cpu" usage:"Requested CPU, e.g. 100m."`
		Memory           string           `name:"memory" usage:"Requested memory, e.g. 512Mi."`
		DiskSize         string           `name:"disk-size" usage:"Requested disk size, e.g. 10Gi."`
		RecoveryWindow   int              `name:"recovery-window-days" usage:"Point-in-time recovery window in days (2-30). Shortening permanently removes older backups."`
	}
	Get struct {
		*Postgres
		Output Output `name:"output" short:"o" usage:"Format output (table or json)."`
	}
	List struct {
		*Postgres
		Output Output              `name:"output" short:"o" usage:"Format output (table or json)."`
		Labels labels.LabelFilters `name:"label" short:"l" usage:"Filter by label in |KEY=VALUE| form. Can be repeated."`
	}
	BackupList struct {
		*Postgres
		Source string `name:"postgres" usage:"Only list backups of this source database."`
		Output Output `name:"output" short:"o" usage:"Format output (table or json)."`
	}
	BackupCreate struct {
		*Postgres
		Yes           bool   `name:"yes" short:"y" usage:"Confirm without a prompt."`
		Name          string `name:"name" usage:"Name of the backup. Defaults to <postgres>-<UTC timestamp>."`
		RetentionDays int    `name:"retention-days" usage:"Days to keep the backup after it completes (1-730). Defaults to 30."`
	}
	BackupDelete struct {
		*Postgres
		Yes bool `name:"yes" short:"y" usage:"Confirm irreversible deletion without a prompt."`
	}
	BackupDownload struct {
		*Postgres
		Dir    string `name:"dir" usage:"Directory to download into. Defaults to ./<backup>."`
		Output Output `name:"output" short:"o" usage:"Set to json to print the signed URLs and checksums instead of downloading."`
	}
	BackupRestore struct {
		*Postgres
		Yes              bool             `name:"yes" short:"y" usage:"Confirm without a prompt."`
		HighAvailability HighAvailability `name:"high-availability" usage:"Enable or disable high availability (true or false). Defaults to false."`
		CPU              string           `name:"cpu" usage:"Requested CPU, e.g. 100m. Defaults to the platform default."`
		Memory           string           `name:"memory" usage:"Requested memory, e.g. 512Mi. Defaults to the platform default."`
		DiskSize         string           `name:"disk-size" usage:"Requested disk size, e.g. 10Gi. Defaults to the backup's disk size and must not be smaller."`
	}
)

func (*List) LabelFacetResource() string { return "postgreses" }

// AccessLevel completes the personal database and instance access levels.
type AccessLevel string

var _ naistrix.FlagAutoCompleter = (*AccessLevel)(nil)

func (*AccessLevel) AutoComplete(context.Context, *naistrix.Arguments, string, any) ([]string, string) {
	return []string{"read", "write", "admin", "maintain"}, "Personal access levels; admin grants application database owner privileges, maintain grants instance monitoring and maintenance."
}

// PostgresVersion completes supported major versions for creation.
type PostgresVersion string

var _ naistrix.FlagAutoCompleter = (*PostgresVersion)(nil)

func (*PostgresVersion) AutoComplete(context.Context, *naistrix.Arguments, string, any) ([]string, string) {
	return []string{"18"}, "Supported PostgreSQL versions."
}

// HighAvailability completes explicit update values, including false.
type HighAvailability string

var _ naistrix.FlagAutoCompleter = (*HighAvailability)(nil)

func (*HighAvailability) AutoComplete(context.Context, *naistrix.Arguments, string, any) ([]string, string) {
	return []string{"true", "false"}, "High availability values."
}

type Output string

// ProxyOutput completes output formats for the long-running proxy command.
type ProxyOutput string

var _ naistrix.FlagAutoCompleter = (*ProxyOutput)(nil)

func (*ProxyOutput) AutoComplete(context.Context, *naistrix.Arguments, string, any) ([]string, string) {
	return []string{"human", "env", "json"}, "Available proxy output formats."
}

var _ naistrix.FlagAutoCompleter = (*Output)(nil)

func (o *Output) AutoComplete(context.Context, *naistrix.Arguments, string, any) ([]string, string) {
	return []string{"table", "json"}, "Available output formats."
}
