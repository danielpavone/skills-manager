package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/danielpavone/skills-manager/internal/agentdir"
	"github.com/danielpavone/skills-manager/internal/catalog"
	"github.com/danielpavone/skills-manager/internal/config"
	"github.com/danielpavone/skills-manager/internal/project"
)

type FakeProjectLinks struct {
	assessments      []project.LinkAssessment
	inspectResults   [][]project.LinkAssessment
	inspectErr       error
	inspectErrOnCall int
	inspectCalls     int
	result           project.BatchResult
	results          []project.BatchResult
	inspectPath      string
	inspectTarget    agentdir.Directory
	applyPath        string
	changes          []project.SelectionChange
	applyCalls       int
}

func (f *FakeProjectLinks) Inspect(_ context.Context, projectPath string, target agentdir.Directory, _ []catalog.Skill) ([]project.LinkAssessment, error) {
	f.inspectCalls++
	f.inspectPath = projectPath
	f.inspectTarget = target
	if f.inspectErrOnCall > 0 && f.inspectCalls == f.inspectErrOnCall {
		return nil, f.inspectErr
	}
	if f.inspectErr != nil && f.inspectErrOnCall == 0 {
		return nil, f.inspectErr
	}
	if f.inspectCalls <= len(f.inspectResults) {
		return f.inspectResults[f.inspectCalls-1], nil
	}
	return f.assessments, nil
}

func (f *FakeProjectLinks) Apply(_ context.Context, projectPath string, changes []project.SelectionChange) project.BatchResult {
	f.applyCalls++
	f.applyPath = projectPath
	f.changes = append([]project.SelectionChange(nil), changes...)
	if f.applyCalls <= len(f.results) {
		return f.results[f.applyCalls-1]
	}
	return f.result
}

type FakeSelectionUI struct {
	selection   project.Selection
	err         error
	assessments []project.LinkAssessment
	chooseCalls int
}

type FakeRepeatedSelectionSession struct {
	selections []project.Selection
}

func (f FakeRepeatedSelectionSession) Choose(context.Context, []project.LinkAssessment) (project.Selection, error) {
	return project.Selection{}, errors.New("Choose called: expected ChooseAndApply")
}

func (f FakeRepeatedSelectionSession) ChooseAndApply(ctx context.Context, _ []project.LinkAssessment, apply func(context.Context, project.Selection) (project.BatchResult, error)) (project.BatchResult, error) {
	var result project.BatchResult
	var err error
	for _, selection := range f.selections {
		result, err = apply(ctx, selection)
		if err != nil {
			return result, err
		}
	}
	return result, nil
}

func (f *FakeSelectionUI) Choose(_ context.Context, assessments []project.LinkAssessment) (project.Selection, error) {
	f.chooseCalls++
	f.assessments = append([]project.LinkAssessment(nil), assessments...)
	return f.selection, f.err
}

func TestManageProjectRunsTheProjectWorkflowInOrder(t *testing.T) {
	projectPath := t.TempDir()
	skill := catalog.Skill{Name: "tdd", SourcePath: filepath.Join(t.TempDir(), "tdd")}
	linkPath := filepath.Join(projectPath, ".agents", "skills", skill.Name)
	assessment := project.LinkAssessment{Skill: skill, LinkPath: linkPath, State: project.LinkAbsent}
	store := &FakeConfigStore{loaded: config.CatalogConfig{CatalogPath: "/catalog", SchemaVersion: config.CurrentSchemaVersion}}
	reader := &FakeCatalogReader{skills: []catalog.Skill{skill}}
	links := &FakeProjectLinks{assessments: []project.LinkAssessment{assessment}, result: installedBatch(skill.Name)}
	ui := &FakeSelectionUI{selection: mustSelection(t, skill.Name)}
	useCase := NewManageProject(store, reader, links, ui)

	result, err := useCase.Manage(context.Background(), projectPath)
	if err != nil {
		t.Fatalf("Manage() error = %v", err)
	}
	if links.inspectPath != projectPath || links.applyPath != projectPath {
		t.Fatalf("project paths = %q and %q, want %q", links.inspectPath, links.applyPath, projectPath)
	}
	if links.inspectTarget != agentdir.Agents {
		t.Fatalf("inspect target = %q, want .agents", links.inspectTarget)
	}
	if ui.chooseCalls != 1 || len(ui.assessments) != 1 || links.applyCalls != 1 {
		t.Fatalf("workflow calls = choose %d, assessments %d, apply %d", ui.chooseCalls, len(ui.assessments), links.applyCalls)
	}
	if result.Results[0].Outcome != project.OutcomeInstalled {
		t.Fatalf("result = %#v, want installed", result.Results)
	}
	if len(links.changes) != 1 || links.changes[0].Action != project.ActionInstall {
		t.Fatalf("changes = %#v, want install", links.changes)
	}
}

