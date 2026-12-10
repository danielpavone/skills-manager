package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/danielpavone/skills-manager/internal/app"
	"github.com/danielpavone/skills-manager/internal/project"
)

const (
	phaseAddSource     phase = "add_source"
	phaseAddLoading    phase = "add_loading"
	phaseAddSelect     phase = "add_select"
	phaseAddInstalling phase = "add_installing"
)

type CatalogAdditions interface {
	ListSourceSkills(ctx context.Context, source string) ([]app.SourceSkill, error)
	Prepare(ctx context.Context, source string, extraArgs []string) (app.PreparedCatalogAdd, error)
	Finish(ctx context.Context, prepared app.PreparedCatalogAdd, runErr error) (app.CatalogAddResult, error)
}

type AssessmentReloader interface {
	Reload(ctx context.Context) ([]project.LinkAssessment, error)
}

type AssessmentReloadFunc func(ctx context.Context) ([]project.LinkAssessment, error)

func (fn AssessmentReloadFunc) Reload(ctx context.Context) ([]project.LinkAssessment, error) {
	return fn(ctx)
}

type statusTone string

const (
	statusInfo    statusTone = "info"
	statusWarning statusTone = "warning"
	statusError   statusTone = "error"
)

type statusBanner struct {
	text string
	tone statusTone
}

type sourceSkillsLoadedMsg struct {
	requestID int
	source    string
	skills    []app.SourceSkill
	err       error
}

type catalogAddExecFinishedMsg struct {
	prepared app.PreparedCatalogAdd
	runErr   error
}

type catalogAddState struct {
	sourceInput    textinput.Model
	source         string
	sourceSkills   []app.SourceSkill
	sourceSelected map[string]bool
	sourceList     list.Model
	status         statusBanner
	requestID      int
	cancelLoad     context.CancelFunc
}

func (m Model) WithCatalogAdditions(additions CatalogAdditions, reloader AssessmentReloader) Model {
	m.catalogAdditions = additions
	m.assessmentReloader = reloader
	return m
}

func (ui SelectionUI) WithCatalogAdditions(additions CatalogAdditions) SelectionUI {
	ui.catalogAdditions = additions
	return ui
}

func (ui SelectionUI) ChooseAndApplyWithReload(
	ctx context.Context,
	assessments []project.LinkAssessment,
	apply func(context.Context, project.Selection) (project.BatchResult, error),
	reload func(context.Context) ([]project.LinkAssessment, error),
) (project.BatchResult, error) {
	model := NewModel(assessments)
	model.runContext = ctx
	model.apply = apply
	if ui.catalogAdditions != nil && reload != nil {
		model = model.WithCatalogAdditions(ui.catalogAdditions, AssessmentReloadFunc(reload))
	}
	return ui.runSession(ctx, model)
}

func (m Model) hasCatalogAdd() bool {
	return m.catalogAdditions != nil && m.assessmentReloader != nil
}

func (m Model) isCatalogAddPhase() bool {
	switch m.phase {
	case phaseAddSource, phaseAddLoading, phaseAddSelect, phaseAddInstalling:
		return true
	default:
		return false
	}
}

func (m Model) effectiveContext() context.Context {
	if m.runContext != nil {
		return m.runContext
	}
	return context.Background()
}

func (m Model) openCatalogAdd() (tea.Model, tea.Cmd) {
	if !m.hasCatalogAdd() {
		m.setListStatus(statusBanner{text: "adição do skills.sh indisponível nesta sessão", tone: statusWarning})
		return m, nil
	}
	m.clearListStatus()
	m.catalogAdd.openSourcePrompt(m.width)
	m.phase = phaseAddSource
	return m, m.catalogAdd.sourceInput.Focus()
}

func (m Model) handleCatalogAddMsg(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	if loaded, ok := msg.(sourceSkillsLoadedMsg); ok {
		updated, cmd := m.finishLoadingSourceSkills(loaded)
		return updated, cmd, true
	}
	if finished, ok := msg.(catalogAddExecFinishedMsg); ok {
		updated, cmd := m.finishCatalogInstall(finished)
		return updated, cmd, true
	}
	if m.isCatalogAddPhase() {
		updated, cmd := m.updateCatalogAdd(msg)
		return updated, cmd, true
	}
	return m, nil, false
}

func (m Model) updateCatalogAdd(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m.phase {
	case phaseAddSource:
		return m.updateAddSource(msg)
	case phaseAddLoading:
		return m.updateAddLoading(msg)
	case phaseAddSelect:
		return m.updateAddSelect(msg)
	default:
		return m, nil
	}
}

func (m Model) updateAddSource(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, isKeyMsg := msg.(tea.KeyPressMsg)
	if isKeyMsg {
		return m.updateAddSourceKey(key)
	}
	updated, cmd := m.catalogAdd.sourceInput.Update(msg)
	m.catalogAdd.sourceInput = updated
	return m, cmd
}

