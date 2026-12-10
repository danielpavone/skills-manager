package tui

import (
	"context"
	"slices"

	"charm.land/bubbles/v2/list"
	"charm.land/bubbles/v2/textinput"
	"github.com/danielpavone/skills-manager/internal/app"
	"github.com/danielpavone/skills-manager/internal/project"
)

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

func preserveSelection(assessments []project.LinkAssessment, userChoices map[string]bool) map[string]bool {
	selected := make(map[string]bool, len(assessments))
	for _, assessment := range assessments {
		name := assessment.Skill.Name
		if !isMutable(assessment.State) {
			selected[name] = false
			continue
		}
		if choice, chosen := userChoices[name]; chosen {
			selected[name] = choice
			continue
		}
		selected[name] = assessment.State == project.LinkInstalled
	}
	return selected
}

func pruneUserChoices(assessments []project.LinkAssessment, userChoices map[string]bool) map[string]bool {
	retained := make(map[string]bool, len(userChoices))
	for _, assessment := range assessments {
		name := assessment.Skill.Name
		choice, chosen := userChoices[name]
		if !chosen || !isMutable(assessment.State) {
			continue
		}
		if choice != (assessment.State == project.LinkInstalled) {
			retained[name] = choice
		}
	}
	return retained
}

func validateSelectedSourceSkills(names []string) string {
	if len(names) == 0 {
		return "selecione ao menos uma skill com space antes de instalar"
	}
	if slices.Contains(names, "*") {
		return `skill "*": skills.sh trata "*" como todas; esperado nome diferente`
	}
	return ""
}
