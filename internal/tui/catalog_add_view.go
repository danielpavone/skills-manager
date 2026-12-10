package tui

import (
	"fmt"
	"io"
	"strings"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/danielpavone/skills-manager/internal/app"
)

type sourceSkillItem struct {
	skill     app.SourceSkill
	inCatalog bool
}

func (i sourceSkillItem) FilterValue() string {
	return i.skill.Name
}

type sourceSkillDelegate struct {
	selected map[string]bool
	styles   viewStyles
}

func newSourceSkillDelegate(selected map[string]bool, styles viewStyles) sourceSkillDelegate {
	return sourceSkillDelegate{selected: selected, styles: styles}
}

func (d sourceSkillDelegate) Height() int { return 1 }

func (d sourceSkillDelegate) Spacing() int { return 0 }

func (d sourceSkillDelegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

func (d sourceSkillDelegate) Render(writer io.Writer, model list.Model, index int, item list.Item) {
	skill, ok := item.(sourceSkillItem)
	if !ok {
		return
	}
	line := formatSourceSkillLine(skill, d.selected[skill.skill.Name], index == model.Index(), d.styles)
	line = ansi.Truncate(line, maxWidth(model.Width()), "…")
	_, _ = fmt.Fprint(writer, line)
}

func formatSourceSkillLine(item sourceSkillItem, selected, focused bool, styles viewStyles) string {
	prefix := "  "
	if focused {
		prefix = styles.focused.Render("> ")
	}
	marker := "[ ]"
	if selected {
		marker = styles.selected.Render("[x]")
	}
	name := item.skill.Name
	if focused {
		name = styles.focused.Render(name)
	}
	return fmt.Sprintf("%s%s %s%s", prefix, marker, name, sourceSkillSuffix(item, styles))
}

func sourceSkillSuffix(item sourceSkillItem, styles viewStyles) string {
	parts := make([]string, 0, 2)
	if item.inCatalog {
		parts = append(parts, styles.warning.Render("[no catálogo]"))
	}
	if description := strings.TrimSpace(item.skill.Description); description != "" {
		parts = append(parts, styles.muted.Render("— "+description))
	}
	if len(parts) == 0 {
		return ""
	}
	return " " + strings.Join(parts, " ")
}

func sourceSkillItems(skills []app.SourceSkill, existing map[string]struct{}) []list.Item {
	items := make([]list.Item, 0, len(skills))
	for _, skill := range skills {
		_, inCatalog := existing[skill.Name]
		items = append(items, sourceSkillItem{skill: skill, inCatalog: inCatalog})
	}
	return items
}

func newSourceSkillsList(items []list.Item, selected map[string]bool, styles viewStyles) list.Model {
	delegate := newSourceSkillDelegate(selected, styles)
	itemsList := list.New(items, delegate, 80, 12)
	itemsList.Title = "skills da fonte"
	itemsList.FilterInput.Prompt = "pesquisa: "
	itemsList.SetShowTitle(false)
	itemsList.SetShowStatusBar(false)
	itemsList.SetShowHelp(false)
	itemsList.SetShowFilter(false)
	itemsList.DisableQuitKeybindings()
	return itemsList
}

func (m Model) renderCatalogAdd() string {
	switch m.phase {
	case phaseAddSource:
		return m.renderAddSource()
	case phaseAddLoading:
		return m.renderAddLoading()
	case phaseAddSelect:
		return m.renderAddSelect()
	default:
		return m.renderAddInstalling()
	}
}

func (m Model) renderAddSource() string {
	title := "  " + m.styles.title.Render("Adicionar skill do skills.sh ao catálogo")
	label := "  " + m.styles.subtitle.Render("Fonte do skills.sh")
	input := "  " + m.catalogAdd.sourceInput.View()
	help := "  " + m.styles.muted.Render("enter buscar skills • esc cancelar")
	lines := []string{title, label, input}
	if m.height >= 12 {
		subtitle := "  " + m.styles.subtitle.Render("Informe a fonte para listar as skills disponíveis")
		lines = []string{"", title, subtitle, "", label, input, ""}
	}
	if status := renderStatusBanner(m.catalogAdd.status, m.styles); status != "" {
		lines = append(lines, status)
	}
	lines = append(lines, help)
	return fitViewWidth(lines, m.width)
}

func (m Model) renderAddLoading() string {
	title := "  " + m.styles.title.Render("Adicionar skill do skills.sh ao catálogo")
	loading := "  carregando… (" + m.catalogAdd.source + ")"
	help := "  " + m.styles.muted.Render("esc cancelar")
	if m.height < 12 {
		return fitViewWidth([]string{title, loading, help}, m.width)
	}
	return fitViewWidth([]string{"", title, "", loading, "", help}, m.width)
}

func (m Model) renderAddSelect() string {
	title := "  " + m.styles.title.Render("Adicionar skill do skills.sh ao catálogo")
	search := "  " + m.styles.muted.Render("pressione / para pesquisar")
	if m.catalogAdd.sourceList.FilterState() != list.Unfiltered {
		search = "  " + m.catalogAdd.sourceList.FilterInput.View()
	}
	help := "  " + m.styles.muted.Render("↑/↓ ou j/k mover • space marcar • / pesquisar • enter instalar • esc voltar")
	lines := m.addSelectLayout(title, search, help)
	return fitViewWidth(lines, m.width)
}

func (m Model) addSelectLayout(title, search, help string) []string {
	status := renderStatusBanner(m.catalogAdd.status, m.styles)
	if m.height < 12 {
		return compactListLines(title, search, m.catalogAdd.sourceList.View(), status, help)
	}
	subtitle := "  " + m.styles.subtitle.Render("Fonte: "+m.catalogAdd.source)
	return fullListLines(title, subtitle, search, m.catalogAdd.sourceList.View(), status, help)
}

func (m Model) renderAddInstalling() string {
	title := "  " + m.styles.title.Render("Adicionar skill do skills.sh ao catálogo")
	status := "  instalando skills de " + m.catalogAdd.source + "…"
	return fitViewWidth([]string{"", title, "", status, ""}, m.width)
}

func compactListLines(title, search, body, status, help string) []string {
	lines := []string{title, search, body}
	if status != "" {
		lines = append(lines, status)
	}
	return append(lines, help)
}

func fullListLines(title, subtitle, search, body, status, help string) []string {
	lines := []string{"", title, subtitle, "", search, "", body, ""}
	if status != "" {
		lines = append(lines, status)
	}
	return append(lines, help)
}

func renderStatusBanner(banner statusBanner, styles viewStyles) string {
	if banner.text == "" {
		return ""
	}
	switch banner.tone {
	case statusError:
		return "  " + styles.remove.Render("erro: "+banner.text)
	case statusWarning:
		return "  " + styles.warning.Render("aviso: "+banner.text)
	default:
		if strings.HasPrefix(banner.text, "skills adicionadas:") {
			return "  " + styles.install.Render(banner.text)
		}
		return "  " + styles.muted.Render(banner.text)
	}
}
