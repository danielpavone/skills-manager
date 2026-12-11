package folderdialog

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
)

type Dialog interface {
	Available() bool
	Choose(ctx context.Context, start string) (path string, chosen bool, err error)
}

func New(env func(string) string, lookPath func(string) (string, error), goos string, run Runner) Dialog {
	platform, ok := detectPlatform(env, goos)
	if !ok {
		return unavailableDialog{}
	}
	program, err := lookPath(platform.program)
	if err != nil {
		return unavailableDialog{}
	}
	return commandDialog{platform: platform, program: program, run: run}
}

type commandDialog struct {
	platform platformDialog
	program  string
	run      Runner
}

func (commandDialog) Available() bool {
	return true
}

func (d commandDialog) Choose(ctx context.Context, start string) (string, bool, error) {
	output, err := d.run.Run(ctx, d.program, d.platform.arguments(start))
	if err != nil {
		return "", false, fmt.Errorf("diálogo de pastas %q: esperado executar até a escolha ou o cancelamento: %w", d.program, err)
	}
	if d.platform.isCanceled(output) {
		return "", false, nil
	}
	if output.ExitCode != 0 {
		return "", false, fmt.Errorf("diálogo de pastas %q: código de saída %d, esperado 0: %s", d.program, output.ExitCode, strings.TrimSpace(output.Stderr))
	}
	return chosenFolder(d.program, output.Stdout)
}

func chosenFolder(program, stdout string) (string, bool, error) {
	path := strings.TrimRight(stdout, "\r\n")
	if !filepath.IsAbs(path) {
		return "", false, fmt.Errorf("diálogo de pastas %q: saída %q, esperado caminho absoluto de uma pasta", program, stdout)
	}
	return filepath.Clean(path), true, nil
}

type unavailableDialog struct{}

func (unavailableDialog) Available() bool {
	return false
}

func (unavailableDialog) Choose(context.Context, string) (string, bool, error) {
	return "", false, errors.New("diálogo de pastas indisponível: esperado osascript no macOS local ou zenity com DISPLAY ou WAYLAND_DISPLAY no Linux")
}
