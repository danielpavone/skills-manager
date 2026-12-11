package folderdialog

import (
	"context"
	"errors"
	"os/exec"
	"strings"
)

type Output struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

type Runner interface {
	Run(ctx context.Context, program string, args []string) (Output, error)
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, program string, args []string) (Output, error) {
	var stdout, stderr strings.Builder
	command := exec.CommandContext(ctx, program, args...)
	command.Stdout, command.Stderr = &stdout, &stderr
	runErr := command.Run()
	output := Output{Stdout: stdout.String(), Stderr: stderr.String()}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return output, ctxErr
	}
	var exited *exec.ExitError
	if errors.As(runErr, &exited) {
		output.ExitCode = exited.ExitCode()
		return output, nil
	}
	return output, runErr
}
