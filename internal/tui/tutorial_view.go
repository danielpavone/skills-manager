package tui

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/danielpavone/skills-manager/internal/termtext"
)

func (t tutorialModel) View() string {
	lines := make([]string, 0, 20)
	if t.height >= 20 {
		lines = append(lines, "")
	}
	lines = append(lines, t.renderHeader(), t.renderStepTitle())
	if t.height >= 15 {
		lines = append(lines, "")
	}
	lines = append(lines, t.renderStepBody()...)
	if t.height >= 15 {
		lines = append(lines, "")
	}
	lines = append(lines, t.renderFooter())
	return fitTutorialLines(lines, t.width, t.height)
}

func (t tutorialModel) renderHeader() string {
	dots := t.renderProgressDots()
	label := fmt.Sprintf("Passo %d de %d", t.step+1, tutorialTotalSteps)
	if t.width < 52 {
		return "  " + t.styles.title.Render(label) + "  " + dots
	}
	return "  " + t.styles.title.Render("Tutorial interativo") + "  " + t.styles.subtitle.Render(label) + "  " + dots
}

func (t tutorialModel) renderProgressDots() string {
	parts := make([]string, tutorialTotalSteps)
	for index := range tutorialTotalSteps {
		switch {
		case index < t.step:
			parts[index] = t.styles.install.Render("●")
		case index == t.step:
			parts[index] = t.styles.focused.Render("●")
		default:
			parts[index] = t.styles.muted.Render("○")
		}
	}
	return strings.Join(parts, " ")
}

func (t tutorialModel) renderStepTitle() string {
	titles := [tutorialTotalSteps]string{
		"1. Como o skills-manager funciona",
		"2. Prática: navegar e marcar skills",
		"3. Prática: filtrar e ações em lote",
		"4. Revisar com segurança antes de aplicar",
		"5. Próximos passos e atalhos essenciais",
	}
	return "  " + t.styles.focused.Render(titles[t.step])
}

func (t tutorialModel) renderStepBody() []string {
	switch t.step {
	case tutorialStepWelcome:
		return t.renderWelcomeBody()
	case tutorialStepSelect:
		return t.renderSelectBody()
	case tutorialStepFilter:
		return t.renderFilterBody()
	case tutorialStepConfirm:
		return t.renderConfirmBody()
	default:
		return t.renderNextStepsBody()
	}
}

func (t tutorialModel) renderWelcomeBody() []string {
	lines := t.renderDiagram()
	if t.height >= 16 {
		lines = append(lines, "")
	}
	secondLine := "  • Atualizar no catálogo atualiza todos os projetos vinculados."
	if t.width < 66 {
		secondLine = "  • Atualizar no catálogo reflete nos projetos vinculados."
	}
	lines = append(lines,
		"  • Suas skills ficam em um só lugar, sem duplicar arquivos.",
		secondLine,
	)
	return lines
}

func (t tutorialModel) renderDiagram() []string {
	if t.width < 46 || t.height < 16 {
		return []string{
			"  " + t.styles.focused.Render("Catálogo central") + " " + t.styles.muted.Render("(ex: ~/skills-repository/.agents/skills)"),
			"    " + t.styles.install.Render("↓ link simbólico"),
			"  " + t.styles.focused.Render("Projeto atual") + " " + t.styles.muted.Render("(.agents/skills, .claude/skills ou .devin/skills)"),
		}
	}
	boxWidth := min(t.width-4, 68)
	catalogText := t.styles.focused.Render("Catálogo central") + "\n" + t.styles.muted.Render("ex: ~/skills-repository/.agents/skills")
	projectText := t.styles.focused.Render("Projeto atual") + "\n" + t.styles.muted.Render(".agents/skills, .claude/skills ou .devin/skills")
	if boxWidth >= 66 {
		catalogText = t.styles.focused.Render("Catálogo central") + " " + t.styles.muted.Render("(ex: ~/skills-repository/.agents/skills)")
		projectText = t.styles.focused.Render("Projeto atual") + " " + t.styles.muted.Render("(.agents/skills, .claude/skills ou .devin/skills)")
	}
	catalogBox := tutorialBoxStyle(lipgloss.Cyan, boxWidth).Render(catalogText)
	projectBox := tutorialBoxStyle(lipgloss.Green, boxWidth).Render(projectText)
	arrow := "      " + t.styles.install.Render("▼ link simbólico (sem cópias)")
	return []string{indentBlock(catalogBox, "  "), arrow, indentBlock(projectBox, "  ")}
}

func tutorialBoxStyle(borderColor color.Color, width int) lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(borderColor).
		Padding(0, 1).
		Width(width)
}

