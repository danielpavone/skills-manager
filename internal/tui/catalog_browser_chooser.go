package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/danielpavone/skills-manager/internal/app"
	"github.com/danielpavone/skills-manager/internal/config"
)

const firstRunHint = "nenhum catálogo configurado: navegue até a raiz do repositório e pressione s"

type catalogChooserModel struct {
	browser catalogBrowser
	outcome browserOutcome
}

func (m catalogChooserModel) Init() tea.Cmd { return nil }

func (m catalogChooserModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.browser.resize(maxWidth(size.Width), maxWidth(size.Height))
		return m, nil
	}
	browser, cmd, outcome := m.browser.Update(msg)
	m.browser, m.outcome = browser, outcome
	if outcome.kind != outcomeContinue {
		return m, tea.Quit
	}
	return m, cmd
}

func (m catalogChooserModel) View() tea.View {
	view := tea.NewView(m.browser.View())
	view.AltScreen = true
	return view
}

func (ui SelectionUI) ChooseCatalogRoot(ctx context.Context, start string, confirm func(context.Context, string) (config.CatalogConfig, error)) (config.CatalogConfig, error) {
	home := resolveHomeDir(ui.catalogSwitch.homeDir)
	deps := catalogBrowserDeps{ctx: ctx, folders: ui.catalogSwitch.folders, dialog: ui.catalogSwitch.dialog, confirm: confirm, home: home}
	browser := newCatalogBrowser(deps, start, newViewStyles(), 80, 20)
	if browser.status.text == "" {
		browser.setStatus(statusBanner{text: firstRunHint, tone: statusInfo})
	}
	final, err := ui.runProgram(ctx, catalogChooserModel{browser: browser})
	if err != nil {
		return config.CatalogConfig{}, err
	}
	return chosenCatalog(final)
}

func chosenCatalog(final tea.Model) (config.CatalogConfig, error) {
	chooser, ok := final.(catalogChooserModel)
	if !ok {
		return config.CatalogConfig{}, fmt.Errorf("modelo final inválido %T: esperado tui.catalogChooserModel", final)
	}
	if chooser.outcome.kind != outcomeConfirmed {
		return config.CatalogConfig{}, app.ErrSelectionCanceled
	}
	return chooser.outcome.configured, nil
}
