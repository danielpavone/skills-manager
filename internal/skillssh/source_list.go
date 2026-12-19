package skillssh

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/danielpavone/skills-manager/internal/termtext"
)

type SourceSkill struct {
	Name        string
	Description string
	CatalogName string
}

const maxSourceListOutputBytes = 4 << 20

type limitedBuffer struct {
	buffer bytes.Buffer
	limit  int
}

func (b *limitedBuffer) Write(chunk []byte) (int, error) {
	remaining := b.limit - b.buffer.Len()
	if remaining > 0 {
		toWrite := chunk
		if len(toWrite) > remaining {
			toWrite = toWrite[:remaining]
		}
		_, _ = b.buffer.Write(toWrite)
	}
	return len(chunk), nil
}

func (b *limitedBuffer) String() string {
	return b.buffer.String()
}

func ReadSourceSkills(command InteractiveCommand, source string) ([]SourceSkill, error) {
	output := &limitedBuffer{limit: maxSourceListOutputBytes}
	diagnostics := &limitedBuffer{limit: maxSourceListOutputBytes}
	command.SetStdout(output)
	command.SetStderr(diagnostics)
	if err := command.Run(); err != nil {
		return nil, sourceListFailure(source, output.String(), diagnostics.String(), err)
	}
	skills := parseSourceSkillList(termtext.StripANSI(output.String()))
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
	lines := strings.Split(strings.TrimSpace(termtext.StripANSI(raw)), "\n")
	if len(lines) > 3 {
		lines = lines[len(lines)-3:]
	}
	return strings.Join(lines, "\n")
}
