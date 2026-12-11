package tui

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/danielpavone/skills-manager/internal/agentdir"
	"github.com/danielpavone/skills-manager/internal/config"
	"github.com/danielpavone/skills-manager/internal/folderdialog"
)

type browserState uint8

const (
	browserBrowsing browserState = iota
	browserAwaitingDialog
	browserSaving
)

type outcomeKind uint8

const (
	outcomeContinue outcomeKind = iota
	outcomeConfirmed
	outcomeCanceled
	outcomeQuit
)

type browserOutcome struct {
	kind       outcomeKind
	configured config.CatalogConfig
}

type catalogConfirmFunc func(ctx context.Context, path string) (config.CatalogConfig, error)

type catalogBrowserDeps struct {
	ctx     context.Context
	folders directoryLister
	dialog  folderdialog.Dialog
	confirm catalogConfirmFunc
	home    string
}

type catalogBrowser struct {
	deps        catalogBrowserDeps
	dir         string
	dirCatalogs []agentdir.Directory
	showHidden  bool
	entries     list.Model
	state       browserState
	status      statusBanner
	cancel      context.CancelFunc
	requestID   int
	styles      viewStyles
	width       int
	height      int
}

type browserDialogMsg struct {
	requestID int
	path      string
	chosen    bool
	err       error
}

type browserSavedMsg struct {
	requestID  int
	configured config.CatalogConfig
	err        error
}

func newCatalogBrowser(deps catalogBrowserDeps, start string, styles viewStyles, width, height int) catalogBrowser {
	browser := catalogBrowser{deps: deps, dir: filepath.Clean(start), styles: styles, width: width, height: height}
	browser.entries = newSearchableList("pastas", nil, folderDelegate{styles: styles})
	browser.navigate(browser.dir, "")
	return browser
}

func (b catalogBrowser) Update(msg tea.Msg) (catalogBrowser, tea.Cmd, browserOutcome) {
	switch msg := msg.(type) {
	case browserDialogMsg:
		return b.finishDialog(msg)
	case browserSavedMsg:
		return b.finishSave(msg)
	case tea.KeyPressMsg:
		return b.updateKey(msg)
	default:
		return b.updateEntries(msg)
	}
}

func (b catalogBrowser) updateKey(key tea.KeyPressMsg) (catalogBrowser, tea.Cmd, browserOutcome) {
	if isKey(key, "ctrl+c") {
		b.stopDialog()
		return b, nil, browserOutcome{kind: outcomeQuit}
	}
	if b.state == browserAwaitingDialog && isKey(key, "esc") {
		b.stopDialog()
		b.state = browserBrowsing
		return b, nil, browserOutcome{}
	}
	if b.state != browserBrowsing {
		return b, nil, browserOutcome{}
	}
	if b.entries.FilterState() == list.Filtering {
		return b.updateEntries(key)
	}
	return b.updateBrowsingKey(key)
}

func (b catalogBrowser) updateBrowsingKey(key tea.KeyPressMsg) (catalogBrowser, tea.Cmd, browserOutcome) {
	switch {
	case isKey(key, "esc"):
		return b.escape(key)
	case isKey(key, "enter", "right", "l"):
		b.enterHighlighted()
	case isKey(key, "left", "h", "backspace"):
		b.goUp()
	case isKey(key, "s"):
		return b.startSave(b.dir)
	case isKey(key, "."):
		b.showHidden = !b.showHidden
		b.navigate(b.dir, b.highlightedName())
	case isKey(key, "~"):
		b.navigate(b.deps.home, "")
	case isKey(key, "o") && b.dialogAvailable():
		return b.openDialog()
	default:
		return b.updateEntries(key)
	}
	return b, nil, browserOutcome{}
}

func (b catalogBrowser) escape(key tea.KeyPressMsg) (catalogBrowser, tea.Cmd, browserOutcome) {
	if b.entries.FilterState() == list.FilterApplied {
		return b.updateEntries(key)
	}
	return b, nil, browserOutcome{kind: outcomeCanceled}
}

func (b catalogBrowser) updateEntries(msg tea.Msg) (catalogBrowser, tea.Cmd, browserOutcome) {
	updated, cmd := b.entries.Update(msg)
	b.entries = updated
	return b, cmd, browserOutcome{}
}

func (b *catalogBrowser) enterHighlighted() {
	name := b.highlightedName()
	if name == "" {
		return
	}
	b.navigate(filepath.Join(b.dir, name), "")
}

func (b *catalogBrowser) goUp() {
	parent := filepath.Dir(b.dir)
	if parent == b.dir {
		return
	}
	b.navigate(parent, filepath.Base(b.dir))
}

func (b catalogBrowser) highlightedName() string {
	item, ok := b.entries.SelectedItem().(folderItem)
	if !ok {
		return ""
	}
	return item.name
}

