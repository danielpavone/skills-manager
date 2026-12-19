package tui

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/danielpavone/skills-manager/internal/agentdir"
	"github.com/danielpavone/skills-manager/internal/app"
	"github.com/danielpavone/skills-manager/internal/catalog"
	"github.com/danielpavone/skills-manager/internal/config"
	"github.com/danielpavone/skills-manager/internal/project"
)

type FakeCatalogSwitcher struct {
	active    config.CatalogConfig
	detectErr error
	roots     []string
	preferred []agentdir.Directory
}

func (f *FakeCatalogSwitcher) Show(context.Context) (config.CatalogConfig, error) {
	return f.active, nil
}

func (f *FakeCatalogSwitcher) SetDetected(_ context.Context, root string, preferred agentdir.Directory) (config.CatalogConfig, error) {
	f.roots = append(f.roots, root)
	f.preferred = append(f.preferred, preferred)
	if f.detectErr != nil {
		return config.CatalogConfig{}, f.detectErr
	}
	catalogPath := agentdir.SkillsPath(root, agentdir.Claude)
	return config.CatalogConfig{SchemaVersion: config.CurrentSchemaVersion, CatalogPath: catalogPath, TargetDirectory: agentdir.Claude}, nil
}

func activeCatalog(catalogPath string, target agentdir.Directory) config.CatalogConfig {
	return config.CatalogConfig{SchemaVersion: config.CurrentSchemaVersion, CatalogPath: catalogPath, TargetDirectory: target}
}

func modelWithCatalogSwitch(switcher *FakeCatalogSwitcher, reloader AssessmentReloader) Model {
	model := NewModel(testAssessments()).WithCatalogAdditions(nil, reloader)
	options := catalogSwitchOptions{switcher: switcher, dialog: &FakeFolderDialog{}, folders: testFolderTree()}
	model.catalogSwitch = catalogSwitchState{options: options, home: "/home/alice", active: switcher.active}
	return model
}

func TestListFooterIncludesCatalogShortcutWithinEightyColumns(t *testing.T) {
	view := ansi.Strip(NewModel(testAssessments()).View().Content)
	assertContains(t, view, "c catálogo")
	assertContains(t, view, "q sair")
	assertLinesFitWidth(t, view, 80)
}

func TestPressingCWithoutSwitcherShowsUnavailableStatus(t *testing.T) {
	model := updateModel(t, NewModel(testAssessments()), keyPress("c"))
	if model.phase != phaseList {
		t.Fatalf("phase = %q, want list", model.phase)
	}
	assertContains(t, ansi.Strip(model.View().Content), "troca de catálogo indisponível")
}

func TestPressingCDuringSearchTypesIntoFilter(t *testing.T) {
	switcher := &FakeCatalogSwitcher{active: activeCatalog("/repos/Alpha/.claude/skills", agentdir.Claude)}
	model := updateModel(t, modelWithCatalogSwitch(switcher, &FakeAssessmentReloader{}), keyPress("/"))
	model = updateModel(t, model, keyPress("c"))
	if model.phase != phaseList || model.list.FilterInput.Value() != "c" {
		t.Fatalf("phase = %q, filter = %q; want c typed into search", model.phase, model.list.FilterInput.Value())
	}
}

func TestCatalogSwitchOpensBrowserAtActiveRoot(t *testing.T) {
	cases := map[string]string{"/repos/Alpha/.claude/skills": "/repos/Alpha", "/repos/beta/nested": "/repos/beta"}
	for catalogPath, wantStart := range cases {
		switcher := &FakeCatalogSwitcher{active: activeCatalog(catalogPath, agentdir.Claude)}
		model := updateModel(t, modelWithCatalogSwitch(switcher, &FakeAssessmentReloader{}), keyPress("c"))
		if model.phase != phaseCatalogSwitch || model.catalogSwitch.browser.dir != wantStart {
			t.Fatalf("catalog %q: phase = %q, browser dir = %q; want %q", catalogPath, model.phase, model.catalogSwitch.browser.dir, wantStart)
		}
		assertContains(t, ansi.Strip(model.View().Content), "Escolha o repositório de skills")
	}
}