func indentBlock(block, prefix string) string {
	rows := strings.Split(block, "\n")
	for index, row := range rows {
		rows[index] = prefix + row
	}
	return strings.Join(rows, "\n")
}

func (t tutorialModel) renderSelectBody() []string {
	count := len(t.selectedSkillNames())
	counter := t.styles.install.Render(fmt.Sprintf("+%d instalar", count))
	lines := []string{
		"  " + t.styles.subtitle.Render("Simulação em memória (exemplo)") + "  •  " + counter,
		"",
	}
	lines = append(lines, t.renderSimulatedSkills(t.skills)...)
	lines = append(lines, "", "  "+t.renderSelectMission(count))
	return lines
}

func (t tutorialModel) renderSelectMission(selectedCount int) string {
	if selectedCount > 0 && t.step2Moved {
		if t.width < 68 {
			return t.styles.install.Render("✓ Boa! Você marcou uma skill — enter/→ para avançar.")
		}
		return t.styles.install.Render("✓ Boa! Você navegou e marcou uma skill — enter ou → para avançar.")
	}
	if selectedCount > 0 {
		return t.styles.install.Render("✓ Boa! Você marcou uma skill — teste ↑/↓ ou avance com →.")
	}
	if t.step2Moved {
		return t.styles.warning.Render("Missão: pressione space para marcar a skill destacada.")
	}
	return t.styles.warning.Render("Missão: use ↑/↓ (j/k) para mover e space para marcar.")
}

func (t tutorialModel) renderFilterBody() []string {
	count := len(t.selectedSkillNames())
	counter := t.styles.install.Render(fmt.Sprintf("+%d instalar", count))
	lines := []string{
		"  " + t.styles.subtitle.Render("Simulação em memória (exemplo)") + "  •  " + counter,
		"  " + t.renderFilterBar(),
		"",
	}
	visible := t.stepSkills()
	if len(visible) == 0 {
		lines = append(lines, "  "+t.styles.muted.Render("nenhuma skill encontrada para o filtro (esc limpa)"))
	} else {
		lines = append(lines, t.renderSimulatedSkills(visible)...)
	}
	lines = append(lines, "", "  "+t.renderFilterMission())
	return lines
}

func (t tutorialModel) renderFilterBar() string {
	if t.filterEditing {
		return t.filterInput.View() + "  " + t.styles.muted.Render("enter fixar • esc limpar")
	}
	if t.filterQuery != "" {
		return t.styles.focused.Render("filtro: "+termtext.SingleLine(t.filterQuery)) + "  " + t.styles.muted.Render("esc limpar • / editar")
	}
	if t.width < 75 {
		return t.styles.muted.Render("/ filtrar (ex: tdd) • + marcar • - desmarcar • u desfazer")
	}
	return t.styles.muted.Render("pressione / para filtrar (ex: tdd) • + marcar • - desmarcar • u desfazer")
}

func (t tutorialModel) renderFilterMission() string {
	if t.step3Filtered && t.step3BulkAction != "" {
		return t.styles.install.Render("✓ Muito bem! Você testou o filtro e as ações em lote.")
	}
	if t.step3Filtered {
		return t.styles.install.Render("✓ Muito bem! Filtro ativo — teste +, - ou avance com →.")
	}
	if t.step3BulkAction != "" {
		return t.styles.install.Render("✓ Muito bem! Ação em lote aplicada — teste / ou →.")
	}
	return t.styles.warning.Render("Missão: pressione / para filtrar ou +, - e u em lote.")
}

func (t tutorialModel) renderSimulatedSkills(skills []tutorialSkill) []string {
	lines := make([]string, 0, len(skills))
	for index, skill := range skills {
		focused := index == t.cursor
		selected := t.selected[skill.name]
		prefix := "  "
		if focused {
			prefix = t.styles.focused.Render("> ")
		}
		marker := "[ ]"
		state := skill.description
		if selected {
			marker = t.styles.install.Render("[x]")
			state = "instalar"
		}
		name := fmt.Sprintf("%-14s", skill.name)
		if focused {
			name = t.styles.focused.Render(name)
		}
		lines = append(lines, fmt.Sprintf("  %s%s %s %s", prefix, marker, name, t.styles.muted.Render(state)))
	}
	return lines
}

