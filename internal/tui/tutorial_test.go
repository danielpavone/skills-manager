package tui

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/danielpavone/skills-manager/internal/app"
)

func TestTutorialStep1RendersDiagramAndProgress(t *testing.T) {
	tutorial := newTutorial(tutorialModeFirstRun, newViewStyles(), 80, 20)
	view := ansi.Strip(tutorial.View())
	assertContains(t, view, "Passo 1 de 5  ● ○ ○ ○ ○")
	assertContains(t, view, "Catálogo central")
	assertContains(t, view, "~/skills-repository/.agents/skills")
	assertContains(t, view, "link simbólico")
	assertContains(t, view, "Projeto atual")
	assertContains(t, view, ".agents/skills, .claude/skills ou .devin/skills")
	assertContains(t, view, "s pular")
	assertLinesFitWidth(t, view, 80)
	assertLinesFitHeight(t, view, 20)
}

func TestTutorialStep2PracticeNavigationAndToggle(t *testing.T) {
	tutorial := newTutorial(tutorialModeFirstRun, newViewStyles(), 80, 20)
	tutorial = advanceTutorialKey(t, tutorial, keyPress("enter"))
	if tutorial.step != tutorialStepSelect {
		t.Fatalf("step = %d, want %d", tutorial.step, tutorialStepSelect)
	}
	initialView := ansi.Strip(tutorial.View())
	assertContains(t, initialView, "Passo 2 de 5  ● ● ○ ○ ○")
	assertContains(t, initialView, "code-review")
	assertContains(t, initialView, "tdd")
	assertContains(t, initialView, "git-commit")
	assertContains(t, initialView, "+0 instalar")

	tutorial = advanceTutorialKey(t, tutorial, keyPress("down"))
	tutorial = advanceTutorialKey(t, tutorial, keyPress("space"))
	if !tutorial.selected["tdd"] || tutorial.cursor != 1 {
		t.Fatalf("selected=%v cursor=%d, want tdd selected at cursor 1", tutorial.selected, tutorial.cursor)
	}
	afterView := ansi.Strip(tutorial.View())
	assertContains(t, afterView, "[x]")
	assertContains(t, afterView, "+1 instalar")
	assertContains(t, afterView, "✓ Boa!")

	tutorial = advanceTutorialKey(t, tutorial, keyPress("k"))
	if tutorial.cursor != 0 {
		t.Fatalf("cursor after k = %d, want 0", tutorial.cursor)
	}
	tutorial = advanceTutorialKey(t, tutorial, keyPress("j"))
	if tutorial.cursor != 1 {
		t.Fatalf("cursor after j = %d, want 1", tutorial.cursor)
	}
}

