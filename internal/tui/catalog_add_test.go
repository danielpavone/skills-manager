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

	"charm.land/bubbles/v2/list"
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
	sourceSkills []app.SourceSkill
	listErr      error
	listSources  []string
	listCtx      context.Context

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

func (f *FakeCatalogAdditions) Prepare(_ context.Context, source string, extraArgs []string) (app.PreparedCatalogAdd, error) {
	f.prepareCalls++
	f.prepareSource = source
	f.prepareArgs = append([]string(nil), extraArgs...)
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

func TestAddSourceShowsLoadingAndListsSkillsWithCatalogIndicator(t *testing.T) {
	additions := &FakeCatalogAdditions{sourceSkills: []app.SourceSkill{
		{Name: "installed", Description: "Já presente no catálogo"},
		{Name: "nova", Description: "Cria skills novas"},
	}}
	model := modelWithCatalogAdd(additions, &FakeAssessmentReloader{})
	model = openSourceAndType(t, model, "owner/repo")

	updated, cmd := model.Update(keyPress("enter"))
	model = updated.(Model)
	if model.phase != phaseAddLoading || cmd == nil {
		t.Fatalf("phase=%q cmd=%v, want phaseAddLoading and async cmd", model.phase, cmd)
	}
	assertContains(t, ansi.Strip(model.View().Content), "carregando…")

	model = updateModel(t, model, cmd())
	if model.phase != phaseAddSelect {
		t.Fatalf("phase = %q, want phaseAddSelect", model.phase)
	}
	view := ansi.Strip(model.View().Content)
	assertContains(t, view, "installed [no catálogo] — Já presente no catálogo")
	assertContains(t, view, "nova — Cria skills novas")
	if !slices.Equal(additions.listSources, []string{"owner/repo"}) {
		t.Fatalf("listSources = %v, want [owner/repo]", additions.listSources)
	}

	model = updateModel(t, model, keyPress("space"))
	if !model.catalogAdd.sourceSelected["installed"] {
		t.Fatal("existing catalog skill should remain selectable with space")
	}
}

func TestEmptySourceShowsGuidanceWithoutListing(t *testing.T) {
	additions := &FakeCatalogAdditions{}
	model := modelWithCatalogAdd(additions, &FakeAssessmentReloader{})
	model = updateModel(t, model, keyPress("a"))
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
			additions := &FakeCatalogAdditions{sourceSkills: tc.skills, listErr: tc.listErr}
			model := modelWithCatalogAdd(additions, &FakeAssessmentReloader{})
			model = openSourceAndType(t, model, "owner/repo")
			updated, cmd := model.Update(keyPress("enter"))
			model = updated.(Model)
			after, followUp := model.Update(cmd())
			model = after.(Model)
			if model.phase != phaseList || followUp != nil {
				t.Fatalf("phase=%q cmd=%v, want phaseList and nil cmd", model.phase, followUp)
			}
			assertContains(t, ansi.Strip(model.View().Content), tc.expected)
		})
	}
}

func TestSourcePickerSearchMarkAndInstallFlow(t *testing.T) {
	command := &FakeInteractiveCommand{}
	additions := &FakeCatalogAdditions{
		sourceSkills: []app.SourceSkill{
			{Name: "alpha", Description: "Primeira"},
			{Name: "beta", Description: "Segunda"},
		},
		prepared: app.PreparedCatalogAdd{Command: command},
	}
	model := enterSkillPicker(t, additions, &FakeAssessmentReloader{}, "owner/repo")

	model = updateModel(t, model, keyPress("/"))
	updated, filterCmd := model.Update(keyPress("beta"))
	model = updated.(Model)
	model = updateModel(t, model, searchMatches(t, filterCmd))
	model = updateModel(t, model, keyPress("enter"))
	model = updateModel(t, model, keyPress("space"))
	model = updateModel(t, model, keyPress("esc"))
	if model.phase != phaseAddSelect || model.catalogAdd.sourceList.FilterState() != list.Unfiltered {
		t.Fatalf("phase=%q filter=%v, want phaseAddSelect unfiltered", model.phase, model.catalogAdd.sourceList.FilterState())
	}

	updated, execCmd := model.Update(keyPress("enter"))
	model = updated.(Model)
	if model.phase != phaseAddInstalling || execCmd == nil {
		t.Fatalf("phase=%q execCmd=%v, want phaseAddInstalling and tea.Exec cmd", model.phase, execCmd)
	}
	if additions.prepareSource != "owner/repo" || !slices.Equal(additions.prepareArgs, []string{"--skill=beta"}) {
		t.Fatalf("prepare=(%q, %v), want (owner/repo, [--skill=beta])", additions.prepareSource, additions.prepareArgs)
	}
}

