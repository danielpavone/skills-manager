package tui

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/danielpavone/skills-manager/internal/agentdir"
)

type directoryLister interface {
	Subfolders(dir string) ([]string, error)
	CatalogDirectories(dir string) []agentdir.Directory
}

type filesystemFolders struct{}

func (filesystemFolders) Subfolders(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("pasta %q: esperado diretório legível: %w", dir, err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if isFolderEntry(dir, entry) {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

func isFolderEntry(dir string, entry fs.DirEntry) bool {
	if entry.IsDir() {
		return true
	}
	if entry.Type()&fs.ModeSymlink == 0 {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, entry.Name()))
	return err == nil && info.IsDir()
}

func (filesystemFolders) CatalogDirectories(dir string) []agentdir.Directory {
	found := make([]agentdir.Directory, 0, len(agentdir.All()))
	for _, directory := range agentdir.All() {
		info, err := os.Stat(agentdir.SkillsPath(dir, directory))
		if err == nil && info.IsDir() {
			found = append(found, directory)
		}
	}
	return found
}
