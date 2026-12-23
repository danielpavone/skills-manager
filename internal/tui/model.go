package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/danielpavone/skills-manager/internal/project"
	"github.com/danielpavone/skills-manager/internal/termtext"
)

type phase string

const (
	phaseList     phase = "list"
	phaseConfirm  phase = "confirm"
	phaseApplying phase = "applying"
	phaseSummary  phase = "summary"
	phaseError    phase = "error"
	phaseCanceled phase = "canceled"
)

type Model struct {
	assessments        []project.LinkAssessment
	selected           map[string]bool
	userChoices        map[string]bool
	list               list.Model
	styles             viewStyles
	phase              phase
	width              int
	height             int
	scrollRow          int
	result             project.BatchResult
	resultErr          error
	runContext         context.Context
	apply              func(context.Context, project.Selection) (project.BatchResult, error)
	quitAfterApply     bool
	hasApplied         bool
	catalogAdditions   CatalogAdditions
	assessmentReloader AssessmentReloader
	catalogAdd         catalogAddState
	catalogSwitch      catalogSwitchState
	tutorial           tutorialModel
	listStatus         statusBanner
}

func NewModel(assessments []project.LinkAssessment) Model {
	selected := initialSelection(assessments)
	items := assessmentItems(assessments)
	styles := newViewStyles()
	return Model{
		assessments: append([]project.LinkAssessment(nil), assessments...),
		selected:    selected,
		userChoices: make(map[string]bool),
		list:        newSkillsList(items, selected, styles),
		styles:      styles,
		phase:       phaseList,
		width:       80,
		height:      20,
	}
}

func newSkillsList(items []list.Item, selected map[string]bool, styles viewStyles) list.Model {
	delegate := newSkillDelegate(selected, styles)
	return newSearchableList("skills", items, delegate)
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if result, ok := msg.(applyResultMsg); ok {
		return m.finishApplying(result)
	}
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.resize(size.Width, size.Height)
		return m, nil
	}
	if updated, cmd, handled := m.handleCatalogAddMsg(msg); handled {
		return updated, cmd
	}
	if updated, cmd, handled := m.handleCatalogSwitchMsg(msg); handled {
		return updated, cmd
	}
	if updated, cmd, handled := m.handleTutorialMsg(msg); handled {
		return updated, cmd
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m.updateListMessage(msg)
	}
	return m.updateKey(key)
}

func (m Model) updateKey(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.phase == phaseList {
		return m.updateList(key)
	}
	if (m.phase == phaseConfirm || m.phase == phaseSummary) && m.scrollReport(key) {
		return m, nil
	}
	if m.phase == phaseConfirm {
		return m.updateConfirmation(key)
	}
	if m.phase == phaseApplying && isCancelKey(key) {
		m.quitAfterApply = true
		return m, nil
	}
	if m.phase == phaseSummary && isKey(key, "enter") {
		m.clearListStatus()
		m.phase = phaseList
		return m, nil
	}
	if (m.phase == phaseSummary || m.phase == phaseError) && isCancelKey(key) {
		return m, tea.Quit
	}
	return m, nil
}

func (m Model) updateListMessage(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.phase != phaseList {
		return m, nil
	}
	updated, command := m.list.Update(msg)
	m.list = updated
	return m, command
}

func (m Model) updateList(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case isKey(key, "ctrl+c"):
		m.phase = phaseCanceled
		return m, tea.Quit
	case m.list.FilterState() == list.Filtering:
		return m.updateListMessage(key)
	case m.list.FilterState() == list.FilterApplied && isKey(key, "esc"):
		return m.updateListMessage(key)
	default:
		return m.updateListAction(key)
	}
}

func (m Model) updateConfirmation(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if isConfirmKey(key) {
		return m.confirmApply()
	}
	if !isCancelKey(key) {
		return m, nil
	}
	if key.String() == "esc" {
		m.phase = phaseList
		return m, nil
	}
	m.phase = phaseCanceled
	return m, tea.Quit
}

func (m Model) confirmApply() (tea.Model, tea.Cmd) {
	if m.apply == nil {
		m.scrollRow = 0
		m.phase = phaseSummary
		return m, tea.Quit
	}
	selection, err := m.Selection()
	if err != nil {
		m.resultErr = err
		m.phase = phaseError
		return m, nil
	}
	m.phase = phaseApplying
	return m, m.applySelection(selection)
}

func (m *Model) resize(width, height int) {
	m.width = maxWidth(width)
	m.height = maxWidth(height)
	if m.phase == phaseConfirm || m.phase == phaseSummary {
		m.scrollRow = min(m.scrollRow, m.maxScroll())
	}
	m.list.SetSize(m.width, listHeight(m.height, m.listStatus.text != ""))
	m.catalogAdd.resize(m.width, m.height)
	m.resizeCatalogSwitch()
	m.resizeTutorial()
}

