package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/danielpavone/skills-manager/internal/app"
	"github.com/danielpavone/skills-manager/internal/skillssh"
)

type FakeCatalogAddUseCase struct {
	command    *FakeInteractiveCommand
	prepareErr error
	result     app.CatalogAddResult
	finishErr  error
	source     string
	extras     []string
	finished   *FakeInteractiveCommand
	runErr     error
}

func (f *FakeCatalogAddUseCase) Prepare(_ context.Context, source string, extras []string) (app.PreparedCatalogAdd, error) {
	f.source, f.extras = source, extras
	return app.PreparedCatalogAdd{Command: f.command}, f.prepareErr
}

func (f *FakeCatalogAddUseCase) Finish(_ context.Context, prepared app.PreparedCatalogAdd, runErr error) (app.CatalogAddResult, error) {
	f.finished = prepared.Command.(*FakeInteractiveCommand)
	f.runErr = runErr
	return f.result, f.finishErr
}

type FakeInteractiveCommand struct {
	input       io.Reader
	output      io.Writer
	diagnostics io.Writer
	runCalls    int
	err         error
}

func (f *FakeInteractiveCommand) Run() error {
	f.runCalls++
	return f.err
}

func (f *FakeInteractiveCommand) SetStdin(input io.Reader)   { f.input = input }
func (f *FakeInteractiveCommand) SetStdout(output io.Writer) { f.output = output }
func (f *FakeInteractiveCommand) SetStderr(output io.Writer) { f.diagnostics = output }

func TestRunnerAddPassesArgumentsAndTerminalStreams(t *testing.T) {
	var output, diagnostics bytes.Buffer
	input := strings.NewReader("terminal input\n")
	command := &FakeInteractiveCommand{}
	add := &FakeCatalogAddUseCase{command: command, result: app.CatalogAddResult{
		CatalogPath: "/central/.agents/skills", AddedSkillNames: []string{"a", "b"},
	}}
	runner := NewRunner(app.CatalogConfigurator{}, "dev", &output, &diagnostics).WithCatalogAdd(add, input)
	assertAddOutput(t, runner.Run(t.Context(), []string{"add", "owner/repo", "-y"}), 0, &output, &diagnostics,
		"skills adicionadas ao catálogo /central/.agents/skills: a, b\n", "")
	if add.source != "owner/repo" || !slices.Equal(add.extras, []string{"-y"}) || add.finished != command || command.runCalls != 1 {
		t.Fatalf("add = %+v, run calls = %d; want source, extras and exactly one execution", add, command.runCalls)
	}
	if command.input != input || command.output != &output || command.diagnostics != &diagnostics {
		t.Fatal("expected the runner's stdin, stdout and stderr to reach the command")
	}
}

func TestRunnerAddReportsNoNewSkills(t *testing.T) {
	var output, diagnostics bytes.Buffer
	add := &FakeCatalogAddUseCase{command: &FakeInteractiveCommand{}, result: app.CatalogAddResult{CatalogPath: "/central/.agents/skills"}}
	runner := NewRunner(app.CatalogConfigurator{}, "dev", &output, &diagnostics).WithCatalogAdd(add, nil)
	assertAddOutput(t, runner.Run(t.Context(), []string{"add", "owner/repo"}), 0, &output, &diagnostics,
		"nenhuma skill nova no catálogo /central/.agents/skills\n", "")
}

func TestRunnerAddRejectsEachInvalidInvocation(t *testing.T) {
	for _, args := range [][]string{{}, {""}, {"-y"}, {"owner/repo", "-g"}, {"owner/repo", "--global"}, {"owner/repo", "--global=true"}, {"owner/repo", "-yg"}, {"owner/repo", "--all"}} {
		assertAddUsage(t, args)
	}
}

func assertAddUsage(t *testing.T, args []string) {
	t.Helper()
	var output, diagnostics bytes.Buffer
	add := app.NewCatalogAdder(nil, nil, nil, "", nil)
	runner := NewRunner(app.CatalogConfigurator{}, "dev", &output, &diagnostics).WithCatalogAdd(add, nil)
	code := runner.Run(t.Context(), append([]string{"add"}, args...))
	if code != UsageExitCode || output.Len() != 0 || !strings.HasSuffix(diagnostics.String(), "skills-manager: uso: "+addInvocation+"\n") {
		t.Fatalf("add %q = %d, stdout %q, stderr %q; want usage error", args, code, output.String(), diagnostics.String())
	}
	if slices.Equal(args, []string{"owner/repo", "-g"}) {
		want := "skills-manager: opção \"-g\" não suportada: o skills-manager instala somente no catálogo central; esperado opções de escopo de projeto\n"
		if !strings.HasPrefix(diagnostics.String(), want) {
			t.Errorf("stderr = %q, want prefix %q", diagnostics.String(), want)
		}
	}
}