func TestCatalogSwitchReloadsListClearsChoicesAndShowsNewCatalog(t *testing.T) {
	reloaded := []project.LinkAssessment{makeAssessment("installed", project.LinkInstalled), makeAssessment("absent", project.LinkAbsent)}
	reloader := &FakeAssessmentReloader{assessments: reloaded}
	switcher := &FakeCatalogSwitcher{active: activeCatalog("/repos/Alpha/.agents/skills", agentdir.Devin)}
	model := toggleInstalledAndAbsent(t, modelWithCatalogSwitch(switcher, reloader))
	assertContains(t, ansi.Strip(model.View().Content), "Selecione as skills deste projeto • catálogo: /repos/Alpha")

	model = switchCatalogTo(t, model, "h", "j")
	if !slices.Equal(switcher.roots, []string{"/repos/beta"}) || switcher.preferred[0] != agentdir.Devin {
		t.Fatalf("SetDetected roots = %v, preferred = %v; want /repos/beta with active .devin", switcher.roots, switcher.preferred)
	}
	if model.phase != phaseList || reloader.calls != 1 || len(model.userChoices) != 0 {
		t.Fatalf("phase = %q, reloads = %d, choices = %v; want list reloaded without old choices", model.phase, reloader.calls, model.userChoices)
	}
	if !model.selected["installed"] || model.selected["absent"] {
		t.Fatalf("selected = %v, want installed state from the new catalog", model.selected)
	}
	view := ansi.Strip(model.View().Content)
	assertContains(t, view, "catálogo: /repos/beta\n")
	assertContains(t, view, "catálogo: /repos/beta/.claude/skills • destino: .claude/skills")
}

func switchCatalogTo(t *testing.T, model Model, keys ...string) Model {
	t.Helper()
	model = updateModel(t, model, keyPress("c"))
	for _, key := range keys {
		model = updateModel(t, model, keyPress(key))
	}
	model = updateModel(t, model, keyPress("enter"))
	updated, cmd := model.Update(keyPress("s"))
	if cmd == nil {
		t.Fatal("s returned no confirm command")
	}
	return updateModel(t, updated.(Model), cmd())
}

func TestCatalogSwitchErrorKeepsBrowserOpen(t *testing.T) {
	switcher := &FakeCatalogSwitcher{active: activeCatalog("/repos/Alpha/.agents/skills", agentdir.Agents), detectErr: errors.New(`catalog_invalid "/repos/beta/.agents/skills"`)}
	reloader := &FakeAssessmentReloader{}
	model := switchCatalogTo(t, modelWithCatalogSwitch(switcher, reloader), "h", "j")
	if model.phase != phaseCatalogSwitch || reloader.calls != 0 {
		t.Fatalf("phase = %q, reloads = %d; want browser still open", model.phase, reloader.calls)
	}
	assertContains(t, ansi.Strip(model.View().Content), `erro: catalog_invalid "/repos/beta/.agents/skills"`)
}

func TestCatalogSwitchReloadFailureKeepsCurrentListAndReportsError(t *testing.T) {
	reloader := &FakeAssessmentReloader{err: errors.New("inspect_failed")}
	switcher := &FakeCatalogSwitcher{active: activeCatalog("/repos/Alpha/.agents/skills", agentdir.Agents)}
	model := switchCatalogTo(t, toggleInstalledAndAbsent(t, modelWithCatalogSwitch(switcher, reloader)), "h", "j")
	if model.phase != phaseList || len(model.list.Items()) != len(testAssessments()) || len(model.userChoices) != 0 {
		t.Fatalf("phase = %q, items = %d, choices = %v; want current list without old choices", model.phase, len(model.list.Items()), model.userChoices)
	}
	assertContains(t, ansi.Strip(model.View().Content), "erro: inspect_failed")
}

func TestCatalogSwitchEscReturnsToListAndCtrlCQuits(t *testing.T) {
	switcher := &FakeCatalogSwitcher{active: activeCatalog("/repos/Alpha/.agents/skills", agentdir.Agents)}
	model := updateModel(t, modelWithCatalogSwitch(switcher, &FakeAssessmentReloader{}), keyPress("c"))
	model = updateModel(t, model, keyPress("esc"))
	if model.phase != phaseList || len(switcher.roots) != 0 {
		t.Fatalf("phase = %q, roots = %v; want list without switching", model.phase, switcher.roots)
	}
	model = updateModel(t, model, keyPress("c"))
	updated, cmd := model.Update(keyPress("ctrl+c"))
	if updated.(Model).phase != phaseCanceled || cmd == nil {
		t.Fatalf("phase = %q, cmd = %v; want canceled with quit", updated.(Model).phase, cmd)
	}
}

