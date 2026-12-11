package tui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/danielpavone/skills-manager/internal/app"
	"github.com/danielpavone/skills-manager/internal/catalog"
	"github.com/danielpavone/skills-manager/internal/config"
	"github.com/danielpavone/skills-manager/internal/project"
)

type FakeSkillWriterCommand struct {
	skillPath string
	skillName string
	runs      int
	runErr    error
}

func newFakeSkillWriterCommand(skillPath, skillName string) *FakeSkillWriterCommand {
	return &FakeSkillWriterCommand{skillPath: skillPath, skillName: skillName}
}

func (c *FakeSkillWriterCommand) Run() error {
	c.runs++
	if err := os.MkdirAll(c.skillPath, 0700); err != nil {
		c.runErr = err
		return err
	}
	manifestPath := filepath.Join(c.skillPath, "SKILL.md")
	if err := os.WriteFile(manifestPath, []byte("# "+c.skillName), 0600); err != nil {
		c.runErr = err
		return err
	}
	return nil
}

func (*FakeSkillWriterCommand) SetStdin(io.Reader)  {}
func (*FakeSkillWriterCommand) SetStdout(io.Writer) {}
func (*FakeSkillWriterCommand) SetStderr(io.Writer) {}

type ObservableBuffer struct {
	mu      sync.Mutex
	buffer  bytes.Buffer
	updated chan struct{}
}

func newObservableBuffer() *ObservableBuffer {
	return &ObservableBuffer{updated: make(chan struct{}, 1)}
}

func (b *ObservableBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	n, err := b.buffer.Write(p)
	b.mu.Unlock()
	select {
	case b.updated <- struct{}{}:
	default:
	}
	return n, err
}

func (b *ObservableBuffer) waitFor(ctx context.Context, text string) error {
	for {
		b.mu.Lock()
		found := strings.Contains(ansi.Strip(b.buffer.String()), text)
		b.mu.Unlock()
		if found {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-b.updated:
		}
	}
}

func (b *ObservableBuffer) snapshot() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return ansi.Strip(b.buffer.String())
}

type sessionStep struct {
	waitFor string
	send    string
}

func TestSelectionUIWithCatalogAdditionsRunsAddAndReloadsSession(t *testing.T) {
	projectPath, catalogPath, addedPath, command, additions := newCatalogAddSessionFixture(t)
	steps := []sessionStep{
		{waitFor: "existente", send: "a"},
		{waitFor: "Fonte do skills.sh", send: "owner/repo\r"},
		{waitFor: "Nova skill", send: " \r"},
		{waitFor: "skills adicionadas: nova", send: "q"},
	}
	_, err, rendered := runCatalogAddSession(t, projectPath, catalogPath, additions, steps)
	if !errors.Is(err, app.ErrSelectionCanceled) {
		t.Fatalf("Manage() error = %v, want ErrSelectionCanceled\nrendered=%q", err, rendered)
	}
	assertCatalogAddExecutedWithoutProjectLink(t, projectPath, addedPath, command, additions)
}

func TestSelectionUIWithCatalogAdditionsAllowsLinkingAddedSkillInSameSession(t *testing.T) {
	projectPath, catalogPath, addedPath, _, additions := newCatalogAddSessionFixture(t)
	steps := []sessionStep{
		{waitFor: "existente", send: "a"},
		{waitFor: "Fonte do skills.sh", send: "owner/repo\r"},
		{waitFor: "Nova skill", send: " \r"},
		{waitFor: "skills adicionadas: nova", send: "j \r\r"},
		{waitFor: "operação concluída com sucesso", send: "q"},
	}
	result, err, rendered := runCatalogAddSession(t, projectPath, catalogPath, additions, steps)
	if err != nil {
		t.Fatalf("Manage() error = %v\nrendered=%q", err, rendered)
	}
	assertSkillManifestAndProjectLink(t, projectPath, addedPath, result)
}

