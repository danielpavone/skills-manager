package app

import (
	"context"
	"slices"

	"github.com/danielpavone/skills-manager/internal/agentdir"
	"github.com/danielpavone/skills-manager/internal/catalog"
	"github.com/danielpavone/skills-manager/internal/config"
)

type ConfigStore interface {
	Load(ctx context.Context) (config.CatalogConfig, error)
	Save(ctx context.Context, configured config.CatalogConfig) error
}

type CatalogReader interface {
	Read(ctx context.Context, catalogPath string) ([]catalog.Skill, error)
}

type CatalogConfigurator struct {
	store  ConfigStore
	reader CatalogReader
}

func NewCatalogConfigurator(store ConfigStore, reader CatalogReader) CatalogConfigurator {
	return CatalogConfigurator{store: store, reader: reader}
}

func (c CatalogConfigurator) Set(ctx context.Context, catalogPath string) (config.CatalogConfig, error) {
	return c.SetForTarget(ctx, catalogPath, agentdir.Agents)
}

func (c CatalogConfigurator) SetForTarget(ctx context.Context, catalogPath string, target agentdir.Directory) (config.CatalogConfig, error) {
	candidates, err := catalogConfigCandidates(catalogPath, target)
	if err != nil {
		return config.CatalogConfig{}, err
	}
	return c.saveFirstReadable(ctx, candidates)
}

func (c CatalogConfigurator) SetDetected(ctx context.Context, root string, preferred agentdir.Directory) (config.CatalogConfig, error) {
	candidates, err := detectedCatalogCandidates(root, preferred)
	if err != nil {
		return config.CatalogConfig{}, err
	}
	readable, readErrs := c.firstReadable(ctx, candidates)
	if readErrs != nil {
		return config.CatalogConfig{}, readErrs[0]
	}
	return c.save(ctx, readable)
}

func (c CatalogConfigurator) saveFirstReadable(ctx context.Context, candidates []config.CatalogConfig) (config.CatalogConfig, error) {
	readable, readErrs := c.firstReadable(ctx, candidates)
	if readErrs != nil {
		return config.CatalogConfig{}, readErrs[len(readErrs)-1]
	}
	return c.save(ctx, readable)
}

func (c CatalogConfigurator) firstReadable(ctx context.Context, candidates []config.CatalogConfig) (config.CatalogConfig, []error) {
	readErrs := make([]error, 0, len(candidates))
	for _, candidate := range candidates {
		if err := ctx.Err(); err != nil {
			return config.CatalogConfig{}, []error{err}
		}
		if _, err := c.reader.Read(ctx, candidate.CatalogPath); err != nil {
			if ctx.Err() != nil {
				return config.CatalogConfig{}, []error{ctx.Err()}
			}
			readErrs = append(readErrs, err)
			continue
		}
		return candidate, nil
	}
	return config.CatalogConfig{}, readErrs
}

func (c CatalogConfigurator) save(ctx context.Context, configured config.CatalogConfig) (config.CatalogConfig, error) {
	if err := c.store.Save(ctx, configured); err != nil {
		return config.CatalogConfig{}, err
	}
	return configured, nil
}

func detectedCatalogCandidates(root string, preferred agentdir.Directory) ([]config.CatalogConfig, error) {
	var candidates []config.CatalogConfig
	for _, directory := range detectionOrder(preferred) {
		found, err := catalogConfigCandidates(root, directory)
		if err != nil {
			return nil, err
		}
		candidates = append(candidates, found...)
	}
	return candidates, nil
}

func detectionOrder(preferred agentdir.Directory) []agentdir.Directory {
	others := slices.DeleteFunc(agentdir.All(), func(directory agentdir.Directory) bool {
		return directory == preferred
	})
	return append([]agentdir.Directory{preferred}, others...)
}

func catalogConfigCandidates(catalogPath string, target agentdir.Directory) ([]config.CatalogConfig, error) {
	direct, err := config.NewCatalogConfigForTarget(catalogPath, target)
	if err != nil {
		return nil, err
	}
	if _, err := agentdir.FromSkillsPath(direct.CatalogPath); err == nil {
		return []config.CatalogConfig{direct}, nil
	}
	nestedPath := agentdir.SkillsPath(direct.CatalogPath, target)
	nested, err := config.NewCatalogConfigForTarget(nestedPath, target)
	if err != nil {
		return nil, err
	}
	return []config.CatalogConfig{nested, direct}, nil
}

func (c CatalogConfigurator) Show(ctx context.Context) (config.CatalogConfig, error) {
	return c.store.Load(ctx)
}
