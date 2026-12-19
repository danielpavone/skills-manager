package tui

import (
	"fmt"
	"io"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/danielpavone/skills-manager/internal/project"
	"github.com/danielpavone/skills-manager/internal/termtext"
)

type skillItem struct {
	assessment project.LinkAssessment
}

func (i skillItem) FilterValue() string {
	return i.assessment.Skill.Name
}

type singleLineDelegate struct{}

func (singleLineDelegate) Height() int {
	return 1
}

func (singleLineDelegate) Spacing() int {
	return 0
}

func (singleLineDelegate) Update(tea.Msg, *list.Model) tea.Cmd {
	return nil
}

func newSearchableList(title string, items []list.Item, delegate list.ItemDelegate) list.Model {
	itemsList := list.New(items, delegate, 80, 12)
	itemsList.Title = title
	itemsList.FilterInput.Prompt = "pesquisa: "
	itemsList.SetShowTitle(false)
	itemsList.SetShowStatusBar(false)
	itemsList.SetShowHelp(false)
	itemsList.SetShowFilter(false)
	itemsList.DisableQuitKeybindings()
	return itemsList
}

type skillDelegate struct {
	singleLineDelegate
	selected map[string]bool
	styles   viewStyles
}

func newSkillDelegate(selected map[string]bool, styles viewStyles) skillDelegate {
	return skillDelegate{selected: selected, styles: styles}
}

func (d skillDelegate) Render(writer io.Writer, model list.Model, index int, item list.Item) {
	skill, ok := item.(skillItem)
	if !ok {
		return
	}
	line := formatSkillLine(skill, d.selected[skill.assessment.Skill.Name], index == model.Index(), d.styles)
	line = ansi.Truncate(line, maxWidth(model.Width()), "…")
	_, _ = fmt.Fprint(writer, line)
}

func formatSkillLine(item skillItem, selected, focused bool, styles viewStyles) string {
	marker, state := itemMarkerAndState(item.assessment, selected)
	prefix := "  "
	if focused {
		prefix = styles.focused.Render("> ")
	}
	if marker == "[-]" {
		marker = styles.remove.Render(marker)
	} else if selected {
		marker = styles.install.Render(marker)
	}
	if !isMutable(item.assessment.State) {
		marker = styles.warning.Render(marker)
	}
	name := fmt.Sprintf("%-24s", termtext.SingleLine(item.assessment.Skill.Name))
	if focused {
		name = styles.focused.Render(name)
	}
	return fmt.Sprintf("%s%s %s %s", prefix, marker, name, styles.muted.Render(state))
}

func itemMarkerAndState(assessment project.LinkAssessment, selected bool) (string, string) {
	switch assessment.State {
	case project.LinkInstalled:
		if selected {
			return "[x]", assessment.State.Label()
		}
		return "[-]", "remover"
	case project.LinkAbsent:
		if selected {
			return "[+]", "instalar"
		}
		return "[ ]", assessment.State.Label()
	default:
		return "[!]", assessment.State.Label() + " • bloqueada"
	}
}

func maxWidth(width int) int {
	if width < 1 {
		return 1
	}
	return width
}
