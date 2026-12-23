package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/danielpavone/skills-manager/internal/app"
	"github.com/danielpavone/skills-manager/internal/catalog"
	"github.com/danielpavone/skills-manager/internal/cli"
	"github.com/danielpavone/skills-manager/internal/config"
	"github.com/danielpavone/skills-manager/internal/folderdialog"
	"github.com/danielpavone/skills-manager/internal/project"
	"github.com/danielpavone/skills-manager/internal/skillssh"
	"github.com/danielpavone/skills-manager/internal/tui"
)

var version = "dev"

func main() {
	store, err := config.NewUserJSONStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "skills-manager: %s\n", err)
		os.Exit(cli.FailureExitCode)
	}
	projectPath, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "skills-manager: não foi possível localizar o projeto atual: %s\n", err)
		os.Exit(cli.FailureExitCode)
	}
	os.Exit(runCLI(store, projectPath))
}

func runCLI(store config.JSONStore, projectPath string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runCLIWithIO(ctx, store, projectPath, os.Args[1:], os.Stdin, os.Stdout, os.Stderr)
}

func runCLIWithIO(ctx context.Context, store config.JSONStore, projectPath string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	reader := catalog.NewFilesystemReader()
	configurator := app.NewCatalogConfigurator(store, reader)
	links := project.NewFilesystemLinks()
	add := app.NewCatalogAdder(store, reader, skillssh.ExecFactory{}, projectPath, os.UserHomeDir)
	dialog := folderdialog.New(os.Getenv, exec.LookPath, runtime.GOOS, folderdialog.ExecRunner{})
	selection := tui.NewSelectionUI(stdin, stdout).
		WithCatalogAdditions(add).
		WithCatalogSwitch(configurator, dialog).
		WithFolderBrowser(catalog.NewFilesystemFolders(), os.UserHomeDir)
	manager := app.NewManageProject(store, reader, links, selection)
	runner := cli.NewRunnerWithProject(configurator, manager, projectPath, version, stdout, stderr).
		WithCatalogAdd(add, stdin).
		WithFirstRunTutorial(selection).
		WithCatalogRootChooser(selection, os.UserHomeDir)
	return runner.Run(ctx, args)
}