func TestCatalogSwitchBrowserFollowsWindowSize(t *testing.T) {
	switcher := &FakeCatalogSwitcher{active: activeCatalog("/repos/Alpha/.agents/skills", agentdir.Agents)}
	model := updateModel(t, modelWithCatalogSwitch(switcher, &FakeAssessmentReloader{}), keyPress("c"))
	model = updateModel(t, model, tea.WindowSizeMsg{Width: 36, Height: 9})
	view := ansi.Strip(model.View().Content)
	assertLinesFitWidth(t, view, 36)
	if lines := strings.Count(view, "\n") + 1; lines > 9 {
		t.Fatalf("view has %d lines, want at most 9:\n%s", lines, view)
	}
}

func TestSelectionUIWithCatalogSwitchSwitchesRepositoryAndLinksIntoNewTarget(t *testing.T) {
	base := t.TempDir()
	projectPath := filepath.Join(base, "project")
	mustMkdir(t, projectPath)
	writeSkill(t, agentdir.SkillsPath(filepath.Join(base, "first"), agentdir.Agents), "alpha")
	secondCatalog := agentdir.SkillsPath(filepath.Join(base, "second"), agentdir.Claude)
	writeSkill(t, secondCatalog, "beta")
	steps := []sessionStep{
		{waitFor: "alpha", send: "c"},
		{waitFor: "Escolha o repositório de skills", send: "h"},
		{waitFor: "[catálogo .claude]", send: "jj\r"},
		{waitFor: "✓ catálogo em .claude/skills", send: "s"},
		{waitFor: "destino: .claude/skills", send: " \r"},
		{waitFor: "confirmar alterações", send: "\r"},
		{waitFor: "operação concluída com sucesso", send: "q"},
	}
	result, err, rendered := runCatalogSwitchSession(t, base, projectPath, steps)
	if err != nil {
		t.Fatalf("Manage() error = %v\nrendered=%q", err, rendered)
	}
	linkPath := filepath.Join(projectPath, ".claude", "skills", "beta")
	if target, linkErr := os.Readlink(linkPath); linkErr != nil || target != filepath.Join(secondCatalog, "beta") {
		t.Fatalf("link = %q, %v; want beta from second catalog (result=%#v)", target, linkErr, result)
	}
}

func runCatalogSwitchSession(t *testing.T, base, projectPath string, steps []sessionStep) (project.BatchResult, error, string) {
	t.Helper()
	store := config.NewJSONStore(filepath.Join(base, "settings"))
	first := activeCatalog(agentdir.SkillsPath(filepath.Join(base, "first"), agentdir.Agents), agentdir.Agents)
	if err := store.Save(context.Background(), first); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	reader := catalog.NewFilesystemReader()
	return runScriptedSession(t, steps, func(ctx context.Context, input io.Reader, output io.Writer) (project.BatchResult, error) {
		selection := NewSelectionUI(input, output).
			WithCatalogSwitch(app.NewCatalogConfigurator(store, reader), &FakeFolderDialog{}).
			WithFolderBrowser(catalog.NewFilesystemFolders(), func() (string, error) { return base, nil }).
			WithWindowSize(80, 24)
		manager := app.NewManageProject(store, reader, project.NewFilesystemLinks(), selection)
		return manager.Manage(ctx, projectPath)
	})
}

func writeSkill(t *testing.T, catalogPath, name string) {
	t.Helper()
	mustMkdir(t, filepath.Join(catalogPath, name))
	if err := os.WriteFile(filepath.Join(catalogPath, name, "SKILL.md"), []byte("# "+name), 0600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", path, err)
	}
}

func TestFinishCatalogSwitchKeepsPreviousActiveCatalogOnReloadError(t *testing.T) {
	previous := activeCatalog("/home/alice/first/.agents/skills", agentdir.Agents)
	next := activeCatalog("/home/alice/second/.claude/skills", agentdir.Claude)
	reloader := &FakeAssessmentReloader{err: context.DeadlineExceeded}
	model := modelWithCatalogSwitch(&FakeCatalogSwitcher{active: previous}, reloader)
	model.catalogSwitch.active = previous

	updated, _ := model.finishCatalogSwitch(next)
	result := updated.(Model)
	if result.catalogSwitch.active != previous {
		t.Fatalf("active catalog = %#v, want previous %#v preserved on reload error", result.catalogSwitch.active, previous)
	}
	if result.listStatus.tone != statusError {
		t.Fatalf("status = %#v, want error banner", result.listStatus)
	}
}
