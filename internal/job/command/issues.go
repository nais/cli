package command

import (
	"context"

	"github.com/nais/cli/internal/job"
	"github.com/nais/cli/internal/job/command/flag"
	"github.com/nais/naistrix"
	"github.com/nais/naistrix/output"
)

func issues(parentFlags *flag.Job) *naistrix.Command {
	flags := &flag.Issues{Job: parentFlags}

	return &naistrix.Command{
		Name:        "issue",
		Aliases:     []string{"issues"},
		Title:       "Show issues for a job.",
		Description: "Lists all active issues detected for a specific job, such as failed runs, configuration errors, or runtime problems.",
		Args: []naistrix.Argument{
			{Name: "name", Prompt: "Name of the job to show issues for", ChoicesFunc: jobNameChoices(parentFlags)},
		},
		Flags: flags,
		RunFunc: func(ctx context.Context, args *naistrix.Arguments, out *naistrix.OutputWriter) error {
			ret, err := job.GetJobIssues(ctx, flags.Team, args.Get("name"), string(flags.Environment))
			if err != nil {
				return err
			}
			if len(ret) == 0 {
				out.Println("No issues found for job.")
				return nil
			}

			if flags.Output == "json" {
				return out.JSON(output.JSONWithPrettyOutput()).Render(ret)
			}

			return out.Table().Render(ret)
		},
	}
}