func TestManageProjectUsesConfiguredClaudeDirectory(t *testing.T) {
	links := &FakeProjectLinks{}
	configured := config.CatalogConfig{
		SchemaVersion: config.CurrentSchemaVersion, CatalogPath: "/catalog", TargetDirectory: agentdir.Claude,
	}
	useCase := NewManageProject(&FakeConfigStore{loaded: configured}, &FakeCatalogReader{}, links, &FakeSelectionUI{})

	if _, err := useCase.Manage(context.Background(), t.TempDir()); err != nil {
		t.Fatalf("Manage() error = %v", err)
	}
	if links.inspectTarget != agentdir.Claude {
		t.Fatalf("inspect target = %q, want .claude", links.inspectTarget)
	}
}

func TestManageProjectSkipsApplyWhenConfirmationHasNoDifferences(t *testing.T) {
	projectPath := t.TempDir()
	skill := catalog.Skill{Name: "tdd", SourcePath: filepath.Join(t.TempDir(), "tdd")}
	assessment := project.LinkAssessment{
		Skill: skill, LinkPath: filepath.Join(projectPath, ".agents", "skills", skill.Name), State: project.LinkInstalled,
	}
	links := &FakeProjectLinks{assessments: []project.LinkAssessment{assessment}}
	ui := &FakeSelectionUI{selection: mustSelection(t, skill.Name)}
	useCase := NewManageProject(
		&FakeConfigStore{loaded: config.CatalogConfig{CatalogPath: "/catalog", SchemaVersion: config.CurrentSchemaVersion}},
		&FakeCatalogReader{skills: []catalog.Skill{skill}}, links, ui,
	)

	result, err := useCase.Run(context.Background(), projectPath)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if links.applyCalls != 0 || len(result.Results) != 1 || result.Results[0].Outcome != project.OutcomeUnchanged {
		t.Fatalf("apply calls = %d, result = %#v, want one unchanged result without apply", links.applyCalls, result)
	}
}

func TestManageProjectRefreshesSessionStateBeforeASecondSelection(t *testing.T) {
	projectPath := t.TempDir()
	skill := catalog.Skill{Name: "repeat", SourcePath: filepath.Join(t.TempDir(), "repeat")}
	assessment := project.LinkAssessment{
		Skill: skill, LinkPath: filepath.Join(projectPath, ".agents", "skills", skill.Name), State: project.LinkAbsent,
	}
	links := &FakeProjectLinks{
		assessments: []project.LinkAssessment{assessment},
		results:     []project.BatchResult{installedBatch(skill.Name), removedBatch(skill.Name)},
	}
	ui := FakeRepeatedSelectionSession{selections: []project.Selection{mustSelection(t, skill.Name), mustSelection(t)}}
	useCase := NewManageProject(
		&FakeConfigStore{loaded: config.CatalogConfig{CatalogPath: "/catalog", SchemaVersion: config.CurrentSchemaVersion}},
		&FakeCatalogReader{skills: []catalog.Skill{skill}}, links, ui,
	)

	result, err := useCase.Manage(context.Background(), projectPath)
	if err != nil {
		t.Fatalf("Manage() error = %v", err)
	}
	if links.applyCalls != 2 || links.changes[0].Action != project.ActionRemove {
		t.Fatalf("apply calls = %d, final changes = %#v, want a second remove", links.applyCalls, links.changes)
	}
	if result.Results[0].Outcome != project.OutcomeRemoved {
		t.Fatalf("result = %#v, want final removal", result.Results)
	}
}

func TestManageProjectReturnsCancellationWithoutApplying(t *testing.T) {
	links := &FakeProjectLinks{}
	ui := &FakeSelectionUI{err: ErrSelectionCanceled}
	useCase := NewManageProject(
		&FakeConfigStore{loaded: config.CatalogConfig{CatalogPath: "/catalog", SchemaVersion: config.CurrentSchemaVersion}},
		&FakeCatalogReader{}, links, ui,
	)

	_, err := useCase.Manage(context.Background(), t.TempDir())
	if !errors.Is(err, ErrSelectionCanceled) {
		t.Fatalf("Manage() error = %v, want cancellation", err)
	}
	if links.applyCalls != 0 {
		t.Fatalf("Apply() calls = %d, want 0", links.applyCalls)
	}
}

func TestCanceledSelectionUIReturnsStableCancellation(t *testing.T) {
	_, err := NewCanceledSelectionUI().Choose(context.Background(), nil)
	if !errors.Is(err, ErrSelectionCanceled) {
		t.Fatalf("Choose() error = %v, want cancellation", err)
	}
}

type FakeReloadableSelectionSession struct {
	afterReloadSelection project.Selection
	reloaded             []project.LinkAssessment
	reloadErr            error
}

