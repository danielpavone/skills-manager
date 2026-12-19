package skillssh

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
)

type InteractiveCommand interface {
	Run() error
	SetStdin(io.Reader)
	SetStdout(io.Writer)
	SetStderr(io.Writer)
}

type ExecFactory struct{}

func (ExecFactory) NewCommand(ctx context.Context, root string, args []string) (InteractiveCommand, error) {
	return newSkillsCommand(ctx, root, args, false)
}

func (ExecFactory) NewSourceListCommand(ctx context.Context, root string, args []string) (InteractiveCommand, error) {
	return newSkillsCommand(ctx, root, args, true)
}

func newSkillsCommand(ctx context.Context, root string, args []string, capture bool) (InteractiveCommand, error) {
	command := exec.CommandContext(ctx, "npx", args...)
	if command.Err != nil {
		return nil, &CommandError{Code: ErrorCLIUnavailable, message: ` "npx": esperado Node.js 22.20 ou superior no PATH para executar o skills.sh`, cause: command.Err}
	}
	command.Dir = root
	command.Env = append(command.Environ(), "npm_config_yes=true")
	if capture {
		command.Env = append(command.Env, "NO_COLOR=1", "FORCE_COLOR=0", "CI=1", "ACCESSIBLE=1")
		return newSourceListExec(ctx, command), nil
	}
	return &execCommand{command}, nil
}

type execCommand struct {
	*exec.Cmd
}

func (c *execCommand) SetStdin(input io.Reader) {
	c.Stdin = input
}

func (c *execCommand) SetStdout(output io.Writer) {
	c.Stdout = output
}

func (c *execCommand) SetStderr(output io.Writer) {
	c.Stderr = output
}

func InstallationError(err error) error {
	if err == nil {
		return nil
	}
	if code, ok := ProcessExitCode(err); ok {
		return &CommandError{Code: ErrorCLIFailed, message: fmt.Sprintf(` "npx": código de saída %d, esperado 0: %s`, code, err), cause: err}
	}
	return &CommandError{Code: ErrorCLIFailed, message: fmt.Sprintf(` "npx": esperado executar npx skills add: %s`, err), cause: err}
}

func ProcessExitCode(err error) (int, bool) {
	var exited interface{ ExitCode() int }
	if !errors.As(err, &exited) {
		return 0, false
	}
	return exited.ExitCode(), true
}

type ErrorCode string

const (
	ErrorCLIUnavailable    ErrorCode = "skills_cli_unavailable"
	ErrorCLIFailed         ErrorCode = "skills_cli_failed"
	ErrorSourceSkillsEmpty ErrorCode = "source_skills_empty"
)

type CommandError struct {
	Code    ErrorCode
	message string
	cause   error
}

func (e *CommandError) Error() string {
	return string(e.Code) + e.message
}

func (e *CommandError) Unwrap() error {
	return e.cause
}
