package skillssh

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type FakeSourceListCommand struct {
	stdout      io.Writer
	stderr      io.Writer
	output      string
	diagnostics string
	err         error
}

func (*FakeSourceListCommand) SetStdin(io.Reader)      { panic("unexpected stdin for capture") }
func (f *FakeSourceListCommand) SetStdout(w io.Writer) { f.stdout = w }
func (f *FakeSourceListCommand) SetStderr(w io.Writer) { f.stderr = w }

func (f *FakeSourceListCommand) Run() error {
	_, _ = io.WriteString(f.stdout, f.output)
	_, _ = io.WriteString(f.stderr, f.diagnostics)
	return f.err
}

type FakeSkillsExitCode int

func (FakeSkillsExitCode) Error() string   { return "skills command exited" }
func (e FakeSkillsExitCode) ExitCode() int { return int(e) }

func TestReadSourceSkillsParsesPublishedOutput(t *testing.T) {
	command := &FakeSourceListCommand{output: readListFixture(t, "skills-1.10.1-list.stdout")}
	want := []SourceSkill{{Name: "alpha", CatalogName: "alpha", Description: "A local skill."}, {Name: "charlie", CatalogName: "charlie", Description: "A second skill."}}
	got, err := ReadSourceSkills(command, "./source")
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("List = %+v, %v; want %+v", got, err, want)
	}
}

func TestReadSourceSkillsParsesLinuxConsoleFixture(t *testing.T) {
	command := &FakeSourceListCommand{output: readListFixture(t, "skills-1.10.1-linux-list.stdout")}
	want := []SourceSkill{
		{Name: "--list", CatalogName: "list", Description: "Option-like skill."},
		{Name: "Design Review", CatalogName: "design-review", Description: "Checklist for review."},
	}
	got, err := ReadSourceSkills(command, "./source")
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Linux console list = %+v, %v; want %+v", got, err, want)
	}
}

func TestReadSourceSkillsParsesGroupedColoredEntriesAndOptionalDescription(t *testing.T) {
	output := "◇  \x1b[1mAvailable Skills\x1b[0m\r\nGroup\r\n│    alpha\r\n│      descrição\r\nGeneral\r\n│    bravo\r\n└  Done\r\n"
	command := &FakeSourceListCommand{output: output}
	want := []SourceSkill{{Name: "alpha", CatalogName: "alpha", Description: "descrição"}, {Name: "bravo", CatalogName: "bravo"}}
	got, err := ReadSourceSkills(command, "./source")
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("List = %+v, %v; want %+v", got, err, want)
	}
}

func TestParseSourceSkillListParsesNotionPackNames(t *testing.T) {
	got := parseSourceSkillList("◇  Available Notion packs\n│  My pack\n│    Description.\n│  Other pack\n└  Done")
	want := []SourceSkill{{Name: "My pack", CatalogName: "my-pack", Description: "Description."}, {Name: "Other pack", CatalogName: "other-pack"}}
	if !slices.Equal(got, want) {
		t.Fatalf("parsed packs = %+v, want %+v", got, want)
	}
}

func TestReadSourceSkillsReportsSourceEmpty(t *testing.T) {
	command := &FakeSourceListCommand{output: readListFixture(t, "skills-1.10.1-empty.stdout"), err: FakeSkillsExitCode(1)}
	for _, cmd := range []*FakeSourceListCommand{command, {}} {
		_, err := ReadSourceSkills(cmd, "./empty")
		assertSourceCommandError(t, err, ErrorSourceSkillsEmpty, `"./empty"`, "esperado pelo menos uma skill válida")
	}
}

func TestReadSourceSkillsReportsExitCodeAndTailOfStderr(t *testing.T) {
	command := &FakeSourceListCommand{diagnostics: "discarded\nline 1\n\x1b[31mline 2\x1b[0m\nlast line\n", err: FakeSkillsExitCode(7)}
	_, err := ReadSourceSkills(command, "owner/repo")
	assertSourceCommandError(t, err, ErrorCLIFailed, `"owner/repo"`, "código de saída 7", "esperado 0", "line 1\nline 2\nlast line")
	if strings.Contains(err.Error(), "discarded") || strings.Contains(err.Error(), "\x1b") {
		t.Fatalf("error = %q, want only the last three ANSI-free lines", err)
	}
}

func TestReadSourceSkillsFallsBackToStdoutOnProcessFailure(t *testing.T) {
	command := &FakeSourceListCommand{output: "path not found\n", err: FakeSkillsExitCode(1)}
	_, err := ReadSourceSkills(command, "./missing")
	assertSourceCommandError(t, err, ErrorCLIFailed, "código de saída 1", "path not found")
}

func assertSourceCommandError(t *testing.T, err error, code ErrorCode, fragments ...string) {
	t.Helper()
	var commandErr *CommandError
	if !errors.As(err, &commandErr) || commandErr.Code != code {
		t.Fatalf("error = %v, want code %q", err, code)
	}
	for _, fragment := range fragments {
		if !strings.Contains(err.Error(), fragment) {
			t.Errorf("error = %q, want fragment %q", err, fragment)
		}
	}
}

func readListFixture(t *testing.T, name string) string {
	t.Helper()
	fixture, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(fixture)
}