func (m Model) updateAddSourceKey(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch {
	case isKey(key, "ctrl+c"):
		m.phase = phaseCanceled
		return m, tea.Quit
	case isKey(key, "esc"):
		m.catalogAdd.reset()
		m.phase = phaseList
		return m, nil
	case isKey(key, "enter"):
		return m.submitAddSource()
	default:
		m.catalogAdd.status = statusBanner{}
		updated, cmd := m.catalogAdd.sourceInput.Update(key)
		m.catalogAdd.sourceInput = updated
		return m, cmd
	}
}

func (m Model) submitAddSource() (tea.Model, tea.Cmd) {
	source := strings.TrimSpace(m.catalogAdd.sourceInput.Value())
	if source == "" {
		m.catalogAdd.status = statusBanner{text: "informe uma fonte do skills.sh (ex.: owner/repo)", tone: statusWarning}
		return m, nil
	}
	m.catalogAdd.cancelPendingLoad()
	loadCtx, cancel := context.WithCancel(m.effectiveContext())
	m.catalogAdd.requestID++
	m.catalogAdd.source = source
	m.catalogAdd.status = statusBanner{}
	m.catalogAdd.cancelLoad = cancel
	m.phase = phaseAddLoading
	return m, loadSourceSkillsCmd(loadCtx, m.catalogAdditions, m.catalogAdd.requestID, source)
}

func loadSourceSkillsCmd(ctx context.Context, additions CatalogAdditions, requestID int, source string) tea.Cmd {
	return func() tea.Msg {
		skills, err := additions.ListSourceSkills(ctx, source)
		return sourceSkillsLoadedMsg{requestID: requestID, source: source, skills: skills, err: err}
	}
}

func (m Model) updateAddLoading(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	if isKey(key, "ctrl+c") {
		m.catalogAdd.abortLoading()
		m.phase = phaseCanceled
		return m, tea.Quit
	}
	if isKey(key, "esc") {
		m.catalogAdd.abortLoading()
		m.phase = phaseList
		return m, nil
	}
	return m, nil
}

func (m Model) finishLoadingSourceSkills(msg sourceSkillsLoadedMsg) (tea.Model, tea.Cmd) {
	if m.phase != phaseAddLoading || msg.requestID != m.catalogAdd.requestID {
		return m, nil
	}
	m.catalogAdd.cancelPendingLoad()
	if msg.err != nil {
		m.phase = phaseList
		m.setListStatus(statusBanner{text: msg.err.Error(), tone: statusError})
		return m, nil
	}
	if len(msg.skills) == 0 {
		m.phase = phaseList
		message := fmt.Sprintf("source_skills_empty %q: esperado pelo menos uma skill válida na fonte", msg.source)
		m.setListStatus(statusBanner{text: message, tone: statusError})
		return m, nil
	}
	m.catalogAdd.openSkillPicker(msg.skills, catalogSkillNameSet(m.assessments), m.styles, m.width, m.height)
	m.phase = phaseAddSelect
	return m, nil
}

func (m Model) updateAddSelect(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m.updateSourceListMessage(msg)
	}
	return m.updateAddSelectKey(key)
}

func (m Model) updateAddSelectKey(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if isKey(key, "ctrl+c") {
		m.phase = phaseCanceled
		return m, tea.Quit
	}
	state := m.catalogAdd.sourceList.FilterState()
	if state == list.Filtering || (state == list.FilterApplied && isKey(key, "esc")) {
		return m.updateSourceListMessage(key)
	}
	switch {
	case isKey(key, "esc"):
		m.catalogAdd.reset()
		m.phase = phaseList
		return m, nil
	case isKey(key, "space"):
		m.catalogAdd.toggleCurrentSkill(m.width, m.height)
		return m, nil
	case isKey(key, "enter"):
		return m.startCatalogInstall()
	default:
		return m.updateSourceListMessage(key)
	}
}

func (m Model) updateSourceListMessage(msg tea.Msg) (tea.Model, tea.Cmd) {
	updated, cmd := m.catalogAdd.sourceList.Update(msg)
	m.catalogAdd.sourceList = updated
	return m, cmd
}

func (m Model) startCatalogInstall() (tea.Model, tea.Cmd) {
	names := m.catalogAdd.selectedSkillNames()
	if len(names) == 0 {
		m.catalogAdd.status = statusBanner{text: "selecione ao menos uma skill com space antes de instalar", tone: statusWarning}
		m.catalogAdd.resize(m.width, m.height)
		return m, nil
	}
	extraArgs := append([]string{"--skill"}, names...)
	prepared, err := m.catalogAdditions.Prepare(m.effectiveContext(), m.catalogAdd.source, extraArgs)
	if err != nil {
		m.catalogAdd.reset()
		m.phase = phaseList
		m.setListStatus(statusBanner{text: err.Error(), tone: statusError})
		return m, nil
	}
	m.phase = phaseAddInstalling
	return m, execCatalogInstallCmd(prepared)
}

func execCatalogInstallCmd(prepared app.PreparedCatalogAdd) tea.Cmd {
	return tea.Exec(prepared.Command, func(runErr error) tea.Msg {
		return catalogAddExecFinishedMsg{prepared: prepared, runErr: runErr}
	})
}

