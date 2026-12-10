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
)

func checkedAddFlags(extras []string, optionEnd int) (addFlags, error) {
	var flags addFlags
	for index, option := range extras {
		current := parseAddFlags(option)
		switch {
		case current&flagGlobal != 0:
			return 0, &UsageError{fmt.Sprintf("opção %q não suportada: o skills-manager instala somente no catálogo central; esperado opções de escopo de projeto", option)}
		case current&flagAll != 0:
			return 0, &UsageError{fmt.Sprintf("opção %q não suportada: instala para todos os agentes; esperado --skill '*'", option)}
		case index < optionEnd:
			flags |= current
		}
	}
	return flags, nil
}

func parseAddFlags(option string) addFlags {
	if strings.HasPrefix(option, "--") {
		name, _, _ := strings.Cut(option, "=")
		return longAddFlag(name)
	}
	if !strings.HasPrefix(option, "-") {
		return 0
	}
	short := option[1:]
	// The first value-taking short option consumes the rest of its token.
	if end := strings.IndexAny(short, "as"); end >= 0 {
		short = short[:end+1]
	}
	shortFlags := map[byte]addFlags{'g': flagGlobal, 'l': flagList, 's': flagSkill, 'a': flagAgent, 'y': flagYes}
	var flags addFlags
	for index := range len(short) {
		flags |= shortFlags[short[index]]
	}
	return flags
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
