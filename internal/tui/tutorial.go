package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/danielpavone/skills-manager/internal/app"
)

const phaseTutorial phase = "tutorial"

type tutorialMode string

const (
	tutorialModeFirstRun tutorialMode = "first_run"
	tutorialModeOnDemand tutorialMode = "on_demand"
)

type tutorialOutcome string

const (
	tutorialOutcomeContinue  tutorialOutcome = ""
	tutorialOutcomeCompleted tutorialOutcome = "completed"
	tutorialOutcomeSkipped   tutorialOutcome = "skipped"
	tutorialOutcomeCanceled  tutorialOutcome = "canceled"
	tutorialOutcomeQuit      tutorialOutcome = "quit"
)

const (
	tutorialStepWelcome = iota
	tutorialStepSelect
	tutorialStepFilter
	tutorialStepConfirm
	tutorialStepNext
	tutorialTotalSteps
)

type tutorialSkill struct {
	name        string
	description string
}

type tutorialModel struct {
	mode            tutorialMode
	step            int
	styles          viewStyles
	width           int
	height          int
	skills          []tutorialSkill
	selected        map[string]bool
	cursor          int
	filterInput     textinput.Model
	filterEditing   bool
	filterQuery     string
	step2Moved      bool
	step2Toggled    bool
	step3Filtered   bool
	step3BulkAction string
	step4Applied    bool
}

func newTutorial(mode tutorialMode, styles viewStyles, width, height int) tutorialModel {
	model := tutorialModel{
		mode:        mode,
		step:        tutorialStepWelcome,
		styles:      styles,
		width:       maxWidth(width),
		height:      maxWidth(height),
		skills:      defaultTutorialSkills(),
		selected:    make(map[string]bool),
		filterInput: newTutorialFilterInput(width),
	}
	return model
}

func defaultTutorialSkills() []tutorialSkill {
	return []tutorialSkill{
		{name: "code-review", description: "revisão de código"},
		{name: "tdd", description: "testes automatizados"},
		{name: "git-commit", description: "commits padronizados"},
	}
}

func newTutorialFilterInput(width int) textinput.Model {
	input := textinput.New()
	input.Prompt = "pesquisa: "
	input.Placeholder = "ex: tdd"
	input.SetWidth(tutorialFilterInputWidth(width))
	return input
}

func tutorialFilterInputWidth(width int) int {
	available := maxWidth(width) - 26
	if available < 10 {
		return 10
	}
	if available > 32 {
		return 32
	}
	return available
}

func (t *tutorialModel) resize(width, height int) {
	t.width = maxWidth(width)
	t.height = maxWidth(height)
	t.filterInput.SetWidth(tutorialFilterInputWidth(t.width))
}

func (t tutorialModel) Update(msg tea.Msg) (tutorialModel, tea.Cmd, tutorialOutcome) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		t.resize(size.Width, size.Height)
		return t, nil, tutorialOutcomeContinue
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return t.updateFilterMsg(msg)
	}
	return t.updateKey(key)
}

func (t tutorialModel) updateFilterMsg(msg tea.Msg) (tutorialModel, tea.Cmd, tutorialOutcome) {
	if t.step != tutorialStepFilter || !t.filterEditing {
		return t, nil, tutorialOutcomeContinue
	}
	updated, cmd := t.filterInput.Update(msg)
	t.filterInput = updated
	return t, cmd, tutorialOutcomeContinue
}

func (t tutorialModel) updateKey(key tea.KeyPressMsg) (tutorialModel, tea.Cmd, tutorialOutcome) {
	if isKey(key, "ctrl+c") {
		return t, nil, tutorialOutcomeQuit
	}
	if t.step == tutorialStepFilter && t.filterEditing {
		return t.updateFilterInputKey(key)
	}
	if handled, cmd, outcome := t.updateStepAction(key); handled {
		return t, cmd, outcome
	}
	return t.updateNavigationKey(key)
}

func (t tutorialModel) updateFilterInputKey(key tea.KeyPressMsg) (tutorialModel, tea.Cmd, tutorialOutcome) {
	if isKey(key, "enter") {
		t.filterEditing = false
		t.filterInput.Blur()
		t.syncFilter()
		return t, nil, tutorialOutcomeContinue
	}
	if isKey(key, "esc") {
		t.clearFilter()
		return t, nil, tutorialOutcomeContinue
	}
	updated, cmd := t.filterInput.Update(key)
	t.filterInput = updated
	t.syncFilter()
	return t, cmd, tutorialOutcomeContinue
}

