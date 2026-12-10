package app

import (
	"context"

	"github.com/danielpavone/skills-manager/internal/skillssh"
)

type SourceSkill = skillssh.SourceSkill

func (a CatalogAdder) ListSourceSkills(ctx context.Context, source string) ([]SourceSkill, error) {
	request, err := a.prepareSourceRequest(source, nil)
	if err != nil {
		return nil, err
	}
	location, err := a.catalogLocation(ctx)
	if err != nil {
		return nil, err
	}
	command, err := a.factory.NewSourceListCommand(ctx, location.root, request.Arguments(location.directory))
	if err != nil {
		return nil, err
	}
	return skillssh.ReadSourceSkills(command, source)
}
