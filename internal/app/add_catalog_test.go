package app

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/danielpavone/skills-manager/internal/agentdir"
	"github.com/danielpavone/skills-manager/internal/catalog"
	"github.com/danielpavone/skills-manager/internal/config"
	"github.com/danielpavone/skills-manager/internal/skillssh"
)

type FakeSkillsCommandFactory struct {
	command skillssh.InteractiveCommand
	err     error
	root    string
	args    []string
	listing bool
}

func (f *FakeSkillsCommandFactory) NewCommand(_ context.Context, root string, args []string) (skillssh.InteractiveCommand, error) {
	f.root, f.args = root, args
	return f.command, f.err
}

func (f *FakeSkillsCommandFactory) NewSourceListCommand(ctx context.Context, root string, args []string) (skillssh.InteractiveCommand, error) {
	f.listing = true
	return f.NewCommand(ctx, root, args)
}

type FakePreparedSkillsCommand struct{}

func (FakePreparedSkillsCommand) Run() error {
	panic("unexpected process execution during Prepare or Finish")
}
func (FakePreparedSkillsCommand) SetStdin(io.Reader)  { panic("unexpected stdin binding in app") }
func (FakePreparedSkillsCommand) SetStdout(io.Writer) { panic("unexpected stdout binding in app") }
func (FakePreparedSkillsCommand) SetStderr(io.Writer) { panic("unexpected stderr binding in app") }

func catalogAddStore(catalogPath string) *FakeConfigStore {
	return &FakeConfigStore{loaded: config.CatalogConfig{
		SchemaVersion: config.CurrentSchemaVersion, CatalogPath: catalogPath, TargetDirectory: agentdir.Devin,
	}}
}

func TestCatalogAdderPreparesAtRootWithDefaultAgents(t *testing.T) {
	root := t.TempDir()
	invocationPath := t.TempDir()
	for _, directory := range []agentdir.Directory{agentdir.Agents, agentdir.Claude, agentdir.Devin} {
		assertCatalogAddPreparesWithDefaultAgents(t, root, invocationPath, agentdir.SkillsPath(root, directory))
	}
}

func assertCatalogAddPreparesWithDefaultAgents(t *testing.T, root, invocationPath, path string) {
	t.Helper()
	reader := &FakeCatalogReader{skills: []catalog.Skill{{Name: "existing"}}}
	factory := &FakeSkillsCommandFactory{command: &FakePreparedSkillsCommand{}}
	adder := NewCatalogAdder(catalogAddStore(path), reader, factory, invocationPath, nil)
	prepared, err := adder.Prepare(t.Context(), "./source", []string{"--skill", "nova"})
	if err != nil || prepared.Command != factory.command {
		t.Fatalf("Prepare = %+v, %v, want the factory command", prepared, err)
	}
	want := []string{"skills", "add", filepath.Join(invocationPath, "source"), "--skill", "nova", "--agent", "codex", "claude-code", "devin", "-y"}
	if factory.root != root || !slices.Equal(factory.args, want) || !slices.Equal(reader.paths, []string{path}) {
		t.Fatalf("root = %q, args = %q, reads = %q; want %q, %q, [%q]", factory.root, factory.args, reader.paths, root, want, path)
	}
}

func TestCatalogAdderReturnsOnlyNewNamesInCatalogOrder(t *testing.T) {
	path := agentdir.SkillsPath(t.TempDir(), agentdir.Agents)
	reader := &FakeCatalogReader{skills: []catalog.Skill{{Name: "existing", SourcePath: "old"}}}
	adder := NewCatalogAdder(catalogAddStore(path), reader, &FakeSkillsCommandFactory{}, "", nil)
	prepared, err := adder.Prepare(t.Context(), "owner/repo", []string{"-s", "a-new"})
	if err != nil {
		t.Fatal(err)
	}
	reader.skills = []catalog.Skill{{Name: "z-new"}, {Name: "existing", SourcePath: "updated"}, {Name: "a-new"}}
	result, err := adder.Finish(t.Context(), prepared, nil)
	if err != nil || result.CatalogPath != path || !slices.Equal(result.AddedSkillNames, []string{"z-new", "a-new"}) {
		t.Fatalf("Finish = %+v, %v, want %q and [z-new a-new]", result, err, path)
	}
	if !slices.Equal(reader.paths, []string{path, path}) {
		t.Fatalf("catalog reads = %q, want two reads of %q", reader.paths, path)
	}
}

