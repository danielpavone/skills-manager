package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/danielpavone/skills-manager/internal/app"
	"github.com/danielpavone/skills-manager/internal/project"
)

func TestAddSourceShowsLoadingAndListsSkillsWithCatalogIndicator(t *testing.T) {
	additions := &FakeCatalogAdditions{sourceSkills: []app.SourceSkill{
		{Name: "installed", CatalogName: "installed", Description: "Já presente no catálogo"},
		{Name: "nova", CatalogName: "nova", Description: "Cria skills novas"},
	}}
	model := openSourceAndType(t, modelWithCatalogAdd(additions, &FakeAssessmentReloader{}), "owner/repo")
	updated, cmd := model.Update(keyPress("enter"))
	model = updated.(Model)
	if model.phase != phaseAddLoading || cmd == nil {
		t.Fatalf("phase=%q cmd=%v, want phaseAddLoading and async cmd", model.phase, cmd)
	}
	assertContains(t, ansi.Strip(model.View().Content), "carregando…")
	assertSourceListLoadedWithCatalogBadge(t, updateModel(t, model, cmd()), additions)
}

func assertSourceListLoadedWithCatalogBadge(t *testing.T, model Model, additions *FakeCatalogAdditions) {
	t.Helper()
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

func TestSourcePickerSearchMarkAndInstallFlow(t *testing.T) {
	additions := &FakeCatalogAdditions{
		sourceSkills: []app.SourceSkill{
			{Name: "alpha", CatalogName: "alpha", Description: "Primeira"},
			{Name: "beta", CatalogName: "beta", Description: "Segunda"},
		},
		prepared: app.PreparedCatalogAdd{Command: &FakeInteractiveCommand{}},
	}
	model := enterSkillPicker(t, additions, &FakeAssessmentReloader{}, "owner/repo")
	model = filterAndMarkSourceSkill(t, model, "beta")
	updated, execCmd := model.Update(keyPress("enter"))
	model = updated.(Model)
	if model.phase != phaseAddInstalling || execCmd == nil {
		t.Fatalf("phase=%q execCmd=%v, want phaseAddInstalling and tea.Exec cmd", model.phase, execCmd)
	}
	if additions.prepareSource != "owner/repo" || !slices.Equal(additions.prepareArgs, []string{"--skill=beta"}) {
		t.Fatalf("prepare=(%q, %v), want (owner/repo, [--skill=beta])", additions.prepareSource, additions.prepareArgs)
	}
}

func filterAndMarkSourceSkill(t *testing.T, model Model, query string) Model {
	t.Helper()
	model = updateModel(t, model, keyPress("/"))
	updated, filterCmd := model.Update(keyPress(query))
	model = updateModel(t, updated.(Model), searchMatches(t, filterCmd))
	model = updateModel(t, model, keyPress("enter"))
	model = updateModel(t, model, keyPress("space"))
	model = updateModel(t, model, keyPress("esc"))
	if model.phase != phaseAddSelect || model.catalogAdd.sourceList.FilterState() != list.Unfiltered {
		t.Fatalf("phase=%q filter=%v, want phaseAddSelect unfiltered", model.phase, model.catalogAdd.sourceList.FilterState())
	}
	return model
}

func TestSourcePickerMatchesCatalogByCatalogNameNotDisplayName(t *testing.T) {
	additions := designReviewAdditions()
	assessments := []project.LinkAssessment{makeAssessment("design-review", project.LinkAbsent)}
	model := openDesignReviewPicker(t, assessments, additions)
	view := ansi.Strip(model.View().Content)
	assertContains(t, view, "Design Review [no catálogo] — Checklist for review.")
	assertContains(t, view, "Other Skill — Not cataloged yet.")
	model = updateModel(t, model, keyPress("space"))
	model = updateModel(t, model, keyPress("enter"))
	if !slices.Equal(additions.prepareArgs, []string{"--skill=Design Review"}) {
		t.Fatalf("prepareArgs = %v, want [--skill=Design Review]", additions.prepareArgs)
	}
}

func designReviewAdditions() *FakeCatalogAdditions {
	return &FakeCatalogAdditions{
		sourceSkills: []app.SourceSkill{
			{Name: "Design Review", CatalogName: "design-review", Description: "Checklist for review."},
			{Name: "Other Skill", CatalogName: "other-skill", Description: "Not cataloged yet."},
		},
		prepared: app.PreparedCatalogAdd{Command: &FakeInteractiveCommand{}},
	}
}

func openDesignReviewPicker(t *testing.T, assessments []project.LinkAssessment, additions *FakeCatalogAdditions) Model {
	t.Helper()
	model := NewModel(assessments).WithCatalogAdditions(additions, &FakeAssessmentReloader{})
	model = openSourceAndType(t, model, "owner/repo")
	updated, cmd := model.Update(keyPress("enter"))
	return updateModel(t, updated.(Model), cmd())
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
	model := markConsecutiveSourceSkills(t, enterSkillPicker(t, additions, &FakeAssessmentReloader{}, "owner/repo"), 3)
	updated, execCmd := model.Update(keyPress("enter"))
	model = updated.(Model)
	want := []string{"--skill=--list", "--skill=-g", "--skill=Design Review"}
	if model.phase != phaseAddInstalling || execCmd == nil || !slices.Equal(additions.prepareArgs, want) {
		t.Fatalf("phase=%q execCmd=%v args=%v, want %v", model.phase, execCmd, additions.prepareArgs, want)
	}
}

func markConsecutiveSourceSkills(t *testing.T, model Model, count int) Model {
	t.Helper()
	for index := range count {
		if index > 0 {
			model = updateModel(t, model, keyPress("down"))
		}
		model = updateModel(t, model, keyPress("space"))
	}
	return model
}

func TestSourcePickerBlocksWildcardSkillAndPreservesMarkings(t *testing.T) {
	additions := wildcardSourceAdditions()
	model := enterSkillPicker(t, additions, &FakeAssessmentReloader{}, "owner/repo")
	model = updateModel(t, model, keyPress("space"))
	updated, cmd := model.Update(keyPress("enter"))
	model = updated.(Model)
	if model.phase != phaseAddSelect || cmd != nil || additions.prepareCalls != 0 {
		t.Fatalf("phase=%q cmd=%v prepareCalls=%d, want blocked without Prepare", model.phase, cmd, additions.prepareCalls)
	}
	view := ansi.Strip(model.View().Content)
	assertContains(t, view, `skill "*"`)
	assertContains(t, view, "esperado nome diferente")
	if !model.catalogAdd.sourceSelected["*"] {
		t.Fatal("wildcard marking should remain preserved after warning")
	}
}

func TestSourcePickerBlocksWildcardWithOtherSelectionAndInstallsUncheckedAlone(t *testing.T) {
	additions := wildcardSourceAdditions()
	model := markConsecutiveSourceSkills(t, enterSkillPicker(t, additions, &FakeAssessmentReloader{}, "owner/repo"), 2)
	model = updateModel(t, model, keyPress("enter"))
	if additions.prepareCalls != 0 || !model.catalogAdd.sourceSelected["*"] || !model.catalogAdd.sourceSelected["unchecked"] {
		t.Fatalf("prepareCalls=%d selected=%v, want blocked with both selections preserved", additions.prepareCalls, model.catalogAdd.sourceSelected)
	}
	model = updateModel(t, model, keyPress("up"))
	model = updateModel(t, model, keyPress("space"))
	updated, execCmd := model.Update(keyPress("enter"))
	model = updated.(Model)
	if model.phase != phaseAddInstalling || execCmd == nil || !slices.Equal(additions.prepareArgs, []string{"--skill=unchecked"}) {
		t.Fatalf("phase=%q execCmd=%v args=%v, want [--skill=unchecked]", model.phase, execCmd, additions.prepareArgs)
	}
}

func wildcardSourceAdditions() *FakeCatalogAdditions {
	return &FakeCatalogAdditions{
		sourceSkills: []app.SourceSkill{
			{Name: "*", CatalogName: "unnamed-skill", Description: "Wildcard literal"},
			{Name: "unchecked", CatalogName: "unchecked", Description: "Regular skill"},
		},
		prepared: app.PreparedCatalogAdd{Command: &FakeInteractiveCommand{}},
	}
}

func TestValidateSelectedSourceSkills(t *testing.T) {
	if msg := validateSelectedSourceSkills(nil); !strings.Contains(msg, "selecione ao menos uma skill") {
		t.Fatalf("empty message = %q, want empty selection guidance", msg)
	}
	if msg := validateSelectedSourceSkills([]string{"*"}); !strings.Contains(msg, `skill "*"`) {
		t.Fatalf("wildcard message = %q, want wildcard guidance", msg)
	}
	if msg := validateSelectedSourceSkills([]string{"unchecked", "*"}); !strings.Contains(msg, `skill "*"`) {
		t.Fatalf("mixed wildcard message = %q, want wildcard guidance", msg)
	}
	if msg := validateSelectedSourceSkills([]string{"unchecked"}); msg != "" {
		t.Fatalf("valid message = %q, want empty", msg)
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
	model := updateModel(t, enterSkillPicker(t, additions, &FakeAssessmentReloader{}, "owner/repo"), keyPress("space"))
	updated, cmd := model.Update(keyPress("enter"))
	model = updated.(Model)
	if model.phase != phaseList || cmd != nil {
		t.Fatalf("phase=%q cmd=%v, want phaseList and nil cmd", model.phase, cmd)
	}
	assertContains(t, ansi.Strip(model.View().Content), "catalog_root_unresolved")
}

func TestCatalogAddPhasesFitSmallTerminalWidth(t *testing.T) {
	additions := &FakeCatalogAdditions{
		sourceSkills: []app.SourceSkill{{Name: "super-long-skill-name", Description: "Descrição bastante longa para truncar"}},
		prepared:     app.PreparedCatalogAdd{Command: &FakeInteractiveCommand{}},
	}
	model := updateModel(t, modelWithCatalogAdd(additions, &FakeAssessmentReloader{}), tea.WindowSizeMsg{Width: 24, Height: 5})
	model = updateModel(t, model, keyPress("a"))
	assertLinesFitWidth(t, model.View().Content, 24)
	updated, loadCmd := typeText(t, model, "owner/repo").Update(keyPress("enter"))
	assertLinesFitWidth(t, updated.(Model).View().Content, 24)
	model = updateModel(t, updated.(Model), loadCmd())
	assertLinesFitWidth(t, model.View().Content, 24)
	model = updateModel(t, updateModel(t, model, keyPress("space")), keyPress("enter"))
	assertLinesFitWidth(t, model.View().Content, 24)
}
