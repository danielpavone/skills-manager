package tui

import (
	"fmt"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/danielpavone/skills-manager/internal/project"
)

func (m *Model) setChoice(link project.LinkAssessment, selected bool) {
	if !isMutable(link.State) {
		return
	}
	m.selected[link.Skill.Name] = selected
	m.recordUserChoice(link.Skill.Name, link.State, selected)
}

func (m *Model) selectMatches(selected bool) {
	for _, entry := range m.list.VisibleItems() {
		if item, ok := entry.(skillItem); ok {
			m.setChoice(item.assessment, selected)
		}
	}
}

func (m *Model) resetChoices() {
	for _, link := range m.assessments {
		m.setChoice(link, link.State == project.LinkInstalled)
	}
}

func (m Model) listHeading() string {
	installs, removals := 0, 0
	for _, selected := range m.userChoices {
		if selected {
			installs++
		} else {
			removals++
		}
	}
	counts := fmt.Sprintf("  Total %d  •  +%d instalar  •  -%d remover  •  Bloqueadas %d", len(m.assessments), installs, removals, countLocked(m.assessments))
	if m.width < 74 {
		counts = fmt.Sprintf("  +%d -%d", installs, removals)
	}
	return "  " + m.styles.title.Render("skills-manager") + counts
}

func (m Model) listHint() string {
	if m.list.FilterState() == list.Filtering {
		return "enter filtrar • esc cancelar"
	}
	scope := "todas"
	if m.list.FilterState() == list.FilterApplied {
		scope = "resultados"
	}
	return fmt.Sprintf("+ marcar %s • - desmarcar • u desfazer tudo", scope)
}

func (m Model) renderList() string {
	title := m.listHeading()
	search := "  " + m.styles.muted.Render(m.listHint()+" • pressione / para pesquisar")
	if m.list.FilterState() != list.Unfiltered {
		search = "  " + m.list.FilterInput.View() + "  " + m.styles.muted.Render(m.listHint())
	}
	helpText := "↑/↓ • space • a adicionar • c catálogo • enter revisar • ? tutorial • q sair"
	if m.width >= 94 {
		helpText = "↑/↓ mover • space marcar • a adicionar • c catálogo • enter revisar • ? tutorial • q sair"
	}
	help := "  " + m.styles.muted.Render(helpText)
	status := renderStatusBanner(m.listStatus, m.styles)
	if m.height < 12 {
		return fitViewWidth(compactListLines(title, search, m.list.View(), status, help), m.width)
	}
	subtitle := "  " + m.styles.subtitle.Render("Selecione as skills deste projeto"+m.catalogSwitch.subtitleSuffix())
	return fitViewWidth(fullListLines(title, subtitle, search, m.list.View(), status, help), m.width)
}

func (m Model) updateListAction(key tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch key.String() {
	case "space":
		m.toggleCurrent()
	case "+", "-":
		m.selectMatches(isKey(key, "+"))
	case "u":
		m.resetChoices()
	case "a":
		return m.openCatalogAdd()
	case "c":
		return m.openCatalogSwitch()
	case "?":
		return m.openTutorial()
	case "enter":
		m.phase, m.scrollRow = phaseConfirm, 0
	case "esc", "q":
		m.phase = phaseCanceled
		return m, tea.Quit
	default:
		return m.updateListMessage(key)
	}
	return m, nil
}