func (b *catalogBrowser) navigate(dir, focus string) {
	names, err := b.deps.folders.Subfolders(dir)
	if err != nil {
		b.setStatus(statusBanner{text: err.Error(), tone: statusError})
		return
	}
	visible := visibleFolders(names, b.showHidden)
	b.dir = dir
	b.dirCatalogs = b.deps.folders.CatalogDirectories(dir)
	b.entries = newSearchableList("pastas", b.folderItems(visible), folderDelegate{styles: b.styles})
	b.entries.Select(max(0, slices.Index(visible, focus)))
	b.setStatus(statusBanner{})
}

func (b catalogBrowser) folderItems(names []string) []list.Item {
	items := make([]list.Item, 0, len(names))
	for _, name := range names {
		catalogs := b.deps.folders.CatalogDirectories(filepath.Join(b.dir, name))
		items = append(items, folderItem{name: name, catalogs: catalogs})
	}
	return items
}

func visibleFolders(names []string, showHidden bool) []string {
	visible := slices.DeleteFunc(slices.Clone(names), func(name string) bool {
		return !showHidden && strings.HasPrefix(name, ".")
	})
	slices.SortStableFunc(visible, func(left, right string) int {
		return strings.Compare(strings.ToLower(left), strings.ToLower(right))
	})
	return visible
}

func (b catalogBrowser) dialogAvailable() bool {
	return b.deps.dialog != nil && b.deps.dialog.Available()
}

func (b catalogBrowser) openDialog() (catalogBrowser, tea.Cmd, browserOutcome) {
	ctx, cancel := context.WithCancel(b.deps.ctx)
	b.requestID++
	b.cancel = cancel
	b.state = browserAwaitingDialog
	b.setStatus(statusBanner{})
	return b, chooseFolderCmd(ctx, b.deps.dialog, b.requestID, b.dir), browserOutcome{}
}

func chooseFolderCmd(ctx context.Context, dialog folderdialog.Dialog, requestID int, start string) tea.Cmd {
	return func() tea.Msg {
		path, chosen, err := dialog.Choose(ctx, start)
		return browserDialogMsg{requestID: requestID, path: path, chosen: chosen, err: err}
	}
}

func (b *catalogBrowser) stopDialog() {
	if b.cancel == nil {
		return
	}
	b.cancel()
	b.cancel = nil
}

func (b catalogBrowser) finishDialog(msg browserDialogMsg) (catalogBrowser, tea.Cmd, browserOutcome) {
	if b.state != browserAwaitingDialog || msg.requestID != b.requestID {
		return b, nil, browserOutcome{}
	}
	b.stopDialog()
	b.state = browserBrowsing
	if msg.err != nil {
		b.setStatus(statusBanner{text: msg.err.Error(), tone: statusError})
		return b, nil, browserOutcome{}
	}
	if !msg.chosen {
		return b, nil, browserOutcome{}
	}
	b.navigate(msg.path, "")
	return b.startSave(msg.path)
}

func (b catalogBrowser) startSave(path string) (catalogBrowser, tea.Cmd, browserOutcome) {
	b.requestID++
	b.state = browserSaving
	b.setStatus(statusBanner{})
	return b, confirmCatalogCmd(b.deps.ctx, b.deps.confirm, b.requestID, path), browserOutcome{}
}

func confirmCatalogCmd(ctx context.Context, confirm catalogConfirmFunc, requestID int, path string) tea.Cmd {
	return func() tea.Msg {
		configured, err := confirm(ctx, path)
		return browserSavedMsg{requestID: requestID, configured: configured, err: err}
	}
}

func (b catalogBrowser) finishSave(msg browserSavedMsg) (catalogBrowser, tea.Cmd, browserOutcome) {
	if b.state != browserSaving || msg.requestID != b.requestID {
		return b, nil, browserOutcome{}
	}
	b.state = browserBrowsing
	if msg.err != nil {
		b.setStatus(statusBanner{text: msg.err.Error(), tone: statusError})
		return b, nil, browserOutcome{}
	}
	return b, nil, browserOutcome{kind: outcomeConfirmed, configured: msg.configured}
}

func (b *catalogBrowser) setStatus(banner statusBanner) {
	b.status = banner
	b.resize(b.width, b.height)
}

func (b *catalogBrowser) resize(width, height int) {
	b.width, b.height = width, height
	b.entries.SetSize(width, browserListHeight(height, b.status.text != ""))
}

func browserListHeight(height int, hasStatus bool) int {
	reservedRows := 10
	if height < 12 {
		reservedRows = 6
	}
	if hasStatus {
		reservedRows++
	}
	return maxWidth(height - reservedRows)
}
