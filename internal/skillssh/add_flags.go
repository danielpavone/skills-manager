package skillssh

import (
	"fmt"
	"strings"
)

type addFlags uint8

const (
	flagGlobal addFlags = 1 << iota
	flagAll
	flagList
	flagSkill
	flagAgent
	flagYes
	flagMissingSkill
	flagAllAgents
)

func checkedAddFlags(extras []string, optionEnd int) (addFlags, error) {
	var flags addFlags
	for index, token := range extras {
		following := extras[min(index+1, optionEnd):optionEnd]
		current := parseAddOption(token).effectiveFlags(following)
		switch {
		case current&flagGlobal != 0:
			return 0, &UsageError{fmt.Sprintf("opção %q não suportada: o skills-manager instala somente no catálogo central; esperado opções de escopo de projeto", token)}
		case current&flagAll != 0:
			return 0, &UsageError{fmt.Sprintf("opção %q não suportada: instala para todos os agentes; esperado --skill '*'", token)}
		case index < optionEnd && current&flagAllAgents != 0:
			return 0, &UsageError{fmt.Sprintf("opção %q com valor %q não suportada: instala para todos os agentes; esperado agente explícito, como 'codex'", token, "*")}
		case index < optionEnd:
			flags |= current
		}
	}
	return flags, nil
}

type addOption struct {
	flags  addFlags
	value  string
	inline bool
}

func parseAddOption(option string) addOption {
	if strings.HasPrefix(option, "--") {
		name, value, inline := strings.Cut(option, "=")
		return addOption{flags: longAddFlag(name), value: value, inline: inline}
	}
	if !strings.HasPrefix(option, "-") {
		return addOption{}
	}
	return parseShortAddOption(option[1:])
}

func parseShortAddOption(short string) addOption {
	// The first value-taking short option consumes the rest of its token.
	var value string
	if end := strings.IndexAny(short, "as"); end >= 0 {
		short, value = short[:end+1], short[end+1:]
	}
	shortFlags := map[byte]addFlags{'g': flagGlobal, 'l': flagList, 's': flagSkill, 'a': flagAgent, 'y': flagYes}
	var flags addFlags
	for index := range len(short) {
		flags |= shortFlags[short[index]]
	}
	return addOption{flags: flags, value: strings.TrimPrefix(value, "="), inline: value != ""}
}

func (option addOption) effectiveFlags(following []string) addFlags {
	if option.flags&flagSkill != 0 && !option.hasSkillValue(following) {
		return option.flags | flagMissingSkill
	}
	if option.flags&flagAgent != 0 && option.hasAgentWildcard(following) {
		return option.flags | flagAllAgents
	}
	return option.flags
}

func (option addOption) hasSkillValue(following []string) bool {
	if option.inline {
		return strings.TrimSpace(option.value) != ""
	}
	return len(following) > 0 && strings.TrimSpace(following[0]) != "" && !strings.HasPrefix(following[0], "-")
}

func withoutIncompleteSkillSelectors(extras []string, end int) []string {
	kept := make([]string, 0, len(extras))
	for index := 0; index < end; index++ {
		token := extras[index]
		option := parseAddOption(token)
		following := extras[index+1 : end]
		if option.flags&flagSkill == 0 || option.hasSkillValue(following) {
			kept = append(kept, token)
			continue
		}
		if prefix := flagsBeforeShortSkill(token); prefix != "" {
			kept = append(kept, prefix)
		}
		if !option.inline && len(following) > 0 && strings.TrimSpace(following[0]) == "" {
			index++
		}
	}
	return append(kept, extras[end:]...)
}

func flagsBeforeShortSkill(token string) string {
	if index := strings.IndexByte(token, 's'); !strings.HasPrefix(token, "--") && index > 1 {
		return token[:index]
	}
	return ""
}

func (option addOption) hasAgentWildcard(following []string) bool {
	if option.inline {
		return containsCommaToken(option.value, "*")
	}
	for _, token := range following {
		if containsCommaToken(token, "*") {
			return true
		}
		if token != "-" && strings.HasPrefix(token, "-") {
			return false
		}
	}
	return false
}

func longAddFlag(name string) addFlags {
	switch name {
	case "--global":
		return flagGlobal
	case "--all":
		return flagAll
	case "--list":
		return flagList
	case "--skill":
		return flagSkill
	case "--agent":
		return flagAgent
	case "--yes":
		return flagYes
	default:
		return 0
	}
}