func (t tutorialModel) renderConfirmBody() []string {
	names := t.previewSkillNames()
	if t.step4Applied {
		return t.renderConfirmApplied(names)
	}
	lines := []string{
		"  " + t.styles.subtitle.Render("Prévia simulada — nada será gravado no disco"),
		"",
		formatConfirmationGroup("Instalar", "+", names, t.styles.install),
		"  " + t.styles.warning.Render("Conflitos bloqueados (1)"),
		"    " + t.styles.warning.Render("!") + " legacy-skill: arquivo local (preservado)",
		"",
		"  " + t.styles.muted.Render("Arquivos já existentes nunca são sobrescritos."),
		"  " + t.styles.muted.Render("Remover exclui apenas o link local, nunca o catálogo."),
		"  " + t.styles.warning.Render("Pressione y para simular a aplicação agora."),
	}
	return lines
}

func (t tutorialModel) renderConfirmApplied(names []string) []string {
	lines := []string{
		"  " + t.styles.install.Render("✓ Simulação concluída! Nenhum arquivo real foi alterado."),
		"",
		formatConfirmationGroup("Instaladas na simulação", "+", names, t.styles.install),
		"  " + t.styles.warning.Render("Conflitos preservados (1)"),
		"    " + t.styles.warning.Render("!") + " legacy-skill: arquivo local (preservado)",
		"",
		"  " + t.styles.muted.Render("Remover exclui apenas o link local, nunca o catálogo."),
	}
	return lines
}

func (t tutorialModel) renderNextStepsBody() []string {
	rows := []struct {
		key  string
		desc string
	}{
		{key: "c", desc: "Escolher ou trocar o catálogo"},
		{key: "a", desc: "Adicionar skills do skills.sh"},
		{key: "skills-manager status", desc: "Conferir vínculos no terminal"},
		{key: "?", desc: "Reabrir este tutorial quando quiser"},
	}
	lines := []string{
		"  " + t.styles.subtitle.Render("Comandos e atalhos essenciais para o dia a dia:"),
		"",
	}
	for _, row := range rows {
		label := fmt.Sprintf("%-21s", row.key)
		lines = append(lines, "  "+t.styles.focused.Render(label)+" "+row.desc)
	}
	lines = append(lines, "", "  "+t.renderNextStepsCallout())
	return lines
}

func (t tutorialModel) renderNextStepsCallout() string {
	if t.mode == tutorialModeFirstRun {
		return t.styles.install.Render("→ Pressione enter para Escolher seu catálogo agora")
	}
	return t.styles.install.Render("→ Pressione enter ou esc para voltar para a lista de skills")
}

func (t tutorialModel) renderFooter() string {
	return "  " + t.styles.muted.Render(t.footerText())
}

func (t tutorialModel) footerText() string {
	if t.step == tutorialStepFilter && t.filterEditing {
		return "digite para filtrar • enter fixar • esc limpar filtro"
	}
	compact := t.width < 76
	switch t.step {
	case tutorialStepWelcome:
		if t.mode == tutorialModeFirstRun {
			return "enter/→ começar • s pular • esc/q sair"
		}
		return "enter/→ começar • esc/q fechar"
	case tutorialStepSelect:
		return t.stepFooter("↑/↓ mover • space marcar • ← voltar • enter/→ avançar", "↑/↓ mover • space marcar • ←/→ passos", compact)
	case tutorialStepFilter:
		return t.stepFooter("/ filtrar • + marcar • - desmarcar • u desfazer • ←/→ passos", "/ filtrar • + - u lote • ←/→ passos", compact)
	case tutorialStepConfirm:
		if t.step4Applied {
			return t.stepFooter("← voltar • enter/→ avançar", "← voltar • enter/→ avançar", compact)
		}
		return t.stepFooter("y simular • ← voltar • enter/→ avançar", "y simular • ←/→ passos", compact)
	default:
		if t.mode == tutorialModeFirstRun {
			return "enter escolher catálogo • ← voltar • s pular • esc/q sair"
		}
		return "enter/esc voltar às skills • ← voltar"
	}
}

func (t tutorialModel) stepFooter(full, compact string, useCompact bool) string {
	base := full
	if useCompact {
		base = compact
	}
	if t.mode == tutorialModeFirstRun {
		if useCompact {
			return base + " • s pular"
		}
		return base + " • s pular • esc sair"
	}
	return base + " • esc fechar"
}

func fitTutorialLines(sections []string, width, height int) string {
	rendered := fitViewWidth(sections, width)
	lines := strings.Split(rendered, "\n")
	maxHeight := maxWidth(height)
	if len(lines) <= maxHeight {
		return rendered
	}
	if maxHeight == 1 {
		return lines[0]
	}
	trimmed := append([]string(nil), lines[:maxHeight-1]...)
	trimmed = append(trimmed, lines[len(lines)-1])
	return strings.Join(trimmed, "\n")
}
