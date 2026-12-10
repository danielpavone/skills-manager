package skillssh

import "strings"

func parseSourceSkillList(output string) []SourceSkill {
	var skills []SourceSkill
	var nameIndent int
	for _, raw := range strings.Split(output, "\n") {
		line := strings.TrimSuffix(raw, "\r")
		switch {
		case nameIndent == 0:
			nameIndent = sourceListNameIndent(line)
		case strings.HasPrefix(line, "└"), strings.HasPrefix(line, "—"):
			return skills
		default:
			skills = appendSourceSkillLine(skills, line, nameIndent)
		}
	}
	return skills
}

func sourceListNameIndent(line string) int {
	switch line {
	case "◇  Available Skills", "o  Available Skills":
		return 4
	case "◇  Available Notion packs", "o  Available Notion packs":
		return 2
	default:
		return 0
	}
}

func appendSourceSkillLine(skills []SourceSkill, line string, nameIndent int) []SourceSkill {
	if !strings.HasPrefix(line, "│") && !strings.HasPrefix(line, "|") {
		return skills
	}
	content := strings.TrimPrefix(strings.TrimPrefix(line, "│"), "|")
	value := strings.TrimLeft(content, " ")
	if value == "" {
		return skills
	}
	switch len(content) - len(value) {
	case nameIndent:
		return append(skills, SourceSkill{Name: value, CatalogName: sourceCatalogName(value)})
	case nameIndent + 2:
		if last := len(skills) - 1; last >= 0 && skills[last].Description == "" {
			skills[last].Description = value
		}
	}
	return skills
}