func TestTutorialStep3LiveFilterAndBulkActions(t *testing.T) {
	tutorial := newTutorial(tutorialModeFirstRun, newViewStyles(), 80, 20)
	tutorial.goToStep(tutorialStepFilter)

	tutorial = advanceTutorialKey(t, tutorial, keyPress("/"))
	if !tutorial.filterEditing {
		t.Fatal("filterEditing = false after /, want true")
	}
	for _, ch := range []string{"t", "d", "d"} {
		tutorial = advanceTutorialKey(t, tutorial, keyPress(ch))
	}
	if tutorial.filterQuery != "tdd" || len(tutorial.stepSkills()) != 1 {
		t.Fatalf("filterQuery=%q visible=%d, want tdd with 1 match", tutorial.filterQuery, len(tutorial.stepSkills()))
	}
	// Keys like q, s, h, l while editing must stay inside the filter input.
	tutorial = advanceTutorialKey(t, tutorial, keyPress("q"))
	if tutorial.step != tutorialStepFilter || tutorial.filterQuery != "tddq" {
		t.Fatalf("step=%d filterQuery=%q, want q typed into filter", tutorial.step, tutorial.filterQuery)
	}
	assertContains(t, ansi.Strip(tutorial.View()), "nenhuma skill encontrada")

	// Esc while editing clears filter without exiting tutorial.
	tutorial, _, outcome := tutorial.Update(keyPress("esc"))
	if outcome != tutorialOutcomeContinue || tutorial.filterEditing || tutorial.filterQuery != "" {
		t.Fatalf("after esc in filter input: outcome=%q editing=%v query=%q", outcome, tutorial.filterEditing, tutorial.filterQuery)
	}

	// Filter again, fix with enter, then apply + to visible match only.
	tutorial = advanceTutorialKey(t, tutorial, keyPress("/"))
	for _, ch := range []string{"t", "d", "d"} {
		tutorial = advanceTutorialKey(t, tutorial, keyPress(ch))
	}
	tutorial = advanceTutorialKey(t, tutorial, keyPress("enter"))
	if tutorial.filterEditing || tutorial.filterQuery != "tdd" {
		t.Fatalf("after enter: editing=%v query=%q, want fixed filter tdd", tutorial.filterEditing, tutorial.filterQuery)
	}
	tutorial = advanceTutorialKey(t, tutorial, keyPress("+"))
	if !tutorial.selected["tdd"] || len(tutorial.selected) != 1 {
		t.Fatalf("selected after filtered + = %v, want only tdd", tutorial.selected)
	}
	assertContains(t, ansi.Strip(tutorial.View()), "✓ Muito bem!")

	// Esc with applied filter clears filter without exiting tutorial.
	tutorial, _, outcome = tutorial.Update(keyPress("esc"))
	if outcome != tutorialOutcomeContinue || tutorial.filterQuery != "" {
		t.Fatalf("after esc on applied filter: outcome=%q query=%q, want cleared filter", outcome, tutorial.filterQuery)
	}

	// Unfiltered bulk actions: +, -, and u.
	tutorial = advanceTutorialKey(t, tutorial, keyPress("+"))
	if len(tutorial.selected) != 3 {
		t.Fatalf("selected after + = %v, want all 3", tutorial.selected)
	}
	tutorial = advanceTutorialKey(t, tutorial, keyPress("-"))
	if len(tutorial.selected) != 0 {
		t.Fatalf("selected after - = %v, want empty", tutorial.selected)
	}
	tutorial = advanceTutorialKey(t, tutorial, keyPress("+"))
	tutorial = advanceTutorialKey(t, tutorial, keyPress("u"))
	if len(tutorial.selected) != 0 || tutorial.step3BulkAction != "u" {
		t.Fatalf("selected after u = %v, action=%q, want cleared", tutorial.selected, tutorial.step3BulkAction)
	}

	// Second esc with no filter cancels tutorial.
	_, _, outcome = tutorial.Update(keyPress("esc"))
	if outcome != tutorialOutcomeCanceled {
		t.Fatalf("outcome after esc without filter = %q, want canceled", outcome)
	}
}

func TestTutorialStep4ConfirmationPreviewAndSimulatedApply(t *testing.T) {
	tutorial := newTutorial(tutorialModeFirstRun, newViewStyles(), 80, 20)
	tutorial.goToStep(tutorialStepConfirm)
	defaultView := ansi.Strip(tutorial.View())
	assertContains(t, defaultView, "Passo 4 de 5  ● ● ● ● ○")
	assertContains(t, defaultView, "code-review (exemplo)")
	assertContains(t, defaultView, "Conflitos bloqueados (1)")
	assertContains(t, defaultView, "nunca são sobrescritos")

	tutorial.goToStep(tutorialStepSelect)
	tutorial = advanceTutorialKey(t, tutorial, keyPress("down"))
	tutorial = advanceTutorialKey(t, tutorial, keyPress("space"))
	tutorial.goToStep(tutorialStepConfirm)
	selectedView := ansi.Strip(tutorial.View())
	assertContains(t, selectedView, "Instalar (1)")
	assertContains(t, selectedView, "+ tdd")

	tutorial = advanceTutorialKey(t, tutorial, keyPress("y"))
	appliedView := ansi.Strip(tutorial.View())
	assertContains(t, appliedView, "✓ Simulação concluída! Nenhum arquivo real foi alterado.")
	assertContains(t, appliedView, "Conflitos preservados (1)")

	// Going back and toggling resets the simulated applied banner.
	tutorial = advanceTutorialKey(t, tutorial, keyPress("left"))
	tutorial = advanceTutorialKey(t, tutorial, keyPress("space"))
	if tutorial.step4Applied {
		t.Fatal("step4Applied should reset when simulated selections change")
	}
}

