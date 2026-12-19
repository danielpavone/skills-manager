package catalog

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/danielpavone/skills-manager/internal/agentdir"
)

func TestFilesystemFoldersListsDirectoriesAndLinkedDirectories(t *testing.T) {
	root := t.TempDir()
	mustMkdirFolder(t, filepath.Join(root, "repository"))
	mustMkdirFolder(t, filepath.Join(root, ".hidden"))
	if err := os.WriteFile(filepath.Join(root, "notes.txt"), []byte("x"), 0600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := os.Symlink(filepath.Join(root, "repository"), filepath.Join(root, "linked")); err != nil {
		t.Fatalf("Symlink() error = %v", err)
	}
	names, err := NewFilesystemFolders().Subfolders(root)
	if err != nil || !slices.Equal(names, []string{".hidden", "linked", "repository"}) {
		t.Fatalf("Subfolders() = %v, %v; want folders and linked folders only", names, err)
	}
}

func TestFilesystemFoldersReportsUnreadableFolder(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err := NewFilesystemFolders().Subfolders(missing); err == nil {
		t.Fatalf("Subfolders(%q) error = nil, want error", missing)
	}
}

func TestFilesystemFoldersDetectsCatalogDirectories(t *testing.T) {
	root := t.TempDir()
	mustMkdirFolder(t, agentdir.SkillsPath(root, agentdir.Claude))
	mustMkdirFolder(t, agentdir.SkillsPath(root, agentdir.Devin))
	mustMkdirFolder(t, filepath.Join(root, ".agents"))
	got := NewFilesystemFolders().CatalogDirectories(root)
	if !slices.Equal(got, []agentdir.Directory{agentdir.Claude, agentdir.Devin}) {
		t.Fatalf("CatalogDirectories() = %v, want .claude and .devin", got)
	}
}

func mustMkdirFolder(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", path, err)
	}
}
