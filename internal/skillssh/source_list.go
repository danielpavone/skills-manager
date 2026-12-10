package skillssh

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

type SourceSkill struct {
	Name        string
	Description string
	CatalogName string
}

func ReadSourceSkills(command InteractiveCommand, source string) ([]SourceSkill, error) {
	var output, diagnostics bytes.Buffer
	command.SetStdout(&output)
	command.SetStderr(&diagnostics)
	if err := command.Run(); err != nil {
		return nil, sourceListFailure(source, output.String(), diagnostics.String(), err)
	}
	skills := parseSourceSkillList(ansi.Strip(output.String()))
	if len(skills) == 0 {
		return nil, emptySourceSkills(source, nil)
	}
	return skills, nil
}

func sourceListFailure(source, output, diagnostics string, cause error) error {
	for _, code := range []string{"[SKILLS_NO_VALID_SKILLS]", "[SKILLS_NOTION_NO_PACKS]"} {
		if strings.Contains(output, code) || strings.Contains(diagnostics, code) {
			return emptySourceSkills(source, cause)
		}
	}
	detail := sourceDiagnosticsTail(diagnostics)
	if detail == "" {
		detail = sourceDiagnosticsTail(output)
	}
	if detail == "" {
		detail = cause.Error()
	}
	message := fmt.Sprintf(" %q: esperado listar as skills da fonte: %s", source, detail)
	if code, ok := ProcessExitCode(cause); ok {
		message = fmt.Sprintf(" %q: código de saída %d, esperado 0: %s", source, code, detail)
	}
	return &CommandError{Code: ErrorCLIFailed, message: message, cause: cause}
}

func emptySourceSkills(source string, cause error) error {
	message := fmt.Sprintf(" %q: esperado pelo menos uma skill válida na fonte", source)
	return &CommandError{Code: ErrorSourceSkillsEmpty, message: message, cause: cause}
}

func sourceDiagnosticsTail(raw string) string {
	lines := strings.Split(strings.TrimSpace(ansi.Strip(raw)), "\n")
	if len(lines) > 3 {
		lines = lines[len(lines)-3:]
	}
	return strings.Join(lines, "\n")
}