func TestTutorialStep5NavigationSkipAndCancel(t *testing.T) {
	tutorial := newTutorial(tutorialModeFirstRun, newViewStyles(), 80, 20)
	for range 4 {
		tutorial = advanceTutorialKey(t, tutorial, keyPress("right"))
	}
	if tutorial.step != tutorialStepNext {
		t.Fatalf("step = %d, want %d", tutorial.step, tutorialStepNext)
	}
	view := ansi.Strip(tutorial.View())
	assertContains(t, view, "Passo 5 de 5  ● ● ● ● ●")
	assertContains(t, view, "skills-manager status")
	assertContains(t, view, "Escolher seu catálogo agora")

	// Right arrow at last step stays on last step.
	tutorial = advanceTutorialKey(t, tutorial, keyPress("l"))
	if tutorial.step != tutorialStepNext {
		t.Fatalf("step after l on last step = %d, want %d", tutorial.step, tutorialStepNext)
	}
	// Back arrow navigates back.
	tutorial = advanceTutorialKey(t, tutorial, keyPress("h"))
	if tutorial.step != tutorialStepConfirm {
		t.Fatalf("step after h = %d, want %d", tutorial.step, tutorialStepConfirm)
	}
	tutorial = advanceTutorialKey(t, tutorial, keyPress("right"))

	// Enter on last step completes.
	_, _, outcome := tutorial.Update(keyPress("enter"))
	if outcome != tutorialOutcomeCompleted {
		t.Fatalf("outcome on final enter = %q, want completed", outcome)
	}

	// Skip works in first-run mode, ignored in on-demand mode.
	firstRun := newTutorial(tutorialModeFirstRun, newViewStyles(), 80, 20)
	if _, _, outcome := firstRun.Update(keyPress("s")); outcome != tutorialOutcomeSkipped {
		t.Fatalf("first-run s outcome = %q, want skipped", outcome)
	}
	onDemand := newTutorial(tutorialModeOnDemand, newViewStyles(), 80, 20)
	if _, _, outcome := onDemand.Update(keyPress("s")); outcome != tutorialOutcomeContinue {
		t.Fatalf("on-demand s outcome = %q, want continue", outcome)
	}
	onDemand.goToStep(tutorialStepNext)
	assertContains(t, ansi.Strip(onDemand.View()), "voltar para a lista de skills")

	// Cancel keys q, esc, ctrl+c.
	for _, tc := range []struct {
		key  string
		want tutorialOutcome
	}{
		{key: "q", want: tutorialOutcomeCanceled},
		{key: "esc", want: tutorialOutcomeCanceled},
		{key: "ctrl+c", want: tutorialOutcomeQuit},
	} {
		fresh := newTutorial(tutorialModeFirstRun, newViewStyles(), 80, 20)
		if _, _, got := fresh.Update(keyPress(tc.key)); got != tc.want {
			t.Fatalf("key %q outcome = %q, want %q", tc.key, got, tc.want)
		}
	}
}

