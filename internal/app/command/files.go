package command

import (
	"context"

	"github.com/nais/cli/internal/app"
	"github.com/nais/cli/internal/app/command/flag"
	"github.com/nais/naistrix"
	"github.com/nais/naistrix/output"
)

func files(parentFlags *flag.App) *naistrix.Command {
	flags := &flag.Files{
		App: parentFlags,
	}

	return &naistrix.Command{
		Name:        "file",
		Aliases:     []string{"files"},
		Title:       "Show mounted files for an application.",
		Description: "Lists all files mounted into the application from Secrets and Configs, with their paths and sources. Use 'nais secret get <name> --with-values' to inspect secret contents.",
		Args: []naistrix.Argument{
			{Name: "name", Prompt: "Name of the application to show mounted files for", ChoicesFunc: appNameChoices(parentFlags)},
		},
		Flags: flags,
		RunFunc: func(ctx context.Context, args *naistrix.Arguments, out *naistrix.OutputWriter) error {
			name := args.Get("name")

			environment, err := resolveAppEnvironment(ctx, flags.Team, name, string(flags.Environment))
			if err != nil {
				return err
			}

			ret, err := app.GetApplicationFiles(ctx, flags.Team, name, environment)
			if err != nil {
				return err
			}

			if flags.Output == "json" {
				return out.JSON(output.JSONWithPrettyOutput()).Render(ret)
			}

			if len(ret) == 0 {
				out.Println("No mounted files found.")
				return nil
			}

			if err := out.Table().Render(ret); err != nil {
				return err
			}

			return nil
		},
	}
}
