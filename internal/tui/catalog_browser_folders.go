package tui

import "github.com/danielpavone/skills-manager/internal/agentdir"

type DirectoryLister interface {
	Subfolders(dir string) ([]string, error)
	CatalogDirectories(dir string) []agentdir.Directory
}

type directoryLister = DirectoryLister