func newCatalogAddSessionFixture(t *testing.T) (string, string, string, *FakeSkillWriterCommand, *FakeCatalogAdditions) {
	t.Helper()
	projectPath, existing := testProjectAndSkill(t, "existente")
	catalogPath := filepath.Dir(existing.SourcePath)
	addedPath := filepath.Join(catalogPath, "nova")
	command := newFakeSkillWriterCommand(addedPath, "nova")
	additions := &FakeCatalogAdditions{
		sourceSkills: []app.SourceSkill{{Name: "nova", CatalogName: "nova", Description: "Nova skill"}},
		prepared:     app.PreparedCatalogAdd{Command: command},
		finishResult: app.CatalogAddResult{CatalogPath: catalogPath, AddedSkillNames: []string{"nova"}},
	}
	return projectPath, catalogPath, addedPath, command, additions
}

func assertCatalogAddExecutedWithoutProjectLink(t *testing.T, projectPath, addedPath string, command *FakeSkillWriterCommand, additions *FakeCatalogAdditions) {
	t.Helper()
	if command.runs != 1 || command.runErr != nil || additions.finishCalls != 1 || additions.finishRunErr != nil {
		t.Fatalf("runs=%d runErr=%v finishCalls=%d finishRunErr=%v", command.runs, command.runErr, additions.finishCalls, additions.finishRunErr)
	}
	if _, statErr := os.Stat(filepath.Join(addedPath, "SKILL.md")); statErr != nil {
		t.Fatalf("catalog manifest stat err = %v, want SKILL.md created in catalog", statErr)
	}
	if _, statErr := os.Stat(filepath.Join(projectPath, ".agents", "skills", "nova")); !os.IsNotExist(statErr) {
		t.Fatalf("project link stat err = %v, want not linked automatically", statErr)
	}
}

func assertSkillManifestAndProjectLink(t *testing.T, projectPath, addedPath string, result project.BatchResult) {
	t.Helper()
	if _, statErr := os.Stat(filepath.Join(addedPath, "SKILL.md")); statErr != nil {
		t.Fatalf("catalog manifest stat err = %v, want SKILL.md created in catalog", statErr)
	}
	linkPath := filepath.Join(projectPath, ".agents", "skills", "nova")
	if target, linkErr := os.Readlink(linkPath); linkErr != nil || target != addedPath {
		t.Fatalf("link = %q, %v; want %q (result=%#v)", target, linkErr, addedPath, result)
	}
}

func runCatalogAddSession(t *testing.T, projectPath, catalogPath string, additions CatalogAdditions, steps []sessionStep) (project.BatchResult, error, string) {
	t.Helper()
	return runScriptedSession(t, steps, func(ctx context.Context, input io.Reader, output io.Writer) (project.BatchResult, error) {
		store := fixedConfigStore{configured: config.CatalogConfig{CatalogPath: catalogPath, SchemaVersion: config.CurrentSchemaVersion}}
		selection := NewSelectionUI(input, output).WithCatalogAdditions(additions)
		selection.windowWidth, selection.windowHeight = 80, 24
		manager := app.NewManageProject(store, catalog.NewFilesystemReader(), project.NewFilesystemLinks(), selection)
		return manager.Manage(ctx, projectPath)
	})
}

type scriptedManage func(ctx context.Context, input io.Reader, output io.Writer) (project.BatchResult, error)

func runScriptedSession(t *testing.T, steps []sessionStep, manage scriptedManage) (project.BatchResult, error, string) {
	t.Helper()
	inputReader, inputWriter, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}
	defer inputReader.Close()
	output := newObservableBuffer()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	go driveSessionSteps(ctx, inputWriter, output, steps)
	result, runErr := manage(ctx, inputReader, output)
	_ = inputWriter.Close()
	return result, runErr, output.snapshot()
}

func driveSessionSteps(ctx context.Context, writer io.WriteCloser, output *ObservableBuffer, steps []sessionStep) {
	defer writer.Close()
	for _, step := range steps {
		if err := output.waitFor(ctx, step.waitFor); err != nil {
			return
		}
		if _, err := io.WriteString(writer, step.send); err != nil {
			return
		}
	}
}
