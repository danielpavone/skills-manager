package skillssh

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type FakeNpxExecutable string

func (script FakeNpxExecutable) Install(t *testing.T) {
	t.Helper()
	path := t.TempDir()
	if err := os.WriteFile(filepath.Join(path, "npx"), []byte("#!/bin/sh\n"+string(script)), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", path)
}

func TestExecFactoryRunsNpxWithWorkingDirectoryArgumentsAndStreams(t *testing.T) {
	FakeNpxExecutable(`read -r line
printf '%s\n' "$PWD" "$@" "$line"
printf '%s\n' 'diagnostic' >&2
exit 17`).Install(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	command, err := (ExecFactory{}).NewCommand(t.Context(), root, []string{"skills", "add", "./with spaces"})
	if err != nil {
		t.Fatal(err)
	}
	assertInteractiveExecution(t, command, root)
}

func assertInteractiveExecution(t *testing.T, command InteractiveCommand, root string) {
	t.Helper()
	var output, diagnostics bytes.Buffer
	command.SetStdin(strings.NewReader("terminal input\n"))
	command.SetStdout(&output)
	command.SetStderr(&diagnostics)
	if err := InstallationError(command.Run()); err == nil || !strings.Contains(err.Error(), `skills_cli_failed "npx": código de saída 17, esperado 0`) {
		t.Fatalf("error = %v, want skills_cli_failed with exit code 17", err)
	}
	want := root + "\nskills\nadd\n./with spaces\nterminal input\n"
	if output.String() != want || diagnostics.String() != "diagnostic\n" {
		t.Fatalf("stdout = %q, want %q; stderr = %q, want diagnostic", output.String(), want, diagnostics.String())
	}
}

func TestExecFactoryRejectsMissingNpxBeforeExecution(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	command, err := (ExecFactory{}).NewCommand(t.Context(), t.TempDir(), []string{"skills", "add", "owner/repo"})
	want := `skills_cli_unavailable "npx": esperado Node.js 22.20 ou superior no PATH para executar o skills.sh`
	if command != nil || err == nil || err.Error() != want {
		t.Fatalf("NewCommand = %v, %v, want no command and %q", command, err, want)
	}
	assertSourceCommandError(t, err, ErrorCLIUnavailable, `"npx"`, "Node.js 22.20")
}

func TestExecFactoryCapturedListingEnvironment(t *testing.T) {
	FakeNpxExecutable(`printf '%s\n' "$npm_config_yes $NO_COLOR $FORCE_COLOR $CI $ACCESSIBLE"`).Install(t)
	t.Setenv("npm_config_yes", "false")
	command, err := (ExecFactory{}).NewSourceListCommand(t.Context(), t.TempDir(), []string{"skills", "add", "owner/repo", "--list"})
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	command.SetStdout(&output)
	if err := command.Run(); err != nil || output.String() != "true 1 0 1 1\n" {
		t.Fatalf("command output = %q, error = %v; want noninteractive npm and plain list output", output.String(), err)
	}
}

func TestInstallationErrorReportsStartFailureAndPreservesCause(t *testing.T) {
	cause := errors.New("start failed")
	err := InstallationError(cause)
	if !errors.Is(err, cause) || !strings.Contains(err.Error(), `skills_cli_failed "npx": esperado executar npx skills add`) {
		t.Fatalf("error = %v, want process failure wrapping %v", err, cause)
	}
	if err := InstallationError(nil); err != nil {
		t.Fatalf("InstallationError(nil) = %v, want nil", err)
	}
}
