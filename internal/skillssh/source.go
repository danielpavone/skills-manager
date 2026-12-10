package skillssh

import (
	"fmt"
	"path/filepath"
	"strings"
)

func (r AddRequest) ResolveSource(invocationPath string, homeDir func() (string, error)) (AddRequest, error) {
	source, err := absoluteAddSource(r.source, invocationPath, homeDir)
	if err != nil {
		return AddRequest{}, err
	}
	r.source = source
	return r, nil
}

func absoluteAddSource(source, invocationPath string, homeDir func() (string, error)) (string, error) {
	if strings.HasPrefix(source, "~/") {
		return expandAddSourceHome(source, homeDir)
	}
	isRelativePath := source == "." || source == ".." || strings.HasPrefix(source, "./") || strings.HasPrefix(source, "../")
	if !isRelativePath {
		return source, nil
	}
	if !filepath.IsAbs(invocationPath) {
		return "", fmt.Errorf("fonte local %q com diretório de invocação %q: esperado diretório de invocação absoluto", source, invocationPath)
	}
	return filepath.Join(invocationPath, source), nil
}

func expandAddSourceHome(source string, homeDir func() (string, error)) (string, error) {
	home, err := homeDir()
	if err != nil {
		return "", fmt.Errorf("fonte local %q: esperado diretório HOME absoluto: %w", source, err)
	}
	if !filepath.IsAbs(home) {
		return "", fmt.Errorf("fonte local %q com HOME %q: esperado diretório HOME absoluto", source, home)
	}
	return filepath.Join(home, strings.TrimPrefix(source, "~/")), nil
}
