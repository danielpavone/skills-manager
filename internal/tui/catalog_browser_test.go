package tui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/danielpavone/skills-manager/internal/agentdir"
	"github.com/danielpavone/skills-manager/internal/config"
)

type FakeFolderLister struct {
	children map[string][]string
	catalogs map[string][]agentdir.Directory
}

func (f FakeFolderLister) Subfolders(dir string) ([]string, error) {
	names, ok := f.children[dir]
	if !ok {
		return nil, fmt.Errorf("pasta %q: esperado diretório legível", dir)
	}
	return slices.Clone(names), nil
}

func (f FakeFolderLister) CatalogDirectories(dir string) []agentdir.Directory {
	return f.catalogs[dir]
}

type FakeFolderDialog struct {
	available bool
	path      string
	chosen    bool
	err       error
	starts    []string
	ctx       context.Context
}

func (f *FakeFolderDialog) Available() bool {
	return f.available
}

func (f *FakeFolderDialog) Choose(ctx context.Context, start string) (string, bool, error) {
	f.ctx = ctx
	f.starts = append(f.starts, start)
	return f.path, f.chosen, f.err
}

type FakeCatalogConfirmer struct {
	paths []string
	err   error
}

func (f *FakeCatalogConfirmer) confirm(_ context.Context, path string) (config.CatalogConfig, error) {
	f.paths = append(f.paths, path)
	if f.err != nil {
		return config.CatalogConfig{}, f.err
	}
	catalogPath := agentdir.SkillsPath(path, agentdir.Agents)
	return config.CatalogConfig{SchemaVersion: config.CurrentSchemaVersion, CatalogPath: catalogPath, TargetDirectory: agentdir.Agents}, nil
}

func testFolderTree() FakeFolderLister {
	return FakeFolderLister{
		children: map[string][]string{
			"/repos":       {"beta", ".hidden", "Alpha", "locked"},
			"/repos/Alpha": {},
			"/repos/beta":  {"nested"},
			"/home/alice":  {"repos"},
		},
		catalogs: map[string][]agentdir.Directory{"/repos/Alpha": {agentdir.Claude, agentdir.Devin}},
	}
}

func newTestBrowser(dialog *FakeFolderDialog, confirmer *FakeCatalogConfirmer) catalogBrowser {
	deps := catalogBrowserDeps{ctx: context.Background(), folders: testFolderTree(), dialog: dialog, confirm: confirmer.confirm, home: "/home/alice"}
	return newCatalogBrowser(deps, "/repos", newViewStyles(), 80, 24)
}

func pressBrowserKeys(t *testing.T, browser catalogBrowser, keys ...string) catalogBrowser {
	t.Helper()
	for _, key := range keys {
		var outcome browserOutcome
		browser, _, outcome = browser.Update(keyPress(key))
		if outcome.kind != outcomeContinue {
			t.Fatalf("key %q outcome = %v, want continue", key, outcome.kind)
		}
	}
	return browser
}

func runBrowserCmd(t *testing.T, browser catalogBrowser, cmd tea.Cmd) (catalogBrowser, tea.Cmd, browserOutcome) {
	t.Helper()
	if cmd == nil {
		t.Fatal("browser command = nil, want asynchronous step")
	}
	return browser.Update(cmd())
}

func browserView(browser catalogBrowser) string {
	return ansi.Strip(browser.View())
}

func TestBrowserEntersHighlightedFolderAndReturnsToParent(t *testing.T) {
	for _, keys := range [][2]string{{"enter", "left"}, {"right", "h"}, {"l", "backspace"}} {
		browser := pressBrowserKeys(t, newTestBrowser(&FakeFolderDialog{}, &FakeCatalogConfirmer{}), "j", keys[0])
		if browser.dir != "/repos/beta" {
			t.Fatalf("dir after %q = %q, want /repos/beta", keys[0], browser.dir)
		}
		assertContains(t, browserView(browser), "nested/")
		browser = pressBrowserKeys(t, browser, keys[1], "enter")
		if browser.dir != "/repos/beta" {
			t.Fatalf("dir after %q and enter = %q, want parent with beta still highlighted", keys[1], browser.dir)
		}
	}
}

