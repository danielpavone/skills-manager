package skillssh

import (
	"fmt"
	"slices"
	"strings"

	"github.com/danielpavone/skills-manager/internal/agentdir"
)

type UsageError struct {
	message string
}

func (e *UsageError) Error() string {
	return e.message
}

type AddRequest struct {
	source    string
	extras    []string
	optionEnd int
	flags     addFlags
}

type AddMode uint8

const (
	AddInstall AddMode = iota
	AddList
	AddListForSelection
)

func ParseAddRequest(source string, extras []string) (AddRequest, error) {
	if strings.TrimSpace(source) == "" || strings.HasPrefix(source, "-") {
		return AddRequest{}, &UsageError{fmt.Sprintf("fonte %q: esperado repositório, URL ou caminho local que não comece com '-'", source)}
	}
	end := slices.Index(extras, "--")
	if end < 0 {
		end = len(extras)
	}
	flags, err := checkedAddFlags(extras, end)
	if err != nil {
		return AddRequest{}, err
	}
	return AddRequest{source: source, extras: slices.Clone(extras), optionEnd: end, flags: flags}, nil
}

func (r AddRequest) Mode() AddMode {
	switch {
	case r.flags&flagList != 0:
		return AddList
	case r.flags&flagMissingSkill != 0 || r.flags&flagSkill == 0:
		return AddListForSelection
	default:
		return AddInstall
	}
}

// SkillSelectionArgs keeps every selected name in one option token.
func SkillSelectionArgs(names []string) []string {
	args := make([]string, 0, len(names))
	for _, name := range names {
		args = append(args, "--skill="+name)
	}
	return args
}

func (r AddRequest) Arguments(directory agentdir.Directory) []string {
	args := []string{"skills", "add", r.source}
	mode := r.Mode()
	switch {
	case mode == AddList && r.flags&flagMissingSkill == 0:
		return append(args, r.extras...)
	case mode != AddInstall:
		return append(args, "--list")
	}
	args = append(args, r.extras[:r.optionEnd]...)
	if r.flags&flagAgent == 0 {
		args = append(args, "--agent", skillsAgent(directory))
	}
	if r.flags&flagYes == 0 {
		args = append(args, "-y")
	}
	return append(args, r.extras[r.optionEnd:]...)
}

func skillsAgent(directory agentdir.Directory) string {
	switch directory {
	case agentdir.Claude:
		return "claude-code"
	case agentdir.Devin:
		return "devin"
	default:
		return "codex"
	}
}