func (m *Model) toggleCurrent() {
	item, ok := m.list.SelectedItem().(skillItem)
	if !ok {
		return
	}
	m.setChoice(item.assessment, !m.selected[item.assessment.Skill.Name])
}

func (m *Model) recordUserChoice(name string, state project.LinkState, selected bool) {
	if m.userChoices == nil {
		m.userChoices = make(map[string]bool)
	}
	if selected == (state == project.LinkInstalled) {
		delete(m.userChoices, name)
		return
	}
	m.userChoices[name] = selected
}

func (m Model) View() tea.View {
	content := m.renderContent()
	view := tea.NewView(content)
	view.AltScreen = true
	return view
}

func (m Model) renderContent() string {
	if m.isCatalogAddPhase() {
		return m.renderCatalogAdd()
	}
	if m.phase == phaseCatalogSwitch {
		return m.catalogSwitch.browser.View()
	}
	if m.phase == phaseTutorial {
		return m.tutorial.View()
	}
	switch m.phase {
	case phaseConfirm, phaseSummary:
		return m.fitReport(m.reportLines())
	case phaseApplying:
		return fitViewWidth([]string{"", "  " + m.styles.title.Render("aplicando alterações..."), ""}, m.width)

	case phaseError:
		return fitViewWidth([]string{"", "  " + m.styles.title.Render("falha ao aplicar alterações"), "", "  " + termtext.MultiLine(m.resultErr.Error()), "", "  " + m.styles.muted.Render("q/esc sair")}, m.width)
	case phaseCanceled:
		return "operação cancelada"
	default:
		return m.renderList()
	}
}

func (m Model) confirmationLines() []string {
	installNames, removeNames, err := confirmationSkillNames(m.assessments, m.selected)
	if err != nil {
		return []string{"", m.styles.title.Render("confirmar alterações"), err.Error(), "esc voltar"}
	}
	installBlock := formatConfirmationGroup("Instalar", "+", installNames, m.styles.install)
	removeBlock := formatConfirmationGroup("Remover", "-", removeNames, m.styles.remove)
	locked := "  " + m.styles.warning.Render(fmt.Sprintf("Conflitos bloqueados (%d)", countLocked(m.assessments)))
	lines := []string{"", "  " + m.styles.title.Render("confirmar alterações"), "  " + m.styles.subtitle.Render("Revise o que será alterado antes de continuar"), "", installBlock, "", removeBlock, "", locked, "", "  " + m.styles.muted.Render("enter confirmar • esc voltar • q cancelar")}
	return lines
}

func confirmationSkillNames(assessments []project.LinkAssessment, selected map[string]bool) ([]string, []string, error) {
	selection, err := project.NewSelection(selectedNames(assessments, selected))
	if err != nil {
		return nil, nil, err
	}
	changes, err := project.PlanSelection(assessments, selection)
	if err != nil {
		return nil, nil, err
	}
	installNames, removeNames := confirmationChangeNames(changes)
	return installNames, removeNames, nil
}

func confirmationChangeNames(changes []project.SelectionChange) ([]string, []string) {
	installNames := make([]string, 0, len(changes))
	removeNames := make([]string, 0, len(changes))
	for _, change := range changes {
		if change.Action == project.ActionInstall {
			installNames = append(installNames, termtext.SingleLine(change.Skill.Name))
		}
		if change.Action == project.ActionRemove {
			removeNames = append(removeNames, termtext.SingleLine(change.Skill.Name))
		}
	}
	return installNames, removeNames
}

func formatConfirmationGroup(title, marker string, skillNames []string, style lipgloss.Style) string {
	header := "  " + style.Render(fmt.Sprintf("%s (%d)", title, len(skillNames)))
	if len(skillNames) == 0 {
		return header + "\n    nenhuma alteração"
	}
	itemPrefix := "    " + marker + " "
	return header + "\n" + itemPrefix + strings.Join(skillNames, "\n"+itemPrefix)
}

func fitViewWidth(lines []string, width int) string {
	fitted := make([]string, 0, len(lines))
	for _, section := range lines {
		for _, line := range strings.Split(section, "\n") {
			fitted = append(fitted, ansi.Truncate(line, maxWidth(width), "…"))
		}
	}
	return strings.Join(fitted, "\n")
}

func (m Model) Selection() (project.Selection, error) {
	if m.phase == phaseCanceled {
		return project.Selection{}, context.Canceled
	}
	return project.NewSelection(selectedNames(m.assessments, m.selected))
}

func (m Model) SetSummary(result project.BatchResult) Model {
	m.result = result
	m.scrollRow = 0
	m.phase = phaseSummary
	return m
}