func TestBrowserStaysAtFilesystemRoot(t *testing.T) {
	deps := catalogBrowserDeps{ctx: context.Background(), folders: FakeFolderLister{children: map[string][]string{"/": {"repos"}}}, confirm: (&FakeCatalogConfirmer{}).confirm}
	browser := pressBrowserKeys(t, newCatalogBrowser(deps, "/", newViewStyles(), 80, 24), "left")
	if browser.dir != "/" || browser.status.text != "" {
		t.Fatalf("dir = %q, status = %q; want to stay at / without error", browser.dir, browser.status.text)
	}
}

func TestBrowserSortsFoldersAndShowsCatalogMarkers(t *testing.T) {
	view := browserView(newTestBrowser(&FakeFolderDialog{}, &FakeCatalogConfirmer{}))
	alpha, beta, locked := strings.Index(view, "> Alpha/ [catálogo .claude, .devin]"), strings.Index(view, "  beta/"), strings.Index(view, "  locked/")
	if alpha < 0 || beta < alpha || locked < beta {
		t.Fatalf("view does not list Alpha (marked), beta, locked in order:\n%s", view)
	}
	if strings.Contains(view, ".hidden") {
		t.Fatalf("view lists hidden folder by default:\n%s", view)
	}
	browser := pressBrowserKeys(t, newTestBrowser(&FakeFolderDialog{}, &FakeCatalogConfirmer{}), "enter")
	assertContains(t, browserView(browser), "/repos/Alpha  ✓ catálogo em .claude/skills, .devin/skills")
}

func TestBrowserTogglesHiddenFoldersAndGoesHome(t *testing.T) {
	browser := pressBrowserKeys(t, newTestBrowser(&FakeFolderDialog{}, &FakeCatalogConfirmer{}), ".")
	assertContains(t, browserView(browser), ".hidden/")
	browser = pressBrowserKeys(t, browser, ".")
	if strings.Contains(browserView(browser), ".hidden/") {
		t.Fatal("hidden folder still listed after toggling it off")
	}
	browser = pressBrowserKeys(t, browser, "~")
	if browser.dir != "/home/alice" {
		t.Fatalf("dir after ~ = %q, want /home/alice", browser.dir)
	}
}

func TestBrowserKeepsFolderWhenListingFails(t *testing.T) {
	browser := pressBrowserKeys(t, newTestBrowser(&FakeFolderDialog{}, &FakeCatalogConfirmer{}), "G", "enter")
	if browser.dir != "/repos" {
		t.Fatalf("dir = %q, want to stay in /repos when /repos/locked fails", browser.dir)
	}
	assertContains(t, browserView(browser), `erro: pasta "/repos/locked"`)
}

func TestBrowserSConfirmsDisplayedFolder(t *testing.T) {
	confirmer := &FakeCatalogConfirmer{}
	browser := pressBrowserKeys(t, newTestBrowser(&FakeFolderDialog{}, confirmer), "j", "enter")
	browser, cmd, _ := browser.Update(keyPress("s"))
	assertContains(t, browserView(browser), "salvando o catálogo…")
	_, _, outcome := runBrowserCmd(t, browser, cmd)
	if outcome.kind != outcomeConfirmed || !slices.Equal(confirmer.paths, []string{"/repos/beta"}) {
		t.Fatalf("outcome = %#v, confirmed paths = %v; want /repos/beta confirmed", outcome, confirmer.paths)
	}
	if outcome.configured.CatalogPath != filepath.Join("/repos/beta", ".agents", "skills") {
		t.Fatalf("configured = %#v, want catalog from confirm", outcome.configured)
	}
}

func TestBrowserConfirmErrorKeepsBrowserOpenForAnotherFolder(t *testing.T) {
	confirmer := &FakeCatalogConfirmer{err: errors.New(`catalog_invalid "/repos/.agents/skills": esperado diretório de catálogo existente`)}
	browser, cmd, _ := newTestBrowser(&FakeFolderDialog{}, confirmer).Update(keyPress("s"))
	browser, _, outcome := runBrowserCmd(t, browser, cmd)
	if outcome.kind != outcomeContinue {
		t.Fatalf("outcome = %v, want browser kept open", outcome.kind)
	}
	assertContains(t, browserView(browser), `erro: catalog_invalid "/repos/.agents/skills"`)
	confirmer.err = nil
	browser = pressBrowserKeys(t, browser, "enter")
	browser, cmd, _ = browser.Update(keyPress("s"))
	if _, _, outcome = runBrowserCmd(t, browser, cmd); outcome.kind != outcomeConfirmed {
		t.Fatalf("second confirm outcome = %v, want confirmed", outcome.kind)
	}
}

