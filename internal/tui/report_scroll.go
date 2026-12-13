package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func (m *Model) scrollReport(key tea.KeyPressMsg) bool {
	switch key.String() {
	case "down", "j":
		m.scrollRow++
	case "up", "k":
		m.scrollRow--
	default:
		return false
	}
	m.scrollRow = max(0, min(m.scrollRow, m.maxScroll()))
	return true
}

func (m Model) reportLines() []string {
	if m.phase == phaseConfirm {
		return m.confirmationLines()
	}
	return m.resultLines()
}

func (m Model) maxScroll() int {
	return max(0, strings.Count(strings.Join(m.reportLines(), "\n"), "\n")-m.height)
}

func (m Model) fitReport(sections []string) string {
	lines := strings.Split(strings.Join(sections, "\n"), "\n")
	if len(lines) <= m.height {
		return fitViewWidth(lines, m.width)
	}
	first := min(m.scrollRow, len(lines)-m.height-1)
	header := fmt.Sprintf("  ↑/↓ %d/%d  %s", first+1, len(lines)-m.height, strings.TrimSpace(lines[1]))
	visible := []string{header}
	visible = append(visible, lines[first+2:first+max(2, m.height)]...)
	visible = append(visible, lines[len(lines)-1])
	return fitViewWidth(visible[:m.height], m.width)
}
