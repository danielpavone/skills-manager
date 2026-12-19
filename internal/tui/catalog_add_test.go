package tui

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/danielpavone/skills-manager/internal/app"
	"github.com/danielpavone/skills-manager/internal/catalog"
	"github.com/danielpavone/skills-manager/internal/project"
)

type FakeInteractiveCommand struct {
	runErr error
	runs   int
}

func (c *FakeInteractiveCommand) Run() error {
	c.runs++
	return c.runErr
}

func (*FakeInteractiveCommand) SetStdin(io.Reader)  {}
func (*FakeInteractiveCommand) SetStdout(io.Writer) {}
func (*FakeInteractiveCommand) SetStderr(io.Writer) {}

type FakeCatalogAdditions struct {
	sourceSkills  []app.SourceSkill
	listErr       error
	listSources   []string
	listCtx       context.Context
	prepared      app.PreparedCatalogAdd
	prepareErr    error
	prepareSource string
	prepareArgs   []string
	prepareCalls  int
	finishResult  app.CatalogAddResult
	finishErr     error
	finishRunErr  error
	finishCalls   int
}

func (f *FakeCatalogAdditions) ListSourceSkills(ctx context.Context, source string) ([]app.SourceSkill, error) {
	f.listCtx = ctx
	f.listSources = append(f.listSources, source)
	if f.listErr != nil {
		return nil, f.listErr
	}
	return append([]app.SourceSkill(nil), f.sourceSkills...), nil
}

func (f *FakeCatalogAdditions) PrepareSelection(_ context.Context, source string, skillNames []string) (app.PreparedCatalogAdd, error) {
	f.prepareCalls++
	f.prepareSource = source
	f.prepareArgs = append([]string(nil), skillNames...)
	if f.prepareErr != nil {
		return app.PreparedCatalogAdd{}, f.prepareErr
	}
	return f.prepared, nil
}

func (f *FakeCatalogAdditions) Finish(_ context.Context, _ app.PreparedCatalogAdd, runErr error) (app.CatalogAddResult, error) {
	f.finishCalls++
	f.finishRunErr = runErr
	if f.finishErr != nil {
		return app.CatalogAddResult{}, f.finishErr
	}
	if runErr != nil {
		return app.CatalogAddResult{}, runErr
	}
	return f.finishResult, nil
}

type FakeAssessmentReloader struct {
	assessments []project.LinkAssessment
	err         error
	calls       int
}

func (f *FakeAssessmentReloader) Reload(context.Context) ([]project.LinkAssessment, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return append([]project.LinkAssessment(nil), f.assessments...), nil
}

func TestListFooterIncludesAddShortcut(t *testing.T) {
	model := NewModel(testAssessments())
	assertContains(t, ansi.Strip(model.View().Content), "a adicionar")
}

func TestPressingAWithoutDependenciesShowsUnavailableStatus(t *testing.T) {
	model := NewModel(testAssessments())
	updated, cmd := model.Update(keyPress("a"))
	model = updated.(Model)
	if model.phase != phaseList || cmd != nil {
		t.Fatalf("phase=%q cmd=%v, want phaseList and nil cmd", model.phase, cmd)
	}
	assertContains(t, ansi.Strip(model.View().Content), "indisponível")
}

func TestPressingADuringSearchTypesIntoFilterInsteadOfOpeningAdd(t *testing.T) {
	model := modelWithCatalogAdd(&FakeCatalogAdditions{}, &FakeAssessmentReloader{})
	model = updateModel(t, model, keyPress("/"))
	model = updateModel(t, model, keyPress("a"))
	if model.phase != phaseList {
		t.Fatalf("phase = %q, want phaseList while filtering", model.phase)
	}
	if got := model.list.FilterInput.Value(); got != "a" {
		t.Fatalf("filter value = %q, want %q", got, "a")
	}
}

func TestEmptySourceShowsGuidanceWithoutListing(t *testing.T) {
	additions := &FakeCatalogAdditions{}
	model := updateModel(t, modelWithCatalogAdd(additions, &FakeAssessmentReloader{}), keyPress("a"))
	updated, cmd := model.Update(keyPress("enter"))
	model = updated.(Model)
	if model.phase != phaseAddSource || cmd != nil || len(additions.listSources) != 0 {
		t.Fatalf("phase=%q cmd=%v listSources=%v, want stayed on source input", model.phase, cmd, additions.listSources)
	}
	assertContains(t, ansi.Strip(model.View().Content), "informe uma fonte")
}

