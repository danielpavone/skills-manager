package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/danielpavone/skills-manager/internal/agentdir"
	"github.com/danielpavone/skills-manager/internal/config"
	"github.com/danielpavone/skills-manager/internal/project"
	"github.com/danielpavone/skills-manager/internal/termtext"
)

type FirstRunTutorial interface {
	RunFirstRunTutorial(ctx context.Context) error
}

type CatalogRootChooser interface {
	ChooseCatalogRoot(ctx context.Context, start string, confirm func(context.Context, string) (config.CatalogConfig, error)) (config.CatalogConfig, error)
}

func (r Runner) WithFirstRunTutorial(tutorial FirstRunTutorial) Runner {
	r.firstRunTutorial = tutorial
	return r
}

func (r Runner) WithCatalogRootChooser(chooser CatalogRootChooser, homeDir func() (string, error)) Runner {
	r.rootChooser = chooser
	r.homeDir = homeDir
	return r
}

func (r Runner) manageProject(ctx context.Context) (project.BatchResult, error) {
	result, err := r.project.Manage(ctx, r.projectPath)
	if r.rootChooser == nil || !isConfigMissing(err) {
		return result, err
	}
	if err := r.onboardCatalog(ctx); err != nil {
		return project.BatchResult{}, err
	}
	return r.project.Manage(ctx, r.projectPath)
}

func (r Runner) onboardCatalog(ctx context.Context) error {
	if err := r.runFirstRunTutorial(ctx); err != nil {
		return err
	}
	start, err := r.homeDir()
	if err != nil {
		return fmt.Errorf("diretório pessoal: esperado pasta inicial para escolher o catálogo: %w", err)
	}
	confirm := func(confirmCtx context.Context, root string) (config.CatalogConfig, error) {
		return r.catalog.SetDetected(confirmCtx, root, agentdir.Agents)
	}
	configured, err := r.rootChooser.ChooseCatalogRoot(ctx, start, confirm)
	if err != nil {
		return err
	}
	fmt.Fprintf(r.output, "catálogo configurado: %s\n", termtext.SingleLine(configured.CatalogPath))
	return nil
}

func (r Runner) runFirstRunTutorial(ctx context.Context) error {
	if r.firstRunTutorial == nil {
		return nil
	}
	return r.firstRunTutorial.RunFirstRunTutorial(ctx)
}

func isConfigMissing(err error) bool {
	var domainErr *config.DomainError
	return errors.As(err, &domainErr) && domainErr.Code == config.ErrorConfigMissing
}