func (m Model) finishCatalogInstall(msg catalogAddExecFinishedMsg) (tea.Model, tea.Cmd) {
	if !m.hasCatalogAdd() {
		return m, nil
	}
	ctx := m.effectiveContext()
	result, finishErr := m.catalogAdditions.Finish(ctx, msg.prepared, msg.runErr)
	reloaded, reloadErr := m.assessmentReloader.Reload(ctx)
	if reloadErr == nil {
		m.rebuildAssessments(reloaded)
	}
	m.catalogAdd.reset()
	m.phase = phaseList
	m.setListStatus(statusFromCatalogAdd(result, finishErr, reloadErr))
	return m, nil
}

func statusFromCatalogAdd(result app.CatalogAddResult, finishErr, reloadErr error) statusBanner {
	if finishErr != nil {
		return statusBanner{text: finishErr.Error(), tone: statusError}
	}
	if reloadErr != nil {
		return statusBanner{text: reloadErr.Error(), tone: statusError}
	}
	if len(result.AddedSkillNames) == 0 {
		return statusBanner{text: "nenhuma skill nova no catálogo", tone: statusInfo}
	}
	return statusBanner{text: "skills adicionadas: " + strings.Join(result.AddedSkillNames, ", "), tone: statusInfo}
}

func (m *Model) rebuildAssessments(assessments []project.LinkAssessment) {
	m.assessments = append([]project.LinkAssessment(nil), assessments...)
	m.selected = preserveSelection(m.assessments, m.selected)
	m.list = newSkillsList(assessmentItems(m.assessments), m.selected, m.styles)
	m.resize(m.width, m.height)
}

func preserveSelection(assessments []project.LinkAssessment, previous map[string]bool) map[string]bool {
	selected := make(map[string]bool, len(assessments))
	for _, assessment := range assessments {
		name := assessment.Skill.Name
		if !isMutable(assessment.State) {
			selected[name] = false
			continue
		}
		if prior, existed := previous[name]; existed {
			selected[name] = prior
			continue
		}
		selected[name] = assessment.State == project.LinkInstalled
	}
	return selected
}

func (m *Model) setListStatus(banner statusBanner) {
	m.listStatus = banner
	m.resize(m.width, m.height)
}

func (m *Model) clearListStatus() {
	if m.listStatus.text == "" {
		return
	}
	m.listStatus = statusBanner{}
	m.resize(m.width, m.height)
}

func (s *catalogAddState) openSourcePrompt(width int) {
	s.reset()
	s.sourceInput = newSourceInput(width)
}

func (s *catalogAddState) openSkillPicker(skills []app.SourceSkill, existing map[string]struct{}, styles viewStyles, width, height int) {
	s.sourceSkills = append([]app.SourceSkill(nil), skills...)
	s.sourceSelected = make(map[string]bool, len(skills))
	s.status = statusBanner{}
	items := sourceSkillItems(skills, existing)
	s.sourceList = newSourceSkillsList(items, s.sourceSelected, styles)
	s.resize(width, height)
}

func (s *catalogAddState) toggleCurrentSkill(width, height int) {
	item, ok := s.sourceList.SelectedItem().(sourceSkillItem)
	if !ok {
		return
	}
	name := item.skill.Name
	s.sourceSelected[name] = !s.sourceSelected[name]
	if s.status.text != "" {
		s.status = statusBanner{}
		s.resize(width, height)
	}
}

func (s *catalogAddState) selectedSkillNames() []string {
	names := make([]string, 0, len(s.sourceSkills))
	for _, skill := range s.sourceSkills {
		if s.sourceSelected[skill.Name] {
			names = append(names, skill.Name)
		}
	}
	return names
}

func (s *catalogAddState) abortLoading() {
	s.cancelPendingLoad()
	s.requestID++
	s.status = statusBanner{}
}

func (s *catalogAddState) cancelPendingLoad() {
	if s.cancelLoad == nil {
		return
	}
	s.cancelLoad()
	s.cancelLoad = nil
}

func (s *catalogAddState) reset() {
	s.cancelPendingLoad()
	s.source = ""
	s.sourceSkills = nil
	s.sourceSelected = nil
	s.status = statusBanner{}
}

func (s *catalogAddState) resize(width, height int) {
	s.sourceInput.SetWidth(sourceInputWidth(width))
	if len(s.sourceSkills) > 0 {
		s.sourceList.SetSize(width, listHeight(height, s.status.text != ""))
	}
}

func newSourceInput(width int) textinput.Model {
	input := textinput.New()
	input.Prompt = "Fonte: "
	input.Placeholder = "owner/repo"
	input.SetWidth(sourceInputWidth(width))
	return input
}

func sourceInputWidth(terminalWidth int) int {
	available := terminalWidth - 12
	if available < 12 {
		return 12
	}
	return available
}

func catalogSkillNameSet(assessments []project.LinkAssessment) map[string]struct{} {
	names := make(map[string]struct{}, len(assessments))
	for _, assessment := range assessments {
		names[assessment.Skill.Name] = struct{}{}
	}
	return names
}

func listHeight(height int, hasStatus bool) int {
	reservedRows := 9
	if height < 12 {
		reservedRows = 4
	}
	if hasStatus {
		reservedRows++
	}
	return maxWidth(height - reservedRows)
}
