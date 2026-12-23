package command

import (
	"context"
	"strings"
	"time"

	"github.com/nais/cli/internal/job"
	"github.com/nais/cli/internal/job/command/flag"
	"github.com/nais/cli/internal/naisapi/gql"
	"github.com/nais/cli/internal/validation"
	"github.com/nais/naistrix"
	"github.com/nais/naistrix/output"
)

func runStatus(parentFlags *flag.Job) *naistrix.Command {
	flags := &flag.RunStatus{Job: parentFlags}
	return &naistrix.Command{
		Name:        "status",
		Title:       "Show status and instances for a job run.",
		Description: "Shows the outcome and observed instances for the latest job run. Use <info>--run-name</info> to inspect a specific run.",
		Args: []naistrix.Argument{
			{Name: "job", Prompt: "Name of the job", ChoicesFunc: jobNameChoices(parentFlags)},
		},
		Flags:             flags,
		ValidateFlagsFunc: validation.RequireEnvironmentFlag(flags),
		Examples: []naistrix.CommandExample{
			{Description: "Inspect the latest run in dev.", Command: "my-job -e dev"},
			{Description: "Inspect a specific run in dev.", Command: "my-job --run-name my-job-20261015-120000 -e dev"},
		},
		RunFunc: func(ctx context.Context, args *naistrix.Arguments, out *naistrix.OutputWriter) error {
			status, err := job.GetRunStatus(ctx, flags.Team, string(flags.Environment), args.Get("job"), string(flags.RunName))
			if err != nil {
				return err
			}
			if flags.Output == "json" {
				return out.JSON(output.JSONWithPrettyOutput()).Render(status)
			}
			return renderRunStatus(out, status, flags.Team)
		},
	}
}

func renderRunStatus(out *naistrix.OutputWriter, status *job.RunStatus, team string) error {
	out.Printf("%s / %s (%s): %s\n", status.Job, status.Run, status.Environment, status.State)
	if status.Message != "" && !strings.EqualFold(status.Message, string(status.State)) {
		out.Println(status.Message)
	}
	if len(status.Instances) == 0 {
		out.Println("No instances observed for this run.")
		out.Printf("Check workload history: nais job events %s -t %s -e %s\n", status.Job, team, status.Environment)
		return nil
	}

	type row struct {
		Name, State, Image string
		Restarts           int
		Created            string
	}
	rows := make([]row, 0, len(status.Instances))
	for _, inst := range status.Instances {
		label := string(inst.State)
		if inst.State == gql.JobRunInstanceStatePending {
			label = "Waiting for placement"
		}
		rows = append(rows, row{inst.Name, label, inst.Image, inst.Restarts, inst.Created.Format(time.RFC3339)})
	}
	if err := out.Table().Render(rows); err != nil {
		return err
	}
	for _, inst := range status.Instances {
		if inst.Message != "" {
			out.Printf("  %s: %s\n", inst.Name, inst.Message)
		}
		if inst.LastExit != nil {
			out.Printf("  %s last exit: %s\n", inst.Name, inst.LastExit)
		}
	}
	return nil
}