func TestListSourceSkillsEmptyAndErrorsReturnToListWithoutClosingTUI(t *testing.T) {
	cases := []struct {
		name     string
		skills   []app.SourceSkill
		listErr  error
		expected string
	}{
		{name: "empty slice", skills: nil, expected: "source_skills_empty"},
		{name: "empty error", listErr: errors.New(`source_skills_empty "owner/repo": esperado pelo menos uma skill`), expected: "source_skills_empty"},
		{name: "cli unavailable", listErr: errors.New(`skills_cli_unavailable "npx": esperado Node.js`), expected: "skills_cli_unavailable"},
		{name: "catalog root unresolved", listErr: errors.New(`catalog_root_unresolved "/dir": esperado <raiz>`), expected: "catalog_root_unresolved"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertListSourceErrorReturnsToList(t, tc.skills, tc.listErr, tc.expected)
		})
	}
}

func assertListSourceErrorReturnsToList(t *testing.T, skills []app.SourceSkill, listErr error, expected string) {
	t.Helper()
	additions := &FakeCatalogAdditions{sourceSkills: skills, listErr: listErr}
	model := openSourceAndType(t, modelWithCatalogAdd(additions, &FakeAssessmentReloader{}), "owner/repo")
	updated, cmd := model.Update(keyPress("enter"))
	after, followUp := updated.(Model).Update(cmd())
	model = after.(Model)
	if model.phase != phaseList || followUp != nil {
		t.Fatalf("phase=%q cmd=%v, want phaseList and nil cmd", model.phase, followUp)
	}
	assertContains(t, ansi.Strip(model.View().Content), expected)
}

func TestEscapeCancelsSourceAndPickerSteps(t *testing.T) {
	additions := &FakeCatalogAdditions{sourceSkills: []app.SourceSkill{{Name: "nova"}}}
	model := updateModel(t, modelWithCatalogAdd(additions, &FakeAssessmentReloader{}), keyPress("a"))
	model = updateModel(t, model, keyPress("esc"))
	if model.phase != phaseList {
		t.Fatalf("phase after esc on source = %q, want phaseList", model.phase)
	}
	model = enterSkillPicker(t, additions, &FakeAssessmentReloader{}, "owner/repo")
	model = updateModel(t, model, keyPress("esc"))
	if model.phase != phaseList {
		t.Fatalf("phase after esc on picker = %q, want phaseList", model.phase)
	}
}

func TestEscapeCancelsLoadingAndIgnoresStaleLoadResponse(t *testing.T) {
	additions := &FakeCatalogAdditions{sourceSkills: []app.SourceSkill{{Name: "nova"}}}
	model := openSourceAndType(t, modelWithCatalogAdd(additions, &FakeAssessmentReloader{}), "owner/repo")
	updated, loadCmd := model.Update(keyPress("enter"))
	model = updateModel(t, updated.(Model), keyPress("esc"))
	if model.phase != phaseList {
		t.Fatalf("phase after esc on loading = %q, want phaseList", model.phase)
	}
	model = updateModel(t, model, loadCmd())
	if model.phase != phaseList {
		t.Fatalf("phase after stale load message = %q, want phaseList", model.phase)
	}
	if additions.listCtx == nil || !errors.Is(additions.listCtx.Err(), context.Canceled) {
		t.Fatalf("listCtx.Err() = %v, want context.Canceled", additions.listCtx)
	}
}

func TestFinishCatalogInstallReloadsPreservingSelectionsAndShowsStatus(t *testing.T) {
	reloaded := append(testAssessments(), makeAssessment("nova", project.LinkAbsent))
	additions := &FakeCatalogAdditions{finishResult: app.CatalogAddResult{CatalogPath: "/central/.agents/skills", AddedSkillNames: []string{"alpha", "nova"}}}
	reloader := &FakeAssessmentReloader{assessments: reloaded}
	model := toggleInstalledAndAbsent(t, modelWithCatalogAdd(additions, reloader))
	updated, cmd := model.Update(catalogAddExecFinishedMsg{})
	model = updated.(Model)
	if model.phase != phaseList || cmd != nil || reloader.calls != 1 {
		t.Fatalf("phase=%q cmd=%v reloadCalls=%d, want phaseList, nil cmd, 1 reload", model.phase, cmd, reloader.calls)
	}
	if model.selected["installed"] || !model.selected["absent"] || model.selected["nova"] || model.selected["wrong"] {
		t.Fatalf("preserved selection = %#v, want absent=true and installed/nova/wrong=false", model.selected)
	}
	view := ansi.Strip(model.View().Content)
	assertContains(t, view, "skills adicionadas: alpha, nova")
	assertContains(t, view, "nova")
}

func TestFinishCatalogInstallReportsNoNewSkills(t *testing.T) {
	reloader := &FakeAssessmentReloader{assessments: testAssessments()}
	additions := &FakeCatalogAdditions{finishResult: app.CatalogAddResult{CatalogPath: "/central/.agents/skills"}}
	updated, cmd := modelWithCatalogAdd(additions, reloader).Update(catalogAddExecFinishedMsg{})
	model := updated.(Model)
	if model.phase != phaseList || cmd != nil {
		t.Fatalf("phase=%q cmd=%v, want phaseList and nil cmd", model.phase, cmd)
	}
	assertContains(t, ansi.Strip(model.View().Content), "nenhuma skill nova no catálogo")
}