func TestTutorialFitsNarrowAndCompactTerminalsAcrossAllSteps(t *testing.T) {
	sizes := []tea.WindowSizeMsg{
		{Width: 60, Height: 18},
		{Width: 24, Height: 5},
	}
	for _, size := range sizes {
		tutorial := newTutorial(tutorialModeFirstRun, newViewStyles(), 80, 20)
		tutorial, _, _ = tutorial.Update(size)
		for step := range tutorialTotalSteps {
			tutorial.goToStep(step)
			view := tutorial.View()
			if strings.TrimSpace(ansi.Strip(view)) == "" {
				t.Fatalf("empty view at %dx%d step %d", size.Width, size.Height, step)
			}
			assertLinesFitWidth(t, view, size.Width)
			assertLinesFitHeight(t, view, size.Height)
		}
		tutorial.goToStep(tutorialStepConfirm)
		tutorial = advanceTutorialKey(t, tutorial, keyPress("y"))
		assertLinesFitWidth(t, tutorial.View(), size.Width)
		assertLinesFitHeight(t, tutorial.View(), size.Height)
	}
}

func TestRunFirstRunTutorialCompleteSkipCancelAndContextError(t *testing.T) {
	t.Run("complete all five steps returns nil", func(t *testing.T) {
		steps := []sessionStep{
			{waitFor: "1. Como o skills-manager funciona", send: "\r"},
			{waitFor: "2. Prática: navegar e marcar skills", send: " \r"},
			{waitFor: "3. Prática: filtrar e ações em lote", send: "\r"},
			{waitFor: "4. Revisar com segurança antes de aplicar", send: "y"},
			{waitFor: "✓ Simulação concluída! Nenhum arquivo real foi alterado.", send: "\r"},
			{waitFor: "5. Próximos passos e atalhos essenciais", send: "\r"},
		}
		_, err, rendered := runTutorialSession(t, steps)
		if err != nil {
			t.Fatalf("RunFirstRunTutorial() error = %v, want nil\nrendered=%q", err, rendered)
		}
		assertContains(t, rendered, "✓ Simulação concluída! Nenhum arquivo real foi alterado.")
	})

	t.Run("skip with s returns nil", func(t *testing.T) {
		steps := []sessionStep{{waitFor: "Passo 1 de 5", send: "s"}}
		_, err, rendered := runTutorialSession(t, steps)
		if err != nil {
			t.Fatalf("RunFirstRunTutorial(skip) error = %v, want nil\nrendered=%q", err, rendered)
		}
	})

	t.Run("cancel with esc returns ErrSelectionCanceled", func(t *testing.T) {
		steps := []sessionStep{{waitFor: "Passo 1 de 5", send: "\x1b"}}
		_, err, rendered := runTutorialSession(t, steps)
		if !errors.Is(err, app.ErrSelectionCanceled) {
			t.Fatalf("RunFirstRunTutorial(esc) error = %v, want ErrSelectionCanceled\nrendered=%q", err, rendered)
		}
	})

	t.Run("cancel with q returns ErrSelectionCanceled", func(t *testing.T) {
		steps := []sessionStep{{waitFor: "Passo 1 de 5", send: "q"}}
		_, err, rendered := runTutorialSession(t, steps)
		if !errors.Is(err, app.ErrSelectionCanceled) {
			t.Fatalf("RunFirstRunTutorial(q) error = %v, want ErrSelectionCanceled\nrendered=%q", err, rendered)
		}
	})

	t.Run("cancel with ctrl+c returns ErrSelectionCanceled", func(t *testing.T) {
		steps := []sessionStep{{waitFor: "Passo 1 de 5", send: "\x03"}}
		_, err, rendered := runTutorialSession(t, steps)
		if !errors.Is(err, app.ErrSelectionCanceled) {
			t.Fatalf("RunFirstRunTutorial(ctrl+c) error = %v, want ErrSelectionCanceled\nrendered=%q", err, rendered)
		}
	})

	t.Run("canceled context returns context error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		err := NewSelectionUI(strings.NewReader(""), io.Discard).WithWindowSize(80, 20).RunFirstRunTutorial(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("RunFirstRunTutorial(canceled ctx) error = %v, want context.Canceled", err)
		}
	})
}

