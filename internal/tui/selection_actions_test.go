package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/danielpavone/skills-manager/internal/project"
)

func TestBulkActionsRespectFilterAndUndoAllPendingChoices(t *testing.T) {
	m := NewModel(testAssessments())
	m = updateModel(t, m, keyPress("-"))
	m.list.SetFilterText("absent")
	m = updateModel(t, m, keyPress("+"))
	if m.selected["installed"] || !m.selected["absent"] || m.selected["wrong"] {
		t.Fatalf("choices=%v, expected only absent", m.selected)
	}
	view := ansi.Strip(m.View().Content)
	assertContains(t, view, "+1 instalar")
	assertContains(t, view, "-1 remover")
	assertContains(t, view, "resultados")
	m = updateModel(t, m, keyPress("u"))
	if !m.selected["installed"] || m.selected["absent"] || len(m.userChoices) != 0 || len(m.list.VisibleItems()) != 1 {
		t.Fatalf("choices=%v, expected original links with filter intact", m.selected)
	}
}

func TestBulkSelectionSkipsConflictsAcrossPages(t *testing.T) {
	links := append(testAssessments(), makeAssessment("broken", project.LinkBroken), makeAssessment("conflict", project.LinkConflict))
	m := updateModel(t, NewModel(links), tea.WindowSizeMsg{Width: 44, Height: 6})
	m = updateModel(t, m, keyPress("+"))
	chosen, err := m.Selection()
	if err != nil || strings.Join(chosen.SelectedNames, ",") != "installed,absent" {
		t.Fatalf("selection=%v error=%v, expected both mutable entries", chosen, err)
	}
	assertContains(t, ansi.Strip(m.View().Content), "+1 -0")
}

func TestBulkKeysAreTextDuringSearch(t *testing.T) {
	m := updateModel(t, NewModel(testAssessments()), keyPress("/"))
	for _, key := range []string{"u", "+", "-"} {
		m = updateModel(t, m, keyPress(key))
	}
	if m.list.FilterInput.Value() != "u+-" || len(m.userChoices) != 0 {
		t.Fatalf("input=%q choices=%v, expected search only", m.list.FilterInput.Value(), m.userChoices)
	}
}

func TestReviewScrollKeepsConfirmationVisible(t *testing.T) {
	m := updateModel(t, NewModel(testAssessments()), tea.WindowSizeMsg{Width: 60, Height: 6})
	for _, key := range []string{"-", "enter", "down", "up", "j", "j", "j", "j", "j", "j", "j", "j", "j"} {
		m = updateModel(t, m, keyPress(key))
	}
	view := ansi.Strip(m.View().Content)
	assertContains(t, view, "Conflitos bloqueados (1)")
	assertContains(t, view, "enter confirmar")
	if strings.Count(view, "\n") != 5 || m.scrollRow != m.maxScroll() {
		t.Fatalf("review=%q expected last six lines", view)
	}
	m = updateModel(t, m, tea.WindowSizeMsg{Width: 80, Height: 25})
	if m.scrollRow != 0 {
		t.Fatalf("scroll=%d, expected reset", m.scrollRow)
	}
}