func TestRunnerAddReturnsUsageAfterImplicitList(t *testing.T) {
	var output, diagnostics bytes.Buffer
	command := &FakeInteractiveCommand{}
	add := &FakeCatalogAddUseCase{command: command, result: app.CatalogAddResult{Mode: skillssh.AddListForSelection}}
	runner := NewRunner(app.CatalogConfigurator{}, "dev", &output, &diagnostics).WithCatalogAdd(add, nil)
	want := "skills-manager: informe --skill <nome...> (ou --skill '*') para instalar no catálogo\nskills-manager: uso: " + addInvocation + "\n"
	assertAddOutput(t, runner.Run(t.Context(), []string{"add", "owner/repo", "--skill="}), 2, &output, &diagnostics, "", want)
	if command.runCalls != 1 {
		t.Fatalf("command runs = %d, want 1", command.runCalls)
	}
}

func TestRunnerAddReturnsSuccessWithoutSummaryAfterExplicitList(t *testing.T) {
	var output, diagnostics bytes.Buffer
	add := &FakeCatalogAddUseCase{command: &FakeInteractiveCommand{}, result: app.CatalogAddResult{Mode: skillssh.AddList}}
	runner := NewRunner(app.CatalogConfigurator{}, "dev", &output, &diagnostics).WithCatalogAdd(add, nil)
	assertAddOutput(t, runner.Run(t.Context(), []string{"add", "owner/repo", "-l", "--skill="}), 0, &output, &diagnostics, "", "")
}

type FakeListExit struct{}

func (FakeListExit) Error() string { return "exit status 7" }
func (FakeListExit) ExitCode() int { return 7 }

func TestRunnerAddReturnsListFailureWithoutUsage(t *testing.T) {
	for mode, code := range map[skillssh.AddMode]int{skillssh.AddList: 7, skillssh.AddListForSelection: 1} {
		var output, diagnostics bytes.Buffer
		runErr := FakeListExit{}
		add := &FakeCatalogAddUseCase{command: &FakeInteractiveCommand{err: runErr},
			result: app.CatalogAddResult{Mode: mode}, finishErr: skillssh.InstallationError(runErr)}
		runner := NewRunner(app.CatalogConfigurator{}, "dev", &output, &diagnostics).WithCatalogAdd(add, nil)
		args := []string{"add", "owner/repo", "--skill="}
		if mode == skillssh.AddList {
			args = append(args, "--list")
		}
		assertAddOutput(t, runner.Run(t.Context(), args), code, &output, &diagnostics,
			"", "skills-manager: "+add.finishErr.Error()+"\n")
	}
}

func TestRunnerAddReportsPreparationFailuresToStderr(t *testing.T) {
	failures := []string{"config_missing", "config_invalid", "catalog_root_unresolved", "skills_cli_unavailable"}
	for _, failure := range failures {
		var output, diagnostics bytes.Buffer
		add := &FakeCatalogAddUseCase{prepareErr: errors.New(failure)}
		runner := NewRunner(app.CatalogConfigurator{}, "dev", &output, &diagnostics).WithCatalogAdd(add, nil)
		assertAddOutput(t, runner.Run(t.Context(), []string{"add", "owner/repo"}), 1, &output, &diagnostics,
			"", "skills-manager: "+failure+"\n")
	}
}

func TestRunnerAddPassesRunFailureToFinishAndReportsIt(t *testing.T) {
	var output, diagnostics bytes.Buffer
	runErr := errors.New("exit status 7")
	finishErr := errors.New("skills_cli_failed: código de saída 7, esperado 0: exit status 7")
	add := &FakeCatalogAddUseCase{command: &FakeInteractiveCommand{err: runErr}, finishErr: finishErr}
	runner := NewRunner(app.CatalogConfigurator{}, "dev", &output, &diagnostics).WithCatalogAdd(add, nil)
	assertAddOutput(t, runner.Run(t.Context(), []string{"add", "owner/repo"}), 1, &output, &diagnostics,
		"", "skills-manager: "+finishErr.Error()+"\n")
	if add.runErr != runErr {
		t.Fatalf("Finish received %v, want %v", add.runErr, runErr)
	}
}

func TestRunnerUsageMentionsAddAndPreservesExistingConstructors(t *testing.T) {
	var output, diagnostics bytes.Buffer
	runner := NewRunner(app.CatalogConfigurator{}, "dev", &output, &diagnostics)
	for _, args := range [][]string{{"unknown"}, {"config"}, {"config", "set"}} {
		diagnostics.Reset()
		if code := runner.Run(t.Context(), args); code != UsageExitCode || !strings.Contains(diagnostics.String(), addInvocation) {
			t.Fatalf("Run(%q) = %d, stderr = %q; want usage mentioning add", args, code, diagnostics.String())
		}
	}
	diagnostics.Reset()
	assertAddOutput(t, runner.Run(t.Context(), []string{"add", "owner/repo"}), 1, &output, &diagnostics,
		"", "skills-manager: comando \"add\" indisponível: esperado caso de uso de adição ao catálogo configurado\n")
}

func assertAddOutput(t *testing.T, code, wantCode int, output, diagnostics *bytes.Buffer, wantOutput, wantDiagnostics string) {
	t.Helper()
	if code != wantCode || output.String() != wantOutput || diagnostics.String() != wantDiagnostics {
		t.Fatalf("exit = %d, stdout = %q, stderr = %q; want %d, %q, %q", code, output.String(), diagnostics.String(), wantCode, wantOutput, wantDiagnostics)
	}
}