func TestSourcePickerMatchesCatalogByCatalogNameNotDisplayName(t *testing.T) {
	assessments := []project.LinkAssessment{{
		Skill:    catalog.Skill{Name: "design-review", SourcePath: filepath.Join(os.TempDir(), "catalog", "design-review")},
		LinkPath: filepath.Join(os.TempDir(), "project", ".agents", "skills", "design-review"),
		State:    project.LinkAbsent,
	}}
	additions := &FakeCatalogAdditions{
		sourceSkills: []app.SourceSkill{
			{Name: "Design Review", CatalogName: "design-review", Description: "Checklist for review."},
			{Name: "Other Skill", CatalogName: "other-skill", Description: "Not cataloged yet."},
		},
		prepared: app.PreparedCatalogAdd{Command: &FakeInteractiveCommand{}},
	}
	model := NewModel(assessments).WithCatalogAdditions(additions, &FakeAssessmentReloader{})
	model = openSourceAndType(t, model, "owner/repo")
	updated, cmd := model.Update(keyPress("enter"))
	model = updateModel(t, updated.(Model), cmd())

	view := ansi.Strip(model.View().Content)
	assertContains(t, view, "Design Review [no catálogo] — Checklist for review.")
	assertContains(t, view, "Other Skill — Not cataloged yet.")

	model = updateModel(t, model, keyPress("space"))
	model = updateModel(t, model, keyPress("enter"))
	if !slices.Equal(additions.prepareArgs, []string{"--skill=Design Review"}) {
		t.Fatalf("prepareArgs = %v, want [--skill=Design Review]", additions.prepareArgs)
	}
}

func TestSourcePickerPassesOptionLikeAndMultipleNamesViaSkillSelectionArgs(t *testing.T) {
	additions := &FakeCatalogAdditions{
		sourceSkills: []app.SourceSkill{
			{Name: "--list", CatalogName: "list"},
			{Name: "-g", CatalogName: "g"},
			{Name: "Design Review", CatalogName: "design-review"},
		},
		prepared: app.PreparedCatalogAdd{Command: &FakeInteractiveCommand{}},
	}
	model := enterSkillPicker(t, additions, &FakeAssessmentReloader{}, "owner/repo")
	model = updateModel(t, model, keyPress("space"))
	model = updateModel(t, model, keyPress("down"))
	model = updateModel(t, model, keyPress("space"))
	model = updateModel(t, model, keyPress("down"))
	model = updateModel(t, model, keyPress("space"))
	updated, execCmd := model.Update(keyPress("enter"))
	model = updated.(Model)
	if model.phase != phaseAddInstalling || execCmd == nil {
		t.Fatalf("phase=%q execCmd=%v, want phaseAddInstalling and tea.Exec cmd", model.phase, execCmd)
	}
	want := []string{"--skill=--list", "--skill=-g", "--skill=Design Review"}
	if !slices.Equal(additions.prepareArgs, want) {
		t.Fatalf("prepareArgs = %v, want %v", additions.prepareArgs, want)
	}
}

func TestSourcePickerEnterWithoutSelectionShowsGuidance(t *testing.T) {
	additions := &FakeCatalogAdditions{sourceSkills: []app.SourceSkill{{Name: "nova"}}}
	model := enterSkillPicker(t, additions, &FakeAssessmentReloader{}, "owner/repo")
	updated, cmd := model.Update(keyPress("enter"))
	model = updated.(Model)
	if model.phase != phaseAddSelect || cmd != nil || additions.prepareCalls != 0 {
		t.Fatalf("phase=%q cmd=%v prepareCalls=%d, want guidance without Prepare", model.phase, cmd, additions.prepareCalls)
	}
	assertContains(t, ansi.Strip(model.View().Content), "selecione ao menos uma skill")
}