type applyResultMsg struct {
	result project.BatchResult
	err    error
}

func (m Model) applySelection(selection project.Selection) tea.Cmd {
	return func() tea.Msg {
		result, err := m.apply(m.runContext, selection)
		return applyResultMsg{result: result, err: err}
	}
}

func (m Model) finishApplying(result applyResultMsg) (tea.Model, tea.Cmd) {
	if result.err != nil {
		m.resultErr = result.err
		m.phase = phaseError
		return m, nil
	}
	m = m.SetSummary(result.result)
	m.hasApplied = true
	m.assessments = project.ApplyOperationResults(m.assessments, result.result.Results)
	m.userChoices = pruneUserChoices(m.assessments, m.userChoices)
	m.selected = preserveSelection(m.assessments, m.userChoices)
	m.list.ResetFilter()
	_ = m.list.SetItems(assessmentItems(m.assessments))
	if m.quitAfterApply {
		return m, tea.Quit
	}
	return m, nil
}

type SelectionUI struct {
	input            io.Reader
	output           io.Writer
	catalogAdditions CatalogAdditions
	catalogSwitch    catalogSwitchOptions
	windowWidth      int
	windowHeight     int
}

func NewSelectionUI(input io.Reader, output io.Writer) SelectionUI {
	if input == nil {
		input = os.Stdin
	}
	if output == nil {
		output = os.Stdout
	}
	return SelectionUI{input: input, output: output}
}

func (ui SelectionUI) WithWindowSize(width, height int) SelectionUI {
	ui.windowWidth = width
	ui.windowHeight = height
	return ui
}

func (ui SelectionUI) Choose(ctx context.Context, assessments []project.LinkAssessment) (project.Selection, error) {
	finalModel, err := ui.run(ctx, NewModel(assessments))
	if err != nil {
		return project.Selection{}, err
	}
	return finalModel.Selection()
}

func (ui SelectionUI) ChooseAndApply(ctx context.Context, assessments []project.LinkAssessment, apply func(context.Context, project.Selection) (project.BatchResult, error)) (project.BatchResult, error) {
	model := NewModel(assessments)
	model.runContext = ctx
	model.apply = apply
	return ui.runSession(ctx, model)
}

func (ui SelectionUI) runSession(ctx context.Context, model Model) (project.BatchResult, error) {
	finalModel, err := ui.run(ctx, model)
	if err != nil {
		return project.BatchResult{}, err
	}
	if finalModel.resultErr != nil {
		return finalModel.result, finalModel.resultErr
	}
	if finalModel.phase == phaseCanceled && !finalModel.hasApplied {
		return project.BatchResult{}, context.Canceled
	}
	return finalModel.result, nil
}

func (ui SelectionUI) run(ctx context.Context, model Model) (Model, error) {
	final, err := ui.runProgram(ctx, model)
	if err != nil {
		return Model{}, err
	}
	finalModel, ok := final.(Model)
	if !ok {
		return Model{}, fmt.Errorf("modelo final inválido %T: esperado tui.Model", final)
	}
	return finalModel, nil
}

func (ui SelectionUI) runProgram(ctx context.Context, model tea.Model) (tea.Model, error) {
	options := []tea.ProgramOption{tea.WithContext(ctx), tea.WithInput(ui.input), tea.WithOutput(ui.output)}
	if ui.windowWidth > 0 && ui.windowHeight > 0 {
		options = append(options, tea.WithWindowSize(ui.windowWidth, ui.windowHeight))
	}
	final, err := tea.NewProgram(model, options...).Run()
	if errors.Is(err, tea.ErrProgramKilled) && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return final, err
}

func assessmentItems(assessments []project.LinkAssessment) []list.Item {
	items := make([]list.Item, 0, len(assessments))
	for _, assessment := range assessments {
		items = append(items, skillItem{assessment: assessment})
	}
	return items
}

func initialSelection(assessments []project.LinkAssessment) map[string]bool {
	selected := make(map[string]bool, len(assessments))
	for _, assessment := range assessments {
		selected[assessment.Skill.Name] = assessment.State == project.LinkInstalled
	}
	return selected
}

func selectedNames(assessments []project.LinkAssessment, selected map[string]bool) []string {
	names := make([]string, 0, len(assessments))
	for _, assessment := range assessments {
		if selected[assessment.Skill.Name] {
			names = append(names, assessment.Skill.Name)
		}
	}
	return names
}

func isMutable(state project.LinkState) bool {
	return state == project.LinkAbsent || state == project.LinkInstalled
}

func countLocked(assessments []project.LinkAssessment) int {
	count := 0
	for _, assessment := range assessments {
		if !isMutable(assessment.State) {
			count++
		}
	}
	return count
}
