package tui

import (
	"context"
	"fmt"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"github.com/danielpavone/skills-manager/internal/agentdir"
	"github.com/danielpavone/skills-manager/internal/config"
	"github.com/danielpavone/skills-manager/internal/folderdialog"
)

const phaseCatalogSwitch phase = "catalog_switch"

type CatalogSwitcher interface {
	Show(ctx context.Context) (config.CatalogConfig, error)
	SetDetected(ctx context.Context, root string, preferred agentdir.Directory) (config.CatalogConfig, error)
}

type catalogSwitchOptions struct {
	switcher CatalogSwitcher
	dialog   folderdialog.Dialog
	folders  directoryLister
	homeDir  func() (string, error)
}

type catalogSwitchState struct {
	options catalogSwitchOptions
	home    string
	active  config.CatalogConfig
	browser catalogBrowser
}

func (ui SelectionUI) WithCatalogSwitch(switcher CatalogSwitcher, dialog folderdialog.Dialog) SelectionUI {
	ui.catalogSwitch.switcher = switcher
	ui.catalogSwitch.dialog = dialog
	return ui
}

func (ui SelectionUI) WithFolderBrowser(folders DirectoryLister, homeDir func() (string, error)) SelectionUI {
	ui.catalogSwitch.folders = folders
	ui.catalogSwitch.homeDir = homeDir
	return ui
}

func (ui SelectionUI) startCatalogSwitch(ctx context.Context) catalogSwitchState {
	options := ui.catalogSwitch
	if options.switcher == nil || options.folders == nil {
		return catalogSwitchState{}
	}
	active, _ := options.switcher.Show(ctx)
	home := resolveHomeDir(options.homeDir)
	return catalogSwitchState{options: options, home: home, active: active}
}

func resolveHomeDir(homeDir func() (string, error)) string {
	if homeDir == nil {
		return ""
	}
	home, _ := homeDir()
	return home
}

func (m Model) hasCatalogSwitch() bool {
	return m.catalogSwitch.options.switcher != nil && m.assessmentReloader != nil
}

func (m Model) openCatalogSwitch() (tea.Model, tea.Cmd) {
	if !m.hasCatalogSwitch() {
		m.setListStatus(statusBanner{text: "troca de catálogo indisponível nesta sessão", tone: statusWarning})
		return m, nil
	}
	m.clearListStatus()
	start := m.catalogSwitch.browserStart()
	m.catalogSwitch.browser = newCatalogBrowser(m.catalogBrowserDeps(), start, m.styles, m.width, m.height)
	m.phase = phaseCatalogSwitch
	return m, nil
}

func (m Model) catalogBrowserDeps() catalogBrowserDeps {
	options := m.catalogSwitch.options
	target := m.catalogSwitch.active.EffectiveTargetDirectory()
	confirm := func(ctx context.Context, root string) (config.CatalogConfig, error) {
		return options.switcher.SetDetected(ctx, root, target)
	}
	return catalogBrowserDeps{ctx: m.effectiveContext(), folders: options.folders, dialog: options.dialog, confirm: confirm, home: m.catalogSwitch.home}
}

func (s catalogSwitchState) browserStart() string {
	catalogPath := s.active.CatalogPath
	if catalogPath == "" {
		return s.home
	}
	if root := catalogRoot(catalogPath); root != catalogPath {
		return root
	}
	return filepath.Dir(catalogPath)
}

func catalogRoot(catalogPath string) string {
	if _, err := agentdir.FromSkillsPath(catalogPath); err != nil {
		return catalogPath
	}
	return filepath.Dir(filepath.Dir(catalogPath))
}

func (s catalogSwitchState) subtitleSuffix() string {
	if s.active.CatalogPath == "" {
		return ""
	}
	return " • catálogo: " + abbreviateHome(catalogRoot(s.active.CatalogPath), s.home)
}

func (m Model) handleCatalogSwitchMsg(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	if m.phase != phaseCatalogSwitch {
		return m, nil, false
	}
	browser, cmd, outcome := m.catalogSwitch.browser.Update(msg)
	m.catalogSwitch.browser = browser
	switch outcome.kind {
	case outcomeConfirmed:
		updated, finishCmd := m.finishCatalogSwitch(outcome.configured)
		return updated, finishCmd, true
	case outcomeCanceled:
		m.phase = phaseList
		return m, nil, true
	case outcomeQuit:
		m.phase = phaseCanceled
		return m, tea.Quit, true
	default:
		return m, cmd, true
	}
}

func (m Model) finishCatalogSwitch(configured config.CatalogConfig) (tea.Model, tea.Cmd) {
	m.phase = phaseList
	m.userChoices = make(map[string]bool)
	assessments, reloadErr := m.assessmentReloader.Reload(m.effectiveContext())
	if reloadErr == nil {
		m.catalogSwitch.active = configured
	} else {
		assessments = m.assessments
	}
	m.rebuildAssessments(assessments)
	m.setListStatus(catalogSwitchStatus(configured, m.catalogSwitch.home, reloadErr))
	return m, nil
}

func catalogSwitchStatus(configured config.CatalogConfig, home string, reloadErr error) statusBanner {
	if reloadErr != nil {
		return statusBanner{text: reloadErr.Error(), tone: statusError}
	}
	catalogPath := abbreviateHome(configured.CatalogPath, home)
	text := fmt.Sprintf("catálogo: %s • destino: %s", catalogPath, agentdir.RelativeSkillsPath(configured.EffectiveTargetDirectory()))
	return statusBanner{text: text, tone: statusInfo}
}

func (m *Model) resizeCatalogSwitch() {
	if m.phase != phaseCatalogSwitch {
		return
	}
	m.catalogSwitch.browser.resize(m.width, m.height)
}
