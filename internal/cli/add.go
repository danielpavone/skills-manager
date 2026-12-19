package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/danielpavone/skills-manager/internal/app"
	"github.com/danielpavone/skills-manager/internal/skillssh"
	"github.com/danielpavone/skills-manager/internal/termtext"
)

const addInvocation = "skills-manager add <fonte> --skill <nome...> [opções do skills.sh]"

type CatalogAddUseCase interface {
	Prepare(ctx context.Context, source string, extraArgs []string) (app.PreparedCatalogAdd, error)
	Finish(ctx context.Context, prepared app.PreparedCatalogAdd, runErr error) (app.CatalogAddResult, error)
}

func (r Runner) WithCatalogAdd(add CatalogAddUseCase, input io.Reader) Runner {
	r.catalogAdd = add
	r.input = input
	return r
}

func (r Runner) runAdd(ctx context.Context, args []string) int {
	if r.catalogAdd == nil {
		return r.writeError("comando \"add\" indisponível: esperado caso de uso de adição ao catálogo configurado")
	}
	if len(args) == 0 {
		args = []string{""}
	}
	prepared, err := r.catalogAdd.Prepare(ctx, args[0], args[1:])
	if err != nil {
		return r.writeAddError(err)
	}
	return r.executeCatalogAdd(ctx, prepared)
}

func (r Runner) executeCatalogAdd(ctx context.Context, prepared app.PreparedCatalogAdd) int {
	command := prepared.Command
	command.SetStdin(r.input)
	command.SetStdout(r.output)
	command.SetStderr(r.errorOutput)
	result, err := r.catalogAdd.Finish(ctx, prepared, command.Run())
	if err != nil {
		return r.writeAddProcessError(result.Mode, err)
	}
	return r.writeAddResult(result)
}

func (r Runner) writeAddProcessError(mode skillssh.AddMode, err error) int {
	failure := r.writeError(err.Error())
	if code, ok := skillssh.ProcessExitCode(err); mode == skillssh.AddList && ok && code > 0 {
		return code
	}
	return failure
}

func (r Runner) writeAddError(err error) int {
	var usage *skillssh.UsageError
	if errors.As(err, &usage) {
		fmt.Fprintf(r.errorOutput, "skills-manager: %s\n", err)
		return r.writeUsage("uso: " + addInvocation)
	}
	return r.writeError(err.Error())
}

func (r Runner) writeAddResult(result app.CatalogAddResult) int {
	switch result.Mode {
	case skillssh.AddList:
		return SuccessExitCode
	case skillssh.AddListForSelection:
		fmt.Fprintln(r.errorOutput, "skills-manager: informe --skill <nome...> (ou --skill '*') para instalar no catálogo")
		return r.writeUsage("uso: " + addInvocation)
	}
	if len(result.AddedSkillNames) == 0 {
		fmt.Fprintf(r.output, "nenhuma skill nova no catálogo %s\n", termtext.SingleLine(result.CatalogPath))
		return SuccessExitCode
	}
	names := make([]string, 0, len(result.AddedSkillNames))
	for _, name := range result.AddedSkillNames {
		names = append(names, termtext.SingleLine(name))
	}
	fmt.Fprintf(r.output, "skills adicionadas ao catálogo %s: %s\n", termtext.SingleLine(result.CatalogPath), strings.Join(names, ", "))
	return SuccessExitCode
}
