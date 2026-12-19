package tui

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/list"
	"github.com/charmbracelet/x/ansi"
	"github.com/danielpavone/skills-manager/internal/agentdir"
	"github.com/danielpavone/skills-manager/internal/termtext"
)

type folderItem struct {
	name     string
	catalogs []agentdir.Directory
}

func (i folderItem) FilterValue() string {
	return i.name
}

type folderDelegate struct {
	singleLineDelegate
	styles viewStyles
}

func (d folderDelegate) Render(writer io.Writer, model list.Model, index int, item list.Item) {
	folder, ok := item.(folderItem)
	if !ok {
		return
	}
	line := formatFolderLine(folder, index == model.Index(), d.styles)
	_, _ = fmt.Fprint(writer, ansi.Truncate(line, maxWidth(model.Width()), "…"))
}

func formatFolderLine(item folderItem, focused bool, styles viewStyles) string {
	prefix, name := "  ", termtext.SingleLine(item.name)+"/"
	if focused {
		prefix, name = styles.focused.Render("> "), styles.focused.Render(name)
	}
	if len(item.catalogs) == 0 {
		return prefix + name
	}
	badge := "[catálogo " + joinDirectories(item.catalogs, "") + "]"
	return prefix + name + " " + styles.install.Render(badge)
}

func joinDirectories(directories []agentdir.Directory, suffix string) string {
	labels := make([]string, 0, len(directories))
	for _, directory := range directories {
		labels = append(labels, string(directory)+suffix)
	}
	return strings.Join(labels, ", ")
}

func (b catalogBrowser) View() string {
	search := "  " + b.styles.muted.Render("pressione / para pesquisar")
	if b.entries.FilterState() != list.Unfiltered {
		search = "  " + b.entries.FilterInput.View()
	}
	title := "  " + b.styles.title.Render(b.headline())
	status := renderStatusBanner(b.status, b.styles)
	if b.height < 12 {
		return fitViewWidth(compactListLines(title+"\n"+b.location(), search, b.body(), status, b.help()), b.width)
	}
	return fitViewWidth(fullListLines(title, b.location(), search, b.body(), status, b.help()), b.width)
}

func (b catalogBrowser) headline() string {
	switch b.state {
	case browserAwaitingDialog:
		return "aguardando a janela do sistema… (esc cancela)"
	case browserSaving:
		return "salvando o catálogo…"
	default:
		return "Escolha o repositório de skills"
	}
}

func (b catalogBrowser) location() string {
	marker := ""
	if len(b.dirCatalogs) > 0 {
		marker = "  ✓ catálogo em " + joinDirectories(b.dirCatalogs, "/skills")
	}
	path := fitPathLeft(termtext.SingleLine(abbreviateHome(b.dir, b.deps.home)), b.width-2-ansi.StringWidth(marker))
	line := "  " + b.styles.subtitle.Render(path)
	if marker == "" {
		return line
	}
	return line + b.styles.install.Render(marker)
}

func abbreviateHome(path, home string) string {
	if home == "" || home == string(filepath.Separator) {
		return path
	}
	if path == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
		return "~" + string(filepath.Separator) + rest
	}
	return path
}

func fitPathLeft(path string, width int) string {
	overflow := ansi.StringWidth(path) - max(width, 1)
	if overflow <= 0 {
		return path
	}
	return ansi.TruncateLeft(path, overflow+1, "…")
}

func (b catalogBrowser) body() string {
	if len(b.entries.Items()) == 0 {
		return "  " + b.styles.muted.Render("nenhuma subpasta")
	}
	return b.entries.View()
}

func (b catalogBrowser) help() string {
	navigation := "↑/↓ mover • enter/→ abrir • ←/backspace subir • / pesquisar"
	actions := "s usar esta pasta • . ocultas • ~ início"
	if b.dialogAvailable() {
		actions += " • o janela do sistema"
	}
	actions += " • esc cancelar"
	return "  " + b.styles.muted.Render(navigation) + "\n  " + b.styles.muted.Render(actions)
}