func TestModelQuestionMarkOpensTutorialPreservingChoicesAndFilter(t *testing.T) {
	model := NewModel(testAssessments())
	footerView := ansi.Strip(model.View().Content)
	assertContains(t, footerView, "? tutorial")
	assertLinesFitWidth(t, footerView, 80)

	// Toggle "absent" and apply a filter before opening the tutorial.
	model = updateModel(t, model, keyPress("down"))
	model = updateModel(t, model, keyPress("space"))
	model.list.SetFilterText("absent")
	if !model.selected["absent"] || !model.userChoices["absent"] || model.list.FilterState() != list.FilterApplied {
		t.Fatalf("precondition failed: selected=%v choices=%v filter=%v", model.selected, model.userChoices, model.list.FilterState())
	}

	model = updateModel(t, model, keyPress("?"))
	if model.phase != phaseTutorial {
		t.Fatalf("phase after ? = %q, want %q", model.phase, phaseTutorial)
	}
	assertContains(t, ansi.Strip(model.View().Content), "Passo 1 de 5")

	// Resize inside tutorial updates tutorial dimensions cleanly.
	model = updateModel(t, model, tea.WindowSizeMsg{Width: 60, Height: 18})
	assertLinesFitWidth(t, model.View().Content, 60)

	// Completing or pressing esc returns to phaseList without losing state.
	model = updateModel(t, model, keyPress("esc"))
	if model.phase != phaseList {
		t.Fatalf("phase after esc in tutorial = %q, want %q", model.phase, phaseList)
	}
	if !model.selected["absent"] || !model.userChoices["absent"] || model.list.FilterState() != list.FilterApplied || len(model.list.VisibleItems()) != 1 {
		t.Fatalf("state lost after tutorial: selected=%v choices=%v filter=%v visible=%d",
			model.selected, model.userChoices, model.list.FilterState(), len(model.list.VisibleItems()))
	}

	// Completing all 5 steps in on-demand mode also returns to phaseList.
	model = updateModel(t, model, keyPress("?"))
	for range 5 {
		model = updateModel(t, model, keyPress("enter"))
	}
	if model.phase != phaseList {
		t.Fatalf("phase after completing on-demand tutorial = %q, want %q", model.phase, phaseList)
	}

	// ctrl+c inside on-demand tutorial quits cleanly as canceled.
	model = updateModel(t, model, keyPress("?"))
	updated, cmd := model.Update(keyPress("ctrl+c"))
	finalModel := updated.(Model)
	if finalModel.phase != phaseCanceled || cmd == nil {
		t.Fatalf("phase=%q cmd=%v, want phaseCanceled with quit cmd", finalModel.phase, cmd)
	}
}

func TestModelQuestionMarkDuringSearchTypesIntoFilter(t *testing.T) {
	model := updateModel(t, NewModel(testAssessments()), keyPress("/"))
	model = updateModel(t, model, keyPress("?"))
	if model.phase != phaseList || model.list.FilterInput.Value() != "?" {
		t.Fatalf("phase=%q filter=%q, want ? typed into search input", model.phase, model.list.FilterInput.Value())
	}
}

func advanceTutorialKey(t *testing.T, tutorial tutorialModel, key tea.KeyPressMsg) tutorialModel {
	t.Helper()
	updated, _, outcome := tutorial.Update(key)
	if outcome != tutorialOutcomeContinue {
		t.Fatalf("key %q outcome = %q, want continue", key.String(), outcome)
	}
	return updated
}

func assertLinesFitHeight(t *testing.T, view string, maxHeight int) {
	t.Helper()
	lines := strings.Split(view, "\n")
	if len(lines) > maxHeight {
		t.Fatalf("rendered height = %d lines, want at most %d\nview:\n%s", len(lines), maxHeight, ansi.Strip(view))
	}
}

func runTutorialSession(t *testing.T, steps []sessionStep) (struct{}, error, string) {
	t.Helper()
	return runScriptedSession(t, steps, func(ctx context.Context, input io.Reader, output io.Writer) (struct{}, error) {
		err := NewSelectionUI(input, output).WithWindowSize(80, 20).RunFirstRunTutorial(ctx)
		return struct{}{}, err
	})
}