func TestPrepareErrorReturnsToListWithoutSuspending(t *testing.T) {
	additions := &FakeCatalogAdditions{
		sourceSkills: []app.SourceSkill{{Name: "nova"}},
		prepareErr:   errors.New(`catalog_root_unresolved "/flat": esperado <raiz>/<.agents|.claude|.devin>/skills`),
	}
	model := enterSkillPicker(t, additions, &FakeAssessmentReloader{}, "owner/repo")
	model = updateModel(t, model, keyPress("space"))
	updated, cmd := model.Update(keyPress("enter"))
	model = updated.(Model)
	if model.phase != phaseList || cmd != nil {
		t.Fatalf("phase=%q cmd=%v, want phaseList and nil cmd", model.phase, cmd)
	}
	assertContains(t, ansi.Strip(model.View().Content), "catalog_root_unresolved")
}

func TestEscapeCancelsEveryAddStep(t *testing.T) {
	additions := &FakeCatalogAdditions{sourceSkills: []app.SourceSkill{{Name: "nova"}}}
	model := modelWithCatalogAdd(additions, &FakeAssessmentReloader{})

	model = updateModel(t, model, keyPress("a"))
	model = updateModel(t, model, keyPress("esc"))
	if model.phase != phaseList {
		t.Fatalf("phase after esc on source = %q, want phaseList", model.phase)
	}

	model = openSourceAndType(t, model, "owner/repo")
	updated, loadCmd := model.Update(keyPress("enter"))
	model = updated.(Model)
	model = updateModel(t, model, keyPress("esc"))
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

	model = enterSkillPicker(t, additions, &FakeAssessmentReloader{}, "owner/repo")
	model = updateModel(t, model, keyPress("esc"))
	if model.phase != phaseList {
		t.Fatalf("phase after esc on picker = %q, want phaseList", model.phase)
	}
}