func TestBrowserEscClearsAppliedFilterBeforeCanceling(t *testing.T) {
	browser := pressBrowserKeys(t, newTestBrowser(&FakeFolderDialog{}, &FakeCatalogConfirmer{}), "/")
	browser, cmd, _ := browser.Update(keyPress("bet"))
	browser, _, _ = browser.Update(searchMatches(t, cmd))
	browser = pressBrowserKeys(t, browser, "enter")
	if browser.entries.FilterState() != list.FilterApplied || len(browser.entries.VisibleItems()) != 1 {
		t.Fatalf("filter state = %v, visible = %d; want one applied match", browser.entries.FilterState(), len(browser.entries.VisibleItems()))
	}
	browser = pressBrowserKeys(t, browser, "esc")
	if browser.entries.FilterState() != list.Unfiltered {
		t.Fatalf("filter state after esc = %v, want unfiltered", browser.entries.FilterState())
	}
	if _, _, outcome := browser.Update(keyPress("esc")); outcome.kind != outcomeCanceled {
		t.Fatalf("outcome after second esc = %v, want canceled", outcome.kind)
	}
}

func TestBrowserTypesActionKeysIntoSearch(t *testing.T) {
	confirmer := &FakeCatalogConfirmer{}
	browser := pressBrowserKeys(t, newTestBrowser(&FakeFolderDialog{available: true}, confirmer), "/")
	browser = typeBrowserText(t, browser, "so.~lh")
	if got := browser.entries.FilterInput.Value(); got != "so.~lh" || browser.dir != "/repos" || len(confirmer.paths) != 0 {
		t.Fatalf("filter = %q, dir = %q, confirms = %v; want keys typed into search", got, browser.dir, confirmer.paths)
	}
}

func typeBrowserText(t *testing.T, browser catalogBrowser, value string) catalogBrowser {
	t.Helper()
	for _, r := range value {
		browser, _, _ = browser.Update(tea.KeyPressMsg(tea.Key{Code: r, Text: string(r)}))
	}
	return browser
}

func TestBrowserHidesNativeDialogWhenUnavailable(t *testing.T) {
	dialog := &FakeFolderDialog{}
	browser, cmd, _ := newTestBrowser(dialog, &FakeCatalogConfirmer{}).Update(keyPress("o"))
	if cmd != nil || browser.state != browserBrowsing || len(dialog.starts) != 0 {
		t.Fatalf("cmd = %v, state = %v, dialog starts = %v; want o ignored", cmd, browser.state, dialog.starts)
	}
	if strings.Contains(browserView(browser), "o janela do sistema") {
		t.Fatal("help shows o shortcut without an available dialog")
	}
}

func TestBrowserConfirmsFolderChosenInNativeDialog(t *testing.T) {
	dialog := &FakeFolderDialog{available: true, path: "/repos/beta", chosen: true}
	confirmer := &FakeCatalogConfirmer{}
	browser := newTestBrowser(dialog, confirmer)
	assertContains(t, browserView(browser), "o janela do sistema")
	browser, cmd, _ := browser.Update(keyPress("o"))
	assertContains(t, browserView(browser), "aguardando a janela do sistema…")
	browser, cmd, _ = runBrowserCmd(t, browser, cmd)
	_, _, outcome := runBrowserCmd(t, browser, cmd)
	if outcome.kind != outcomeConfirmed || !slices.Equal(dialog.starts, []string{"/repos"}) || !slices.Equal(confirmer.paths, []string{"/repos/beta"}) {
		t.Fatalf("outcome = %v, dialog starts = %v, confirms = %v; want chosen folder confirmed", outcome.kind, dialog.starts, confirmer.paths)
	}
}

func TestBrowserReturnsToBrowsingWhenNativeDialogIsCanceledOrFails(t *testing.T) {
	for _, dialog := range []*FakeFolderDialog{{available: true}, {available: true, err: errors.New("osascript falhou")}} {
		confirmer := &FakeCatalogConfirmer{}
		browser, cmd, _ := newTestBrowser(dialog, confirmer).Update(keyPress("o"))
		browser, _, outcome := runBrowserCmd(t, browser, cmd)
		if outcome.kind != outcomeContinue || browser.state != browserBrowsing || len(confirmer.paths) != 0 {
			t.Fatalf("outcome = %v, state = %v, confirms = %v; want browsing without confirm", outcome.kind, browser.state, confirmer.paths)
		}
		if dialog.err != nil {
			assertContains(t, browserView(browser), "erro: osascript falhou")
		}
	}
}

