package command

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/nais/cli/internal/postgres"
	"github.com/nais/cli/internal/postgres/command/flag"
	"github.com/nais/cli/internal/validation"
	"github.com/nais/naistrix"
	"github.com/nais/naistrix/output"
	"github.com/pterm/pterm"
)

type postgresDetails struct {
	Name             string                   `json:"name"`
	Team             string                   `json:"team"`
	Environment      string                   `json:"environment"`
	Version          string                   `json:"version"`
	Status           string                   `json:"status"`
	HighAvailability bool                     `json:"highAvailability"`
	Resources        postgresResourceRequests `json:"resources"`
	Labels           []postgresLabel          `json:"labels"`
	Recovery         *postgresRecovery        `json:"recovery"`
	RecoveryWindow   postgresRecoveryWindow   `json:"recoveryWindow"`
}

type postgresRecoveryWindow struct {
	Days                 int     `json:"days"`
	EarliestRestorePoint *string `json:"earliestRestorePoint"`
}

// targetTimeLocal shows the recovery point in the user's time zone; JSON keeps the UTC instant.
func (r postgresRecovery) targetTimeLocal() string {
	parsed, err := time.Parse(time.RFC3339, r.TargetTime)
	if err != nil {
		return r.TargetTime
	}
	return formatLocalTime(parsed, time.Local)
}

type postgresRecovery struct {
	Source         string  `json:"source"`
	TargetTime     string  `json:"targetTime,omitempty"`
	BackupName     string  `json:"backupName,omitempty"`
	Completed      bool    `json:"completed"`
	FailureMessage *string `json:"failureMessage"`
}

type postgresResourceRequests struct {
	CPU      *string `json:"cpu"`
	Memory   *string `json:"memory"`
	DiskSize *string `json:"diskSize"`
}

type postgresLabel struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

func printPostgresHeading(out *naistrix.OutputWriter, name, environment string) {
	out.Printf("%s · %s\n", pterm.NewStyle(pterm.Bold).Sprint(name), pterm.FgGray.Sprint(environment))
}

func instanceGetCommand(parent *flag.Postgres) *naistrix.Command {
	f := &flag.Get{Postgres: parent}
	return &naistrix.Command{
		Name: "get", Title: "Get Postgres details and readiness.",
		Description: "Show configured settings and a coarse platform-reported status, not SQL connectivity, workload readiness, or completion of end-to-end resource updates. Omitted resource requests are not configured; defaults are not inferred. Detailed provisioning stages are unavailable.",
		Args:        []naistrix.Argument{{Name: "postgres", Prompt: "Name of the Postgres instance to inspect", ChoicesFunc: postgresNameChoices(parent)}}, Flags: f,
		ValidateFlagsFunc: validation.RequireTeamFlag(f),
		Examples: []naistrix.CommandExample{
			{Description: "Describe a Postgres in a specific environment.", Command: "my-postgres -t my-team -e dev-gcp"},
			{Description: "Resolve the environment of an existing Postgres and show configuration as JSON.", Command: "my-postgres -t my-team --output json"},
		},
		RunFunc: func(ctx context.Context, args *naistrix.Arguments, out *naistrix.OutputWriter) error {
			env, err := resolvePostgresEnvironment(ctx, parent.Team, args.Get("postgres"), string(parent.Environment))
			if err != nil {
				return err
			}
			p, err := postgres.GetPostgres(ctx, parent.Team, env, args.Get("postgres"))
			if err != nil {
				return err
			}
			detail := postgresDetails{
				Name: p.Name, Team: parent.Team, Environment: env, Version: p.MajorVersion, HighAvailability: p.HighAvailability,
				Resources: postgresResourceRequests{CPU: p.Resources.Cpu, Memory: p.Resources.Memory, DiskSize: p.Resources.DiskSize},
				Labels:    make([]postgresLabel, 0, len(p.Labels)),
				Status:    postgres.State(p.State).String(),
			}
			detail.RecoveryWindow.Days = p.BackupRetentionDays
			if p.EarliestRestoreTime != nil {
				detail.RecoveryWindow.EarliestRestorePoint = new(p.EarliestRestoreTime.UTC().Format(time.RFC3339))
			}
			for _, label := range p.Labels {
				detail.Labels = append(detail.Labels, postgresLabel{Key: label.Key, Value: label.Value})
			}
			if r := p.Recovery; r != nil {
				detail.Recovery = &postgresRecovery{Source: r.SourcePostgres, BackupName: deref(r.BackupName), Completed: r.Completed, FailureMessage: r.FailureMessage}
				if r.TargetTime != nil {
					detail.Recovery.TargetTime = r.TargetTime.UTC().Format(time.RFC3339)
				}
			}
			if f.Output == "json" {
				return out.JSON(output.JSONWithPrettyOutput()).Render(detail)
			}
			requested := func(value *string) string {
				if value == nil {
					return "(not configured)"
				}
				return *value
			}
			printPostgresHeading(out, detail.Name, detail.Environment)
			style := pterm.NewStyle()
			switch detail.Status {
			case "Ready":
				style = pterm.NewStyle(pterm.FgGreen)
			case "Not ready yet", "Updating":
				style = pterm.NewStyle(pterm.FgYellow)
			case "Needs attention":
				style = pterm.NewStyle(pterm.FgRed)
			}
			out.Printf("  %-18s %s\n\n", "Status:", style.Sprint(detail.Status))
			ha := "No"
			if detail.HighAvailability {
				ha = "Yes"
			}
			recoveryWindow := fmt.Sprintf("%d days", detail.RecoveryWindow.Days)
			if p.EarliestRestoreTime != nil {
				recoveryWindow += " (earliest restore point " + formatLocalTime(*p.EarliestRestoreTime, time.Local) + ")"
			}
			for _, setting := range []struct{ label, value string }{
				{"Version:", detail.Version},
				{"High availability:", ha},
				{"CPU:", requested(detail.Resources.CPU)},
				{"Memory:", requested(detail.Resources.Memory)},
				{"Disk:", requested(detail.Resources.DiskSize)},
				{"Recovery window:", recoveryWindow},
			} {
				out.Printf("  %-18s %s\n", setting.label, setting.value)
			}
			if r := detail.Recovery; r != nil {
				status := "In progress"
				if r.FailureMessage != nil {
					status = "Failed: " + *r.FailureMessage
				} else if r.Completed {
					status = "Completed"
				}
				if r.BackupName != "" {
					out.Printf("\n  %-18s %s (backup of %s)\n", "Restored from:", r.BackupName, r.Source)
					out.Printf("  %-18s %s\n", "Restore status:", status)
				} else {
					out.Printf("\n  %-18s %s\n", "Cloned from:", r.Source)
					out.Printf("  %-18s %s\n", "Clone point:", r.targetTimeLocal())
					out.Printf("  %-18s %s\n", "Clone status:", status)
				}
			}
			if len(detail.Labels) > 0 {
				labels := make([]string, 0, len(detail.Labels))
				for _, label := range detail.Labels {
					labels = append(labels, label.Key+"="+label.Value)
				}
				out.Printf("\n  %-18s %s\n", "Labels:", strings.Join(labels, ", "))
			}
			return nil
		},
	}
}