func TestFinishCatalogInstallReloadsPreservingSelectionsAndShowsStatus(t *testing.T) {
	reloaded := append(testAssessments(), project.LinkAssessment{
		Skill:    catalog.Skill{Name: "nova", SourcePath: filepath.Join(os.TempDir(), "catalog", "nova")},
		LinkPath: filepath.Join(os.TempDir(), "project", ".agents", "skills", "nova"),
		State:    project.LinkAbsent,
	})
	additions := &FakeCatalogAdditions{
		finishResult: app.CatalogAddResult{CatalogPath: "/central/.agents/skills", AddedSkillNames: []string{"alpha", "nova"}},
	}
	reloader := &FakeAssessmentReloader{assessments: reloaded}
	model := modelWithCatalogAdd(additions, reloader)
	model = updateModel(t, model, keyPress("space")) // uncheck installed
	model = updateModel(t, model, keyPress("down"))
	model = updateModel(t, model, keyPress("space")) // check absent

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

func TestFinishCatalogInstallReportsNoNewSkillsAndProcessErrors(t *testing.T) {
	reloader := &FakeAssessmentReloader{assessments: testAssessments()}

	noNew := &FakeCatalogAdditions{finishResult: app.CatalogAddResult{CatalogPath: "/central/.agents/skills"}}
	model := modelWithCatalogAdd(noNew, reloader)
	updated, cmd := model.Update(catalogAddExecFinishedMsg{})
	model = updated.(Model)
	if model.phase != phaseList || cmd != nil {
		t.Fatalf("phase=%q cmd=%v, want phaseList and nil cmd", model.phase, cmd)
	}
	assertContains(t, ansi.Strip(model.View().Content), "nenhuma skill nova no catálogo")

	failing := &FakeCatalogAdditions{finishErr: errors.New("skills_cli_failed: código de saída 1, esperado 0")}
	model = modelWithCatalogAdd(failing, reloader)
	updated, cmd = model.Update(catalogAddExecFinishedMsg{runErr: errors.New("exit status 1")})
	model = updated.(Model)
	if model.phase != phaseList || cmd != nil || failing.finishRunErr == nil {
		t.Fatalf("phase=%q cmd=%v finishRunErr=%v, want error status without closing", model.phase, cmd, failing.finishRunErr)
	}
	assertContains(t, ansi.Strip(model.View().Content), "skills_cli_failed")
}

func TestFinishCatalogInstallReportsReloadErrorWithoutClosingTUI(t *testing.T) {
	additions := &FakeCatalogAdditions{finishResult: app.CatalogAddResult{AddedSkillNames: []string{"nova"}}}
	reloader := &FakeAssessmentReloader{err: errors.New("falha ao recarregar catálogo")}
	model := modelWithCatalogAdd(additions, reloader)
	updated, cmd := model.Update(catalogAddExecFinishedMsg{})
	model = updated.(Model)
	if model.phase != phaseList || cmd != nil {
		t.Fatalf("phase=%q cmd=%v, want phaseList and nil cmd", model.phase, cmd)
	}
	assertContains(t, ansi.Strip(model.View().Content), "falha ao recarregar catálogo")
}

func TestCatalogAddPhasesFitSmallTerminalWidth(t *testing.T) {
	additions := &FakeCatalogAdditions{
		sourceSkills: []app.SourceSkill{{Name: "super-long-skill-name", Description: "Descrição bastante longa para truncar"}},
		prepared:     app.PreparedCatalogAdd{Command: &FakeInteractiveCommand{}},
	}
	model := modelWithCatalogAdd(additions, &FakeAssessmentReloader{})
	model = updateModel(t, model, tea.WindowSizeMsg{Width: 24, Height: 5})

	model = updateModel(t, model, keyPress("a"))
	assertLinesFitWidth(t, model.View().Content, 24)

	model = typeText(t, model, "owner/repo")
	updated, loadCmd := model.Update(keyPress("enter"))
	model = updated.(Model)
	assertLinesFitWidth(t, model.View().Content, 24)

	model = updateModel(t, model, loadCmd())
	assertLinesFitWidth(t, model.View().Content, 24)

	model = updateModel(t, model, keyPress("space"))
	model = updateModel(t, model, keyPress("enter"))
	assertLinesFitWidth(t, model.View().Content, 24)
}

func TestReloadMarksResolvedConflictAsInstalledWithoutProposingRemoval(t *testing.T) {
	catalogRoot := filepath.Join(os.TempDir(), "catalog")
	projectSkills := filepath.Join(os.TempDir(), "project", ".agents", "skills")
	initial := []project.LinkAssessment{
		{Skill: catalog.Skill{Name: "installed", SourcePath: filepath.Join(catalogRoot, "installed")}, LinkPath: filepath.Join(projectSkills, "installed"), State: project.LinkInstalled},
		{Skill: catalog.Skill{Name: "conflict", SourcePath: filepath.Join(catalogRoot, "conflict")}, LinkPath: filepath.Join(projectSkills, "conflict"), State: project.LinkConflict},
		{Skill: catalog.Skill{Name: "wrong", SourcePath: filepath.Join(catalogRoot, "wrong")}, LinkPath: filepath.Join(projectSkills, "wrong"), State: project.LinkWrongTarget},
	}
	reloaded := []project.LinkAssessment{
		{Skill: catalog.Skill{Name: "installed", SourcePath: filepath.Join(catalogRoot, "installed")}, LinkPath: filepath.Join(projectSkills, "installed"), State: project.LinkInstalled},
		{Skill: catalog.Skill{Name: "conflict", SourcePath: filepath.Join(catalogRoot, "conflict")}, LinkPath: filepath.Join(projectSkills, "conflict"), State: project.LinkInstalled},
		{Skill: catalog.Skill{Name: "wrong", SourcePath: filepath.Join(catalogRoot, "wrong")}, LinkPath: filepath.Join(projectSkills, "wrong"), State: project.LinkInstalled},
	}
	reloader := &FakeAssessmentReloader{assessments: reloaded}
	additions := &FakeCatalogAdditions{finishResult: app.CatalogAddResult{CatalogPath: catalogRoot}}
	model := NewModel(initial).WithCatalogAdditions(additions, reloader)
	model = updateModel(t, model, keyPress("space")) // intentionally uncheck installed
	model = updateModel(t, model, catalogAddExecFinishedMsg{})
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
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("expected async command from enter on source input")
	}
	return updateModel(t, model, cmd())
}
