package agentdir

import (
	"fmt"
	"path/filepath"
	"strings"
)

type Directory string

const (
	Agents Directory = ".agents"
	Claude Directory = ".claude"
	Devin  Directory = ".devin"
)

const SkillsSubdir = "skills"

func All() []Directory {
	return []Directory{Agents, Claude, Devin}
}

func Parse(value string) (Directory, error) {
	directory := Directory(value)
	if directory == Agents || directory == Claude || directory == Devin {
		return directory, nil
	}
	return "", fmt.Errorf("diretório de agente %q: esperado %s", value, FormatList())
}

func SkillsPath(root string, directory Directory) string {
	return filepath.Join(root, string(directory), SkillsSubdir)
}

func RelativeSkillsPath(directory Directory) string {
	return string(directory) + "/" + SkillsSubdir
}

func FromSkillsPath(path string) (Directory, error) {
	cleaned := filepath.Clean(path)
	if filepath.Base(cleaned) != SkillsSubdir {
		return "", fmt.Errorf("caminho de skills %q: esperado %s", path, FormatSkillsPaths("<raiz>"))
	}
	return Parse(filepath.Base(filepath.Dir(cleaned)))
}

func FormatList() string {
	return formatDirectories(All(), "", ", ", " ou ")
}

func FormatPipe() string {
	return formatDirectories(All(), "", "|", "|")
}

func FormatSkillsPaths(prefix string) string {
	base := ""
	if prefix != "" {
		base = prefix + "/"
	}
	all := All()
	parts := make([]string, 0, len(all))
	for _, directory := range all {
		parts = append(parts, base+RelativeSkillsPath(directory))
	}
	return joinPortuguese(parts)
}

func formatDirectories(directories []Directory, suffix, sep, lastSep string) string {
	parts := make([]string, 0, len(directories))
	for _, directory := range directories {
		parts = append(parts, string(directory)+suffix)
	}
	if sep == lastSep {
		return strings.Join(parts, sep)
	}
	return joinPortuguese(parts)
}

func joinPortuguese(parts []string) string {
	if len(parts) <= 1 {
		return strings.Join(parts, "")
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " ou " + parts[len(parts)-1]
}