func (t *tutorialModel) updateStepAction(key tea.KeyPressMsg) (bool, tea.Cmd, tutorialOutcome) {
	switch t.step {
	case tutorialStepSelect:
		return t.updateSelectKey(key), nil, tutorialOutcomeContinue
	case tutorialStepFilter:
		return t.updateFilterStepKey(key)
	case tutorialStepConfirm:
		if isKey(key, "y") {
			t.step4Applied = true
			return true, nil, tutorialOutcomeContinue
		}
	}
	return false, nil, tutorialOutcomeContinue
}

func (t *tutorialModel) updateSelectKey(key tea.KeyPressMsg) bool {
	switch {
	case isKey(key, "up", "k"):
		t.moveCursor(-1)
		t.step2Moved = true
		return true
	case isKey(key, "down", "j"):
		t.moveCursor(1)
		t.step2Moved = true
		return true
	case isKey(key, "space"):
		t.toggleCurrentSkill()
		t.step2Toggled = true
		return true
	default:
		return false
	}
}

func (t *tutorialModel) updateFilterStepKey(key tea.KeyPressMsg) (bool, tea.Cmd, tutorialOutcome) {
	switch {
	case isKey(key, "/"):
		t.filterEditing = true
		cmd := t.filterInput.Focus()
		return true, cmd, tutorialOutcomeContinue
	case isKey(key, "esc") && t.filterQuery != "":
		t.clearFilter()
		return true, nil, tutorialOutcomeContinue
	case isKey(key, "up", "k"):
		t.moveCursor(-1)
		return true, nil, tutorialOutcomeContinue
	case isKey(key, "down", "j"):
		t.moveCursor(1)
		return true, nil, tutorialOutcomeContinue
	case isKey(key, "space"):
		t.toggleCurrentSkill()
		return true, nil, tutorialOutcomeContinue
	case isKey(key, "+"):
		t.applyBulkSelection(true, "+")
		return true, nil, tutorialOutcomeContinue
	case isKey(key, "-"):
		t.applyBulkSelection(false, "-")
		return true, nil, tutorialOutcomeContinue
	case isKey(key, "u"):
		clear(t.selected)
		t.step3BulkAction = "u"
		t.step4Applied = false
		return true, nil, tutorialOutcomeContinue
	default:
		return false, nil, tutorialOutcomeContinue
	}
}

func (t tutorialModel) updateNavigationKey(key tea.KeyPressMsg) (tutorialModel, tea.Cmd, tutorialOutcome) {
	switch {
	case isKey(key, "s") && t.mode == tutorialModeFirstRun:
		return t, nil, tutorialOutcomeSkipped
	case isKey(key, "esc", "q"):
		return t, nil, tutorialOutcomeCanceled
	case isKey(key, "left", "h"):
		t.goToStep(t.step - 1)
	case isKey(key, "enter"):
		if t.step == tutorialStepNext {
			return t, nil, tutorialOutcomeCompleted
		}
		t.goToStep(t.step + 1)
	case isKey(key, "right", "l"):
		if t.step < tutorialStepNext {
			t.goToStep(t.step + 1)
		}
	}
	return t, nil, tutorialOutcomeContinue
}

func (t *tutorialModel) goToStep(next int) {
	if next < tutorialStepWelcome {
		next = tutorialStepWelcome
	}
	if next >= tutorialTotalSteps {
		next = tutorialStepNext
	}
	t.filterEditing = false
	t.filterInput.Blur()
	t.step = next
	t.clampCursor()
}

func (t *tutorialModel) moveCursor(delta int) {
	visible := t.stepSkills()
	if len(visible) == 0 {
		t.cursor = 0
		return
	}
	t.cursor = max(0, min(t.cursor+delta, len(visible)-1))
}

func (t *tutorialModel) clampCursor() {
	visible := t.stepSkills()
	if len(visible) == 0 {
		t.cursor = 0
		return
	}
	if t.cursor >= len(visible) {
		t.cursor = len(visible) - 1
	}
	if t.cursor < 0 {
		t.cursor = 0
	}
}

