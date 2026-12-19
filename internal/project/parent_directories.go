package project

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/danielpavone/skills-manager/internal/agentdir"
)

func validateLocalParents(fileSystem FileSystem, linkPath string) error {
	skillsPath := filepath.Dir(linkPath)
	for _, parent := range []string{filepath.Dir(skillsPath), skillsPath} {
		info, err := fileSystem.Lstat(parent)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return filesystemError(parent, "diretório local inspecionável", err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return parentConflictError(parent)
		}
	}
	return nil
}

func openSafeSkillsRoot(projectPath string, target agentdir.Directory, create bool) (*os.Root, error) {
	projectRoot, err := os.OpenRoot(projectPath)
	if err != nil {
		return nil, filesystemError(projectPath, "diretório raiz do projeto acessível", err)
	}
	defer projectRoot.Close()

	targetPath := filepath.Join(projectPath, string(target))
	targetRoot, err := openDirectSubdirRoot(projectRoot, string(target), targetPath, create)
	if err != nil {
		return nil, err
	}
	defer targetRoot.Close()

	skillsPath := filepath.Join(targetPath, "skills")
	return openDirectSubdirRoot(targetRoot, "skills", skillsPath, create)
}

func openDirectSubdirRoot(parent *os.Root, segment, fullPath string, create bool) (*os.Root, error) {
	info, err := statOrCreateSubdir(parent, segment, fullPath, create)
	if err != nil {
		return nil, err
	}
	child, err := parent.OpenRoot(segment)
	if err != nil {
		return nil, filesystemError(fullPath, "diretório local acessível sem redirecionamento", err)
	}
	openedInfo, err := child.Stat(".")
	if err != nil {
		_ = child.Close()
		return nil, filesystemError(fullPath, "diretório local inspecionável", err)
	}
	if !os.SameFile(info, openedInfo) {
		_ = child.Close()
		return nil, parentConflictError(fullPath)
	}
	return child, nil
}

func statOrCreateSubdir(parent *os.Root, segment, fullPath string, create bool) (os.FileInfo, error) {
	info, err := parent.Lstat(segment)
	if errors.Is(err, os.ErrNotExist) && create {
		if mkErr := parent.Mkdir(segment, 0700); mkErr != nil && !errors.Is(mkErr, os.ErrExist) {
			return nil, filesystemError(fullPath, "diretório de skills configurado criável", mkErr)
		}
		info, err = parent.Lstat(segment)
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, stateChangedError(fullPath, "diretório local existente antes da remoção")
	}
	if err != nil {
		return nil, filesystemError(fullPath, "diretório local inspecionável", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return nil, parentConflictError(fullPath)
	}
	return info, nil
}

func parentConflictError(path string) error {
	return &DomainError{
		Code:     ErrorLinkConflict,
		Value:    path,
		Expected: "diretório real do projeto, sem redirecionamento por symlink",
	}
}
