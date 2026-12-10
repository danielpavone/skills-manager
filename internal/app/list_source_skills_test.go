package app

import (
	"io"
	"path/filepath"
	"slices"
	"testing"

	"github.com/danielpavone/skills-manager/internal/agentdir"
	"github.com/danielpavone/skills-manager/internal/skillssh"
)

type FakeCapturedSkillsCommand struct {
	stdout io.Writer
	stderr io.Writer
}

func (*FakeCapturedSkillsCommand) SetStdin(io.Reader)      { panic("unexpected stdin for capture") }
func (f *FakeCapturedSkillsCommand) SetStdout(w io.Writer) { f.stdout = w }
func (f *FakeCapturedSkillsCommand) SetStderr(w io.Writer) { f.stderr = w }

func (f *FakeCapturedSkillsCommand) Run() error {
	_, _ = io.WriteString(f.stdout, "◇  Available Skills\n│    alpha\n│      Description.\n└  Done\n")
	_, _ = io.WriteString(f.stderr, "diagnostic")
	return nil
}

func TestCatalogAdderListSourceSkillsCapturesListAtCentralRoot(t *testing.T) {
	root, invocation := t.TempDir(), t.TempDir()
	factory := &FakeSkillsCommandFactory{command: &FakeCapturedSkillsCommand{}}
	adder := NewCatalogAdder(catalogAddStore(agentdir.SkillsPath(root, agentdir.Claude)), nil, factory, invocation, nil)
	got, err := adder.ListSourceSkills(t.Context(), "./source")
	want := []SourceSkill{{Name: "alpha", CatalogName: "alpha", Description: "Description."}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("ListSourceSkills = %+v, %v; want %+v", got, err, want)
	}
	wantArgs := []string{"skills", "add", filepath.Join(invocation, "source"), "--list"}
	if !factory.listing || factory.root != root || !slices.Equal(factory.args, wantArgs) {
		t.Fatalf("list factory = %v, root = %q, args = %q; want root %q and %q", factory.listing, factory.root, factory.args, root, wantArgs)
	}
}

func TestCatalogAdderFormalListRunsWithoutReadingCatalog(t *testing.T) {
	path := agentdir.SkillsPath(t.TempDir(), agentdir.Agents)
	adder := NewCatalogAdder(catalogAddStore(path), nil, &FakeSkillsCommandFactory{}, "", nil)
	for _, mode := range []skillssh.AddMode{skillssh.AddListForSelection, skillssh.AddList} {
		extras := []string{"--skill="}
		if mode == skillssh.AddList {
			extras = append(extras, "--list")
		}
		prepared, err := adder.Prepare(t.Context(), "owner/repo", extras)
		if err != nil {
			t.Fatal(err)
		}
		result, err := adder.Finish(t.Context(), prepared, nil)
		if err != nil || result.Mode != mode || len(result.AddedSkillNames) != 0 {
			t.Fatalf("Finish = %+v, %v; want mode %v without a catalog summary", result, err, mode)
		}
	}
}