func (t *tutorialModel) toggleCurrentSkill() {
	visible := t.stepSkills()
	if len(visible) == 0 || t.cursor < 0 || t.cursor >= len(visible) {
		return
	}
	name := visible[t.cursor].name
	if t.selected[name] {
		delete(t.selected, name)
	} else {
		t.selected[name] = true
	}
	t.step4Applied = false
}

func (t *tutorialModel) applyBulkSelection(selected bool, action string) {
	for _, skill := range t.stepSkills() {
		if selected {
			t.selected[skill.name] = true
		} else {
			delete(t.selected, skill.name)
		}
	}
	t.step3BulkAction = action
	t.step4Applied = false
}

func (t *tutorialModel) syncFilter() {
	t.filterQuery = strings.TrimSpace(t.filterInput.Value())
	if t.filterQuery != "" {
		t.step3Filtered = true
	}
	t.clampCursor()
}

func (t *tutorialModel) clearFilter() {
	t.filterEditing = false
	t.filterInput.Blur()
	t.filterInput.SetValue("")
	t.filterQuery = ""
	t.clampCursor()
}

func (t tutorialModel) stepSkills() []tutorialSkill {
	if t.step != tutorialStepFilter || t.filterQuery == "" {
		return t.skills
	}
	needle := strings.ToLower(t.filterQuery)
	matches := make([]tutorialSkill, 0, len(t.skills))
	for _, skill := range t.skills {
		if strings.Contains(strings.ToLower(skill.name), needle) {
			matches = append(matches, skill)
		}
	}
	return matches
}

func (t tutorialModel) selectedSkillNames() []string {
	names := make([]string, 0, len(t.skills))
	for _, skill := range t.skills {
		if t.selected[skill.name] {
			names = append(names, skill.name)
		}
	}
	return names
}

func (t tutorialModel) previewSkillNames() []string {
	if names := t.selectedSkillNames(); len(names) > 0 {
		return names
	}
	return []string{"code-review (exemplo)"}
}

type tutorialProgramModel struct {
	tutorial tutorialModel
	outcome  tutorialOutcome
}

func (m tutorialProgramModel) Init() tea.Cmd { return nil }

func (m tutorialProgramModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	updated, cmd, outcome := m.tutorial.Update(msg)
	m.tutorial = updated
	if outcome != tutorialOutcomeContinue {
		m.outcome = outcome
		return m, tea.Quit
	}
	return m, cmd
}

func (m tutorialProgramModel) View() tea.View {
	view := tea.NewView(m.tutorial.View())
	view.AltScreen = true
	return view
}

func (ui SelectionUI) RunFirstRunTutorial(ctx context.Context) error {
	width, height := 80, 20
	if ui.windowWidth > 0 && ui.windowHeight > 0 {
		width, height = ui.windowWidth, ui.windowHeight
	}
	model := tutorialProgramModel{
		tutorial: newTutorial(tutorialModeFirstRun, newViewStyles(), width, height),
	}
	final, err := ui.runProgram(ctx, model)
	if err != nil {
		return err
	}
	return finishFirstRunTutorial(final)
}

func finishFirstRunTutorial(final tea.Model) error {
	program, ok := final.(tutorialProgramModel)
	if !ok {
		return fmt.Errorf("modelo final inválido %T: esperado tui.tutorialProgramModel", final)
	}
	if program.outcome == tutorialOutcomeCompleted || program.outcome == tutorialOutcomeSkipped {
		return nil
	}
	return app.ErrSelectionCanceled
}

func (m Model) openTutorial() (tea.Model, tea.Cmd) {
	m.tutorial = newTutorial(tutorialModeOnDemand, m.styles, m.width, m.height)
	m.phase = phaseTutorial
	return m, nil
}

func (m Model) handleTutorialMsg(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	if m.phase != phaseTutorial {
		return m, nil, false
	}
	updated, cmd, outcome := m.tutorial.Update(msg)
	m.tutorial = updated
	switch outcome {
	case tutorialOutcomeCompleted, tutorialOutcomeSkipped, tutorialOutcomeCanceled:
		m.phase = phaseList
		return m, nil, true
	case tutorialOutcomeQuit:
		m.phase = phaseCanceled
		return m, tea.Quit, true
	default:
		return m, cmd, true
	}
}

func (m *Model) resizeTutorial() {
	if m.phase != phaseTutorial {
		return
	}
	m.tutorial.resize(m.width, m.height)
}