func TestBrowserEscCancelsPendingDialogAndIgnoresLateChoice(t *testing.T) {
	dialog := &FakeFolderDialog{available: true, path: "/repos/beta", chosen: true}
	confirmer := &FakeCatalogConfirmer{}
	browser, cmd, _ := newTestBrowser(dialog, confirmer).Update(keyPress("o"))
	browser = pressBrowserKeys(t, browser, "esc")
	assertContains(t, browserView(browser), "Escolha o repositório de skills")
	browser, lateCmd, outcome := runBrowserCmd(t, browser, cmd)
	if !errors.Is(dialog.ctx.Err(), context.Canceled) {
		t.Fatalf("dialog context error = %v, want canceled by esc", dialog.ctx.Err())
	}
	if lateCmd != nil || outcome.kind != outcomeContinue || browser.state != browserBrowsing || len(confirmer.paths) != 0 {
		t.Fatalf("late choice: cmd = %v, outcome = %v, state = %v, confirms = %v; want ignored", lateCmd, outcome.kind, browser.state, confirmer.paths)
	}
}

func TestBrowserCtrlCQuitsAndCancelsPendingDialog(t *testing.T) {
	dialog := &FakeFolderDialog{available: true}
	browser, cmd, _ := newTestBrowser(dialog, &FakeCatalogConfirmer{}).Update(keyPress("o"))
	_, _, outcome := browser.Update(keyPress("ctrl+c"))
	cmd()
	if outcome.kind != outcomeQuit || !errors.Is(dialog.ctx.Err(), context.Canceled) {
		t.Fatalf("outcome = %v, dialog ctx = %v; want quit with canceled dialog", outcome.kind, dialog.ctx.Err())
	}
}

func TestBrowserFitsSmallTerminal(t *testing.T) {
	browser := newTestBrowser(&FakeFolderDialog{available: true}, &FakeCatalogConfirmer{})
	browser.resize(40, 10)
	view := browserView(browser)
	assertLinesFitWidth(t, view, 40)
	if lines := strings.Count(view, "\n") + 1; lines > 10 {
		t.Fatalf("view has %d lines, want at most 10:\n%s", lines, view)
	}
	assertContains(t, view, "/repos")
}

func TestAbbreviateHomeReplacesOnlyTheHomePrefix(t *testing.T) {
	cases := map[string]string{
		"/home/alice":              "~",
		"/home/alice/repos/skills": "~/repos/skills",
		"/home/alice2/repos":       "/home/alice2/repos",
		"/srv/skills":              "/srv/skills",
	}
	for path, want := range cases {
		if got := abbreviateHome(path, "/home/alice"); got != want {
			t.Fatalf("abbreviateHome(%q) = %q, want %q", path, got, want)
		}
	}
	if got := abbreviateHome("/srv/skills", ""); got != "/srv/skills" {
		t.Fatalf("abbreviateHome without home = %q, want path unchanged", got)
	}
}

func TestBrowserKeepsCatalogMarkerVisibleForLongPaths(t *testing.T) {
	long := "/repos/" + strings.Repeat("deep-folder/", 8) + "skills"
	tree := FakeFolderLister{children: map[string][]string{long: {}}, catalogs: map[string][]agentdir.Directory{long: {agentdir.Agents}}}
	deps := catalogBrowserDeps{ctx: context.Background(), folders: tree, confirm: (&FakeCatalogConfirmer{}).confirm, home: "/home/alice"}
	view := browserView(newCatalogBrowser(deps, long, newViewStyles(), 60, 20))
	assertLinesFitWidth(t, view, 60)
	assertContains(t, view, "…")
	assertContains(t, view, "deep-folder/skills  ✓ catálogo em .agents/skills")
}

func TestBrowserShowsHomeAsTilde(t *testing.T) {
	browser := pressBrowserKeys(t, newTestBrowser(&FakeFolderDialog{}, &FakeCatalogConfirmer{}), "~")
	assertContains(t, browserView(browser), "\n  ~\n")
}
