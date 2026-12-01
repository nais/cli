package command

import (
	"context"

	"github.com/nais/cli/internal/flags"
	"github.com/nais/cli/internal/labels"
	"github.com/nais/cli/internal/postgres"
	"github.com/nais/cli/internal/postgres/command/flag"
	"github.com/nais/naistrix"
	"github.com/nais/naistrix/output"
)

func Postgres(parentFlags *flags.GlobalFlags) *naistrix.Command {
	flags := &flag.Postgres{GlobalFlags: parentFlags}
	return &naistrix.Command{
		Name:        "postgres",
		Title:       "Manage Nais Postgres instances.",
		Description: "Manage Nais Postgres databases and brokered personal access.",
		StickyFlags: flags,
		SubCommands: []*naistrix.Command{
			listCommand(flags),
			instanceGetCommand(flags),
			instanceCreateCommand(flags),
			instanceCloneCommand(flags),
			instanceUpdateCommand(flags),
			instanceDeleteCommand(flags),
			backupCommand(flags),
			psqlCommand(flags),
			proxyCommand(flags),
		},
	}
}

func listCommand(parentFlags *flag.Postgres) *naistrix.Command {
	flags := &flag.List{Postgres: parentFlags}
	return &naistrix.Command{
		Name:        "list",
		Title:       "List Nais Postgres databases for a team.",
		Description: "List Nais Postgres databases owned by a team and their platform-reported status.",
		Flags:       flags,
		RunFunc: func(ctx context.Context, _ *naistrix.Arguments, out *naistrix.OutputWriter) error {
			labelFilters, err := labels.ParseFilters(flags.Labels)
			if err != nil {
				return err
			}
			var environments []string
			if flags.Environment != "" {
				environments = []string{string(flags.Environment)}
			}
			ret, err := postgres.GetTeamPostgreses(ctx, flags.Team, environments, labelFilters)
			if err != nil {
				return err
			}
			if flags.Output == "json" {
				return out.JSON(output.JSONWithPrettyOutput()).Render(ret)
			}
			if len(ret) == 0 {
				if len(environments) > 0 || len(labelFilters) > 0 {
					out.Println("No Postgres databases match these filters.")
				} else {
					out.Println("No Postgres databases found.")
				}
				return nil
			}
			type row struct {
				Name             output.Link
				Environment      string
				Version          string
				HighAvailability bool `heading:"HA"`
				Status           postgres.State
			}
			rows := make([]row, 0, len(ret))
			for _, pg := range ret {
				rows = append(rows, row{pg.Name, pg.Environment, pg.Version, pg.HighAvailability, pg.State})
			}
			return out.Table().Render(rows)
		},
	}
}
