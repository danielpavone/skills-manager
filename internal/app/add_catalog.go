package app

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/danielpavone/skills-manager/internal/agentdir"
	"github.com/danielpavone/skills-manager/internal/catalog"
	"github.com/danielpavone/skills-manager/internal/skillssh"
)

type SkillsCommandFactory interface {
	NewCommand(ctx context.Context, root string, args []string) (skillssh.InteractiveCommand, error)
	NewSourceListCommand(ctx context.Context, root string, args []string) (skillssh.InteractiveCommand, error)
}

type CatalogAdder struct {
	store          ConfigStore
	reader         CatalogReader
	factory        SkillsCommandFactory
	invocationPath string
	homeDir        func() (string, error)
}

type PreparedCatalogAdd struct {
	Command     skillssh.InteractiveCommand
	catalogPath string
	before      map[string]struct{}
	mode        skillssh.AddMode
}

type CatalogAddResult struct {
	CatalogPath     string
	AddedSkillNames []string
	Mode            skillssh.AddMode
}

func NewCatalogAdder(store ConfigStore, reader CatalogReader, factory SkillsCommandFactory, invocationPath string, homeDir func() (string, error)) CatalogAdder {
	return CatalogAdder{
		store: store, reader: reader, factory: factory,
		invocationPath: invocationPath, homeDir: homeDir,
	}
}

func (a CatalogAdder) Prepare(ctx context.Context, source string, extraArgs []string) (PreparedCatalogAdd, error) {
	request, err := a.prepareSourceRequest(source, extraArgs)
	if err != nil {
		return PreparedCatalogAdd{}, err
	}
	location, err := a.catalogLocation(ctx)
	if err != nil {
		return PreparedCatalogAdd{}, err
	}
	return a.prepareCatalogCommand(ctx, location, request)
}

func (a CatalogAdder) PrepareSelection(ctx context.Context, source string, skillNames []string) (PreparedCatalogAdd, error) {
	return a.Prepare(ctx, source, skillssh.SkillSelectionArgs(skillNames))
}

func (a CatalogAdder) prepareSourceRequest(source string, extraArgs []string) (skillssh.AddRequest, error) {
	request, err := skillssh.ParseAddRequest(source, extraArgs)
	if err != nil {
		return skillssh.AddRequest{}, err
	}
	return request.ResolveSource(a.invocationPath, a.homeDir)
}

type catalogAddLocation struct {
	path      string
	root      string
	directory agentdir.Directory
}

const ErrorCatalogRootUnresolved = "catalog_root_unresolved"

type CatalogRootError struct {
	Code     string
	Value    string
	Expected string
}

func (e *CatalogRootError) Error() string {
	return fmt.Sprintf("%s %q: esperado %s; reconfigure com 'skills-manager config set <raiz>'",
		e.Code, e.Value, e.Expected)
}

func (a CatalogAdder) catalogLocation(ctx context.Context) (catalogAddLocation, error) {
	configured, err := a.store.Load(ctx)
	if err != nil {
		return catalogAddLocation{}, err
	}
	path := configured.CatalogPath
	directory, err := agentdir.FromSkillsPath(path)
	if err != nil {
		return catalogAddLocation{}, &CatalogRootError{
			Code: ErrorCatalogRootUnresolved, Value: path, Expected: "<raiz>/<" + agentdir.FormatPipe() + ">/skills",
		}
	}
	return catalogAddLocation{path: path, root: filepath.Dir(filepath.Dir(path)), directory: directory}, nil
}

func (a CatalogAdder) prepareCatalogCommand(ctx context.Context, location catalogAddLocation, request skillssh.AddRequest) (PreparedCatalogAdd, error) {
	command, err := a.factory.NewCommand(ctx, location.root, request.ForCatalog(location.directory).Arguments())
	if err != nil {
		return PreparedCatalogAdd{}, err
	}
	prepared := PreparedCatalogAdd{Command: command, catalogPath: location.path, mode: request.Mode()}
	if prepared.mode != skillssh.AddInstall {
		return prepared, nil
	}
	before, err := a.reader.Read(ctx, location.path)
	if err != nil {
		if ctx.Err() != nil {
			return PreparedCatalogAdd{}, ctx.Err()
		}
		return prepared, nil
	}
	prepared.before = catalogSkillNames(before)
	return prepared, nil
}

func (a CatalogAdder) Finish(ctx context.Context, prepared PreparedCatalogAdd, runErr error) (CatalogAddResult, error) {
	result := CatalogAddResult{CatalogPath: prepared.catalogPath, Mode: prepared.mode}
	if runErr != nil {
		return result, skillssh.InstallationError(runErr)
	}
	if prepared.mode != skillssh.AddInstall {
		return result, nil
	}
	after, err := a.reader.Read(ctx, prepared.catalogPath)
	if err != nil {
		return CatalogAddResult{}, err
	}
	result.AddedSkillNames = newlyCatalogedSkills(prepared.before, after)
	return result, nil
}

func catalogSkillNames(skills []catalog.Skill) map[string]struct{} {
	names := make(map[string]struct{}, len(skills))
	for _, skill := range skills {
		names[skill.Name] = struct{}{}
	}
	return names
}

func newlyCatalogedSkills(before map[string]struct{}, after []catalog.Skill) []string {
	var added []string
	for _, skill := range after {
		if _, existed := before[skill.Name]; !existed {
			added = append(added, skill.Name)
		}
	}
	return added
}