func TestCatalogAdderIgnoresOnlyTheBeforeReadError(t *testing.T) {
	path := agentdir.SkillsPath(t.TempDir(), agentdir.Agents)
	unreadable := errors.New("catalog unreadable")
	reader := &FakeCatalogReader{skills: []catalog.Skill{{Name: "new"}}, err: unreadable}
	adder := NewCatalogAdder(catalogAddStore(path), reader, &FakeSkillsCommandFactory{}, "", nil)
	prepared, err := adder.Prepare(t.Context(), "owner/repo", []string{"-s", "new"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := adder.Finish(t.Context(), prepared, nil); !errors.Is(err, unreadable) {
		t.Fatalf("Finish error = %v, want %v", err, unreadable)
	}
	reader.err = nil
	result, err := adder.Finish(t.Context(), prepared, nil)
	if err != nil || !slices.Equal(result.AddedSkillNames, []string{"new"}) {
		t.Fatalf("Finish = %+v, %v, want [new] because the before read failed", result, err)
	}
}

func TestCatalogAdderRejectsDirectCatalog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog")
	factory, reader := &FakeSkillsCommandFactory{}, &FakeCatalogReader{}
	adder := NewCatalogAdder(catalogAddStore(path), reader, factory, "", nil)
	_, err := adder.Prepare(t.Context(), "owner/repo", nil)
	assertCatalogRootError(t, err, path)
	_, err = adder.ListSourceSkills(t.Context(), "owner/repo")
	assertCatalogRootError(t, err, path)
	if factory.args != nil || len(reader.paths) != 0 {
		t.Fatalf("factory args = %q, reads = %q; want no I/O", factory.args, reader.paths)
	}
}

func assertCatalogRootError(t *testing.T, err error, path string) {
	t.Helper()
	var rootErr *CatalogRootError
	if !errors.As(err, &rootErr) || rootErr.Code != ErrorCatalogRootUnresolved || rootErr.Value != path || rootErr.Expected != "<raiz>/<.agents|.claude|.devin>/skills" {
		t.Fatalf("error = %#v, want typed catalog root error for %q", err, path)
	}
	want := `catalog_root_unresolved "` + path + `": esperado <raiz>/<.agents|.claude|.devin>/skills; reconfigure com 'skills-manager config set <raiz>'`
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err, want)
	}
}

func TestCatalogAdderStopsBeforeFactoryForUsageAndConfigErrors(t *testing.T) {
	loadErr := errors.New("configuration unavailable")
	factory, reader := &FakeSkillsCommandFactory{}, &FakeCatalogReader{}
	adder := NewCatalogAdder(&FakeConfigStore{loadErr: loadErr}, reader, factory, "", nil)
	_, err := adder.Prepare(t.Context(), "owner/repo", []string{"--global"})
	var usage *skillssh.UsageError
	if !errors.As(err, &usage) {
		t.Fatalf("Prepare error = %v, want usage error before loading configuration", err)
	}
	_, err = adder.Prepare(t.Context(), "owner/repo", nil)
	if !errors.Is(err, loadErr) || factory.args != nil || len(reader.paths) != 0 {
		t.Fatalf("Prepare error = %v, factory args = %q, reads = %q; want configuration failure before factory and catalog", err, factory.args, reader.paths)
	}
}

func TestCatalogAdderStopsBeforeFactoryForUnresolvedLocalSource(t *testing.T) {
	factory := &FakeSkillsCommandFactory{}
	adder := NewCatalogAdder(nil, nil, factory, "relative-caller", nil)
	_, err := adder.Prepare(t.Context(), "./source", nil)
	if err == nil || !strings.Contains(err.Error(), `fonte local "./source"`) || factory.args != nil {
		t.Fatalf("Prepare error = %v, factory args = %q; want source resolution failure before factory", err, factory.args)
	}
}

func TestCatalogAdderReportsFactoryAndRunFailures(t *testing.T) {
	path := agentdir.SkillsPath(t.TempDir(), agentdir.Agents)
	cause := errors.New("process unavailable")
	reader := &FakeCatalogReader{}
	adder := NewCatalogAdder(catalogAddStore(path), reader, &FakeSkillsCommandFactory{err: cause}, "", nil)
	if _, err := adder.Prepare(t.Context(), "owner/repo", nil); !errors.Is(err, cause) {
		t.Fatalf("Prepare error = %v, want %v", err, cause)
	}
	_, err := adder.Finish(t.Context(), PreparedCatalogAdd{}, cause)
	if !errors.Is(err, cause) || !strings.Contains(err.Error(), "skills_cli_failed") || len(reader.paths) != 0 {
		t.Fatalf("Finish error = %v, reads = %q, want wrapped process failure before catalog read", err, reader.paths)
	}
}

func TestCatalogAdderKeepsCatalogAgentWhenAgentIsExplicit(t *testing.T) {
	catalogAgents := map[agentdir.Directory]string{agentdir.Agents: "codex", agentdir.Claude: "claude-code", agentdir.Devin: "devin"}
	for directory, catalogAgent := range catalogAgents {
		path := agentdir.SkillsPath(t.TempDir(), directory)
		factory := &FakeSkillsCommandFactory{command: &FakePreparedSkillsCommand{}}
		adder := NewCatalogAdder(catalogAddStore(path), &FakeCatalogReader{}, factory, "", nil)
		if _, err := adder.Prepare(t.Context(), "owner/repo", []string{"--agent", "cursor", "--skill", "nova"}); err != nil {
			t.Fatal(err)
		}
		want := []string{"skills", "add", "owner/repo", "--agent", "cursor", "--skill", "nova", "--agent=" + catalogAgent, "-y"}
		if !slices.Equal(factory.args, want) {
			t.Errorf("catalog %s: args = %q, want %q", directory, factory.args, want)
		}
	}
}

func TestCatalogAdderPrepareSelectionEncodesOptionLikeSkillNames(t *testing.T) {
	path := agentdir.SkillsPath(t.TempDir(), agentdir.Agents)
	factory := &FakeSkillsCommandFactory{command: &FakePreparedSkillsCommand{}}
	adder := NewCatalogAdder(catalogAddStore(path), &FakeCatalogReader{}, factory, "", nil)
	if _, err := adder.PrepareSelection(t.Context(), "owner/repo", []string{"--list", "Design Review"}); err != nil {
		t.Fatalf("PrepareSelection() error = %v", err)
	}
	want := []string{"skills", "add", "owner/repo", "--skill=--list", "--skill=Design Review", "--agent", "codex", "claude-code", "devin", "-y"}
	if !slices.Equal(factory.args, want) {
		t.Fatalf("args = %q, want %q", factory.args, want)
	}
}