func (f *FakeReloadableSelectionSession) Choose(context.Context, []project.LinkAssessment) (project.Selection, error) {
	return project.Selection{}, errors.New("Choose called: expected ChooseAndApplyWithReload")
}

func (f *FakeReloadableSelectionSession) ChooseAndApplyWithReload(
	ctx context.Context,
	_ []project.LinkAssessment,
	apply func(context.Context, project.Selection) (project.BatchResult, error),
	reload func(context.Context) ([]project.LinkAssessment, error),
) (project.BatchResult, error) {
	reloaded, err := reload(ctx)
	f.reloaded = reloaded
	f.reloadErr = err
	if err != nil {
		return project.BatchResult{}, err
	}
	return apply(ctx, f.afterReloadSelection)
}

func TestManageProjectReloadsAssessmentsBeforeApplyingNewSkill(t *testing.T) {
	projectPath := t.TempDir()
	existing := catalog.Skill{Name: "tdd", SourcePath: filepath.Join(t.TempDir(), "tdd")}
	added := catalog.Skill{Name: "nova", SourcePath: filepath.Join(t.TempDir(), "nova")}
	initial := []project.LinkAssessment{{Skill: existing, LinkPath: filepath.Join(projectPath, ".agents", "skills", existing.Name), State: project.LinkAbsent}}
	reloaded := append(append([]project.LinkAssessment(nil), initial...), project.LinkAssessment{
		Skill: added, LinkPath: filepath.Join(projectPath, ".agents", "skills", added.Name), State: project.LinkAbsent,
	})
	links := &FakeProjectLinks{
		inspectResults: [][]project.LinkAssessment{initial, reloaded},
		result:         installedBatch(added.Name),
	}
	ui := &FakeReloadableSelectionSession{afterReloadSelection: mustSelection(t, added.Name)}
	useCase := NewManageProject(
		&FakeConfigStore{loaded: config.CatalogConfig{CatalogPath: "/catalog", SchemaVersion: config.CurrentSchemaVersion}},
		&FakeCatalogReader{skills: []catalog.Skill{existing, added}}, links, ui,
	)

	result, err := useCase.Manage(context.Background(), projectPath)
	if err != nil {
		t.Fatalf("Manage() error = %v", err)
	}
	if len(ui.reloaded) != 2 || links.inspectCalls != 2 || links.applyCalls != 1 {
		t.Fatalf("reloaded=%d inspectCalls=%d applyCalls=%d, want 2, 2, 1", len(ui.reloaded), links.inspectCalls, links.applyCalls)
	}
	if result.Results[0].SkillName != added.Name || result.Results[0].Outcome != project.OutcomeInstalled {
		t.Fatalf("result = %#v, want nova installed", result.Results)
	}
}

func TestManageProjectReturnsReloadFailureFromReloadableSession(t *testing.T) {
	projectPath := t.TempDir()
	existing := catalog.Skill{Name: "tdd", SourcePath: filepath.Join(t.TempDir(), "tdd")}
	initial := []project.LinkAssessment{{Skill: existing, LinkPath: filepath.Join(projectPath, ".agents", "skills", existing.Name), State: project.LinkAbsent}}
	reloadErr := errors.New("catálogo ilegível")
	links := &FakeProjectLinks{
		inspectResults:   [][]project.LinkAssessment{initial},
		inspectErr:       reloadErr,
		inspectErrOnCall: 2,
	}
	ui := &FakeReloadableSelectionSession{}
	useCase := NewManageProject(
		&FakeConfigStore{loaded: config.CatalogConfig{CatalogPath: "/catalog", SchemaVersion: config.CurrentSchemaVersion}},
		&FakeCatalogReader{skills: []catalog.Skill{existing}}, links, ui,
	)

	_, err := useCase.Manage(context.Background(), projectPath)
	if !errors.Is(err, reloadErr) || !errors.Is(ui.reloadErr, reloadErr) {
		t.Fatalf("Manage() err = %v, ui.reloadErr = %v, want %v", err, ui.reloadErr, reloadErr)
	}
}

func mustSelection(t *testing.T, names ...string) project.Selection {
	t.Helper()
	selection, err := project.NewSelection(names)
	if err != nil {
		t.Fatalf("NewSelection() error = %v", err)
	}
	return selection
}

func installedBatch(name string) project.BatchResult {
	return project.BatchResult{Results: []project.OperationResult{{
		SkillName: name, Action: project.ActionInstall, Outcome: project.OutcomeInstalled,
	}}}
}

func removedBatch(name string) project.BatchResult {
	return project.BatchResult{Results: []project.OperationResult{{
		SkillName: name, Action: project.ActionRemove, Outcome: project.OutcomeRemoved,
	}}}
}
