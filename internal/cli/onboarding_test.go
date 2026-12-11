package cli

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danielpavone/skills-manager/internal/agentdir"
	"github.com/danielpavone/skills-manager/internal/app"
	"github.com/danielpavone/skills-manager/internal/catalog"
	"github.com/danielpavone/skills-manager/internal/config"
	"github.com/danielpavone/skills-manager/internal/project"
)

type FakeCatalogRootChooser struct {
	root   string
	err    error
	starts []string
}

func (f *FakeCatalogRootChooser) ChooseCatalogRoot(ctx context.Context, start string, confirm func(context.Context, string) (config.CatalogConfig, error)) (config.CatalogConfig, error) {
	f.starts = append(f.starts, start)
	if f.err != nil {
		return config.CatalogConfig{}, f.err
	}
	return confirm(ctx, f.root)
}

type FakeConfiguredProjectUseCase struct {
	store config.JSONStore
	calls int
}

func (f *FakeConfiguredProjectUseCase) Manage(ctx context.Context, _ string) (project.BatchResult, error) {
	f.calls++
	if _, err := f.store.Load(ctx); err != nil {
		return project.BatchResult{}, err
	}
	return project.BatchResult{Results: []project.OperationResult{{SkillName: "tdd", Action: project.ActionInstall, Outcome: project.OutcomeInstalled}}}, nil
}

type onboardingFixture struct {
	store   config.JSONStore
	manager *FakeConfiguredProjectUseCase
	output  bytes.Buffer
	errors  bytes.Buffer
}

func newOnboardingRunner(t *testing.T, chooser CatalogRootChooser) (Runner, *onboardingFixture) {
	t.Helper()
	fixture := &onboardingFixture{store: config.NewJSONStore(filepath.Join(t.TempDir(), "settings"))}
	fixture.manager = &FakeConfiguredProjectUseCase{store: fixture.store}
	configurator := app.NewCatalogConfigurator(fixture.store, catalog.NewFilesystemReader())
	runner := NewRunnerWithProject(configurator, fixture.manager, "/project", "dev", &fixture.output, &fixture.errors)
	if chooser == nil {
		return runner, fixture
	}
	return runner.WithCatalogRootChooser(chooser, func() (string, error) { return "/home/alice", nil }), fixture
}

func TestRunnerOnboardsCatalogWhenConfigIsMissing(t *testing.T) {
	root := t.TempDir()
	catalogPath := agentdir.SkillsPath(root, agentdir.Claude)
	createCLISkill(t, catalogPath)
	chooser := &FakeCatalogRootChooser{root: root}
	runner, fixture := newOnboardingRunner(t, chooser)

	if exitCode := runner.Run(context.Background(), nil); exitCode != SuccessExitCode {
		t.Fatalf("Run() exit code = %d, want 0; error = %s", exitCode, fixture.errors.String())
	}
	saved, err := fixture.store.Load(context.Background())
	if err != nil || saved.CatalogPath != catalogPath || saved.TargetDirectory != agentdir.Claude {
		t.Fatalf("saved = %#v, %v; want detected .claude catalog %q", saved, err, catalogPath)
	}
	if len(chooser.starts) != 1 || chooser.starts[0] != "/home/alice" || fixture.manager.calls != 2 {
		t.Fatalf("chooser starts = %v, manage calls = %d; want home start and a second manage", chooser.starts, fixture.manager.calls)
	}
	output := fixture.output.String()
	if !strings.Contains(output, "catálogo configurado: "+catalogPath) || !strings.Contains(output, "instaladas:\n- tdd") {
		t.Fatalf("output = %q, want configured catalog then summary", output)
	}
}

func TestRunnerReportsCancellationWhenOnboardingIsCanceled(t *testing.T) {
	chooser := &FakeCatalogRootChooser{err: app.ErrSelectionCanceled}
	runner, fixture := newOnboardingRunner(t, chooser)

	if exitCode := runner.Run(context.Background(), nil); exitCode != SuccessExitCode {
		t.Fatalf("Run() exit code = %d, want 0", exitCode)
	}
	if !strings.Contains(fixture.output.String(), "operação cancelada") || fixture.manager.calls != 1 {
		t.Fatalf("output = %q, manage calls = %d; want cancellation without managing", fixture.output.String(), fixture.manager.calls)
	}
	if _, err := fixture.store.Load(context.Background()); !isConfigMissing(err) {
		t.Fatalf("store error = %v, want config still missing", err)
	}
}

func TestRunnerKeepsConfigMissingErrorWithoutChooser(t *testing.T) {
	runner, fixture := newOnboardingRunner(t, nil)
	if exitCode := runner.Run(context.Background(), nil); exitCode != FailureExitCode {
		t.Fatalf("Run() exit code = %d, want 1", exitCode)
	}
	if !strings.Contains(fixture.errors.String(), "config_missing") {
		t.Fatalf("error output = %q, want config_missing", fixture.errors.String())
	}
}

func TestRunnerDoesNotOnboardForOtherProjectErrors(t *testing.T) {
	chooser := &FakeCatalogRootChooser{}
	manager := &FakeProjectUseCase{err: errors.New("catalog_invalid")}
	var output, errorOutput bytes.Buffer
	runner := NewRunnerWithProject(app.NewCatalogConfigurator(config.NewJSONStore(t.TempDir()), catalog.NewFilesystemReader()), manager, "/project", "dev", &output, &errorOutput).
		WithCatalogRootChooser(chooser, func() (string, error) { return "/home/alice", nil })

	if exitCode := runner.Run(context.Background(), nil); exitCode != FailureExitCode || len(chooser.starts) != 0 {
		t.Fatalf("exit code = %d, chooser starts = %v; want failure without chooser", exitCode, chooser.starts)
	}
}
