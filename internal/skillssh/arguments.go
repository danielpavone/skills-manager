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
	source       string
	extras       []string
	optionEnd    int
	flags        addFlags
	catalogAgent string
}

var catalogAgents = map[agentdir.Directory]string{
	agentdir.Agents: "codex",
	agentdir.Claude: "claude-code",
	agentdir.Devin:  "devin",
}

func (r AddRequest) ForCatalog(directory agentdir.Directory) AddRequest {
	r.catalogAgent = catalogAgents[directory]
	return r
}

type AddMode uint8

const (
	AddInstall AddMode = iota
	AddList
	AddListForSelection
)

func ParseAddRequest(source string, extras []string) (AddRequest, error) {
	trimmed := strings.TrimSpace(source)
	if trimmed == "" || strings.HasPrefix(trimmed, "-") {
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

func (r AddRequest) Arguments() []string {
	args := []string{"skills", "add", r.source}
	switch r.Mode() {
	case AddList:
		return append(args, r.explicitListExtras()...)
	case AddListForSelection:
		return append(args, "--list")
	}
	args = append(args, r.extras[:r.optionEnd]...)
	if r.flags&flagAgent == 0 {
		args = append(args, "--agent")
		args = append(args, defaultCatalogAgents()...)
	} else if r.catalogAgent != "" && !hasExplicitAgent(r.extras[:r.optionEnd], r.catalogAgent) {
		args = append(args, "--agent="+r.catalogAgent)
	}
	if r.flags&flagYes == 0 {
		args = append(args, "-y")
	}
	return append(args, r.extras[r.optionEnd:]...)
}

func defaultCatalogAgents() []string {
	all := agentdir.All()
	agents := make([]string, 0, len(all))
	for _, directory := range all {
		agents = append(agents, catalogAgents[directory])
	}
	return agents
}

func hasExplicitAgent(extras []string, target string) bool {
	for index := 0; index < len(extras); index++ {
		option := parseAddOption(extras[index])
		if option.flags&flagAgent == 0 {
			continue
		}
		if option.inline {
			if containsCommaToken(option.value, target) {
				return true
			}
			continue
		}
		if hasFollowingAgentToken(extras[index+1:], target) {
			return true
		}
	}
	return false
}

func hasFollowingAgentToken(following []string, target string) bool {
	for _, token := range following {
		if token != "-" && strings.HasPrefix(token, "-") {
			return false
		}
		if containsCommaToken(token, target) {
			return true
		}
	}
	return false
}

func containsCommaToken(raw, target string) bool {
	for part := range strings.SplitSeq(raw, ",") {
		if strings.TrimSpace(part) == target {
			return true
		}
	}
	return false
}

func (r AddRequest) explicitListExtras() []string {
	if r.flags&flagMissingSkill == 0 {
		return r.extras
	}
	return withoutIncompleteSkillSelectors(r.extras, r.optionEnd)
}
