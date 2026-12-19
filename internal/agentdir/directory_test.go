package agentdir

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseAcceptsSupportedAgentDirectories(t *testing.T) {
	for _, value := range []string{".agents", ".claude", ".devin"} {
		directory, err := Parse(value)
		if err != nil || string(directory) != value {
			t.Fatalf("Parse(%q) = %q, %v", value, directory, err)
		}
	}
}

func TestAllListsDirectoriesInDetectionOrder(t *testing.T) {
	got := All()
	want := []Directory{Agents, Claude, Devin}
	if !slices.Equal(got, want) {
		t.Fatalf("All() = %v, want %v", got, want)
	}
}

func TestParseRejectsUnsupportedAgentDirectory(t *testing.T) {
	_, err := Parse(".cursor")
	if err == nil || !strings.Contains(err.Error(), ".cursor") {
		t.Fatalf("Parse() error = %v, want offending directory", err)
	}
}

func TestSkillsPathUsesSelectedDirectory(t *testing.T) {
	root := filepath.Join("project", "root")
	want := filepath.Join(root, ".claude", "skills")
	if got := SkillsPath(root, Claude); got != want {
		t.Fatalf("SkillsPath() = %q, want %q", got, want)
	}
}

func TestFromSkillsPathRecognizesSupportedDirectory(t *testing.T) {
	directory, err := FromSkillsPath(filepath.Join("project", ".devin", "skills") + "/")
	if err != nil || directory != Devin {
		t.Fatalf("FromSkillsPath() = %q, %v, want .devin", directory, err)
	}
	if _, err := FromSkillsPath(filepath.Join("project", ".agents", "other")); err == nil {
		t.Fatal("FromSkillsPath(other) = nil, want error")
	}
}

func TestFormatHelpersProduceExpectedLists(t *testing.T) {
	if got := FormatList(); got != ".agents, .claude ou .devin" {
		t.Fatalf("FormatList() = %q", got)
	}
	if got := FormatPipe(); got != ".agents|.claude|.devin" {
		t.Fatalf("FormatPipe() = %q", got)
	}
	if got := FormatSkillsPaths("<raiz>"); got != "<raiz>/.agents/skills, <raiz>/.claude/skills ou <raiz>/.devin/skills" {
		t.Fatalf("FormatSkillsPaths() = %q", got)
	}
}