func TestFinishCatalogInstallReportsProcessErrorWithoutClosingTUI(t *testing.T) {
	reloader := &FakeAssessmentReloader{assessments: testAssessments()}
	failing := &FakeCatalogAdditions{finishErr: errors.New("skills_cli_failed: código de saída 1, esperado 0")}
	updated, cmd := modelWithCatalogAdd(failing, reloader).Update(catalogAddExecFinishedMsg{runErr: errors.New("exit status 1")})
	model := updated.(Model)
	if model.phase != phaseList || cmd != nil || failing.finishRunErr == nil {
		t.Fatalf("phase=%q cmd=%v finishRunErr=%v, want error status without closing", model.phase, cmd, failing.finishRunErr)
	}
	assertContains(t, ansi.Strip(model.View().Content), "skills_cli_failed")
}

func TestFinishCatalogInstallReportsReloadErrorWithoutClosingTUI(t *testing.T) {
	additions := &FakeCatalogAdditions{finishResult: app.CatalogAddResult{AddedSkillNames: []string{"nova"}}}
	reloader := &FakeAssessmentReloader{err: errors.New("falha ao recarregar catálogo")}
	updated, cmd := modelWithCatalogAdd(additions, reloader).Update(catalogAddExecFinishedMsg{})
	model := updated.(Model)
	if model.phase != phaseList || cmd != nil {
		t.Fatalf("phase=%q cmd=%v, want phaseList and nil cmd", model.phase, cmd)
	}
	assertContains(t, ansi.Strip(model.View().Content), "falha ao recarregar catálogo")
}

func TestReloadMarksResolvedConflictAsInstalledWithoutProposingRemoval(t *testing.T) {
	initial := []project.LinkAssessment{
		makeAssessment("installed", project.LinkInstalled),
		makeAssessment("conflict", project.LinkConflict),
		makeAssessment("wrong", project.LinkWrongTarget),
	}
	reloaded := []project.LinkAssessment{
		makeAssessment("installed", project.LinkInstalled),
		makeAssessment("conflict", project.LinkInstalled),
		makeAssessment("wrong", project.LinkInstalled),
	}
	model := NewModel(initial).WithCatalogAdditions(&FakeCatalogAdditions{}, &FakeAssessmentReloader{assessments: reloaded})
	model = updateModel(t, model, keyPress("space"))
	model = updateModel(t, model, catalogAddExecFinishedMsg{})
	assertResolvedConflictSelection(t, model)
}

func assertResolvedConflictSelection(t *testing.T, model Model) {
	t.Helper()
	if model.selected["installed"] || !model.selected["conflict"] || !model.selected["wrong"] {
		t.Fatalf("selected after reload = %#v, want installed=false, conflict=true, wrong=true", model.selected)
	}
	model = updateModel(t, model, keyPress("enter"))
	view := ansi.Strip(model.View().Content)
	assertContains(t, view, "Remover (1)\n    - installed")
	if strings.Contains(view, "- conflict") || strings.Contains(view, "- wrong") {
		t.Fatalf("confirmation view proposed removing resolved conflicts:\n%s", view)
	}
}

func makeAssessment(name string, state project.LinkState) project.LinkAssessment {
	return project.LinkAssessment{
		Skill:    catalog.Skill{Name: name, SourcePath: filepath.Join(os.TempDir(), "catalog", name)},
		LinkPath: filepath.Join(os.TempDir(), "project", ".agents", "skills", name),
		State:    state,
	}
}

func toggleInstalledAndAbsent(t *testing.T, model Model) Model {
	t.Helper()
	model = updateModel(t, model, keyPress("space"))
	model = updateModel(t, model, keyPress("down"))
	return updateModel(t, model, keyPress("space"))
}

func modelWithCatalogAdd(additions CatalogAdditions, reloader AssessmentReloader) Model {
	return NewModel(testAssessments()).WithCatalogAdditions(additions, reloader)
}

func openSourceAndType(t *testing.T, model Model, source string) Model {
	t.Helper()
	model = updateModel(t, model, keyPress("a"))
	return typeText(t, model, source)
}

func typeText(t *testing.T, model Model, value string) Model {
	t.Helper()
	for _, r := range value {
		model = updateModel(t, model, tea.KeyPressMsg(tea.Key{Code: r, Text: string(r)}))
	}
	return model
}

func enterSkillPicker(t *testing.T, additions *FakeCatalogAdditions, reloader AssessmentReloader, source string) Model {
	t.Helper()
	model := openSourceAndType(t, modelWithCatalogAdd(additions, reloader), source)
	updated, cmd := model.Update(keyPress("enter"))
	if cmd == nil {
		t.Fatal("expected async command from enter on source input")
	}
	return updateModel(t, updated.(Model), cmd())
}
