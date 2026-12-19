package tui

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"testing"

	"github.com/danielpavone/skills-manager/internal/agentdir"
	"github.com/danielpavone/skills-manager/internal/app"
	"github.com/danielpavone/skills-manager/internal/catalog"
	"github.com/danielpavone/skills-manager/internal/config"
)

func TestChooseCatalogRootSavesFolderPickedInBrowser(t *testing.T) {
	base := t.TempDir()
	writeSkill(t, agentdir.SkillsPath(filepath.Join(base, "repository"), agentdir.Agents), "tdd")
	confirmer := &FakeCatalogConfirmer{}
	steps := []sessionStep{
		{waitFor: "nenhum catálogo configurado", send: "\r"},
		{waitFor: "✓ catálogo em .agents/skills", send: "s"},
	}
	configured, err, rendered := runCatalogChooser(t, base, confirmer, steps)
	if err != nil {
		t.Fatalf("ChooseCatalogRoot() error = %v\nrendered=%q", err, rendered)
	}
	root := filepath.Join(base, "repository")
	if !slices.Equal(confirmer.paths, []string{root}) || configured.CatalogPath != agentdir.SkillsPath(root, agentdir.Agents) {
		t.Fatalf("confirmed = %v, configured = %#v; want %q saved", confirmer.paths, configured, root)
	}
}

func TestChooseCatalogRootReturnsCanceledOnCtrlC(t *testing.T) {
	confirmer := &FakeCatalogConfirmer{}
	steps := []sessionStep{{waitFor: "Escolha o repositório de skills", send: "\x03"}}
	_, err, rendered := runCatalogChooser(t, t.TempDir(), confirmer, steps)
	if !errors.Is(err, app.ErrSelectionCanceled) || len(confirmer.paths) != 0 {
		t.Fatalf("ChooseCatalogRoot() error = %v, confirms = %v; want canceled\nrendered=%q", err, confirmer.paths, rendered)
	}
}

func TestChooseCatalogRootHintFitsEightyColumns(t *testing.T) {
	steps := []sessionStep{{waitFor: "pressione s", send: "\x03"}}
	_, _, rendered := runCatalogChooser(t, t.TempDir(), &FakeCatalogConfirmer{}, steps)
	assertContains(t, rendered, firstRunHint)
}

func TestCatalogChooserEscQuitsAsCanceled(t *testing.T) {
	chooser := catalogChooserModel{browser: newTestBrowser(&FakeFolderDialog{}, &FakeCatalogConfirmer{})}
	final, cmd := chooser.Update(keyPress("esc"))
	if cmd == nil {
		t.Fatal("esc returned no quit command")
	}
	if _, err := chosenCatalog(final); !errors.Is(err, app.ErrSelectionCanceled) {
		t.Fatalf("chosenCatalog() error = %v, want ErrSelectionCanceled", err)
	}
}

func runCatalogChooser(t *testing.T, start string, confirmer *FakeCatalogConfirmer, steps []sessionStep) (config.CatalogConfig, error, string) {
	t.Helper()
	return runScriptedSession(t, steps, func(ctx context.Context, input io.Reader, output io.Writer) (config.CatalogConfig, error) {
		selection := NewSelectionUI(input, output).
			WithCatalogSwitch(nil, &FakeFolderDialog{}).
			WithFolderBrowser(catalog.NewFilesystemFolders(), func() (string, error) { return start, nil }).
			WithWindowSize(80, 24)
		return selection.ChooseCatalogRoot(ctx, start, confirmer.confirm)
	})
}
