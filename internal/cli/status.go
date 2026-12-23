package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/danielpavone/skills-manager/internal/project"
)

type projectInspector interface {
	InspectProject(context.Context, string) ([]project.LinkAssessment, error)
}

const statusUsage = "skills-manager status [--json]"

const helpText = `skills-manager • Gerencie as skills do projeto atual

  skills-manager                         Abra a lista e escolha o catálogo
  skills-manager config set <raiz> [--target .agents|.claude|.devin]
  skills-manager config show             Confira o catálogo e o destino
  skills-manager add <fonte> --list       Consulte uma fonte do skills.sh
  ` + addInvocation + `
  ` + statusUsage + `         Consulte os vínculos sem alterar arquivos
  skills-manager --version               Confira a versão
  skills-manager --help                  Veja esta ajuda

Na lista, use / para pesquisar e espaço para marcar.
Use + ou - para marcar ou desmarcar os resultados e u para desfazer
as mudanças pendentes. Pressione enter para revisar antes de aplicar
e ? para abrir o tutorial interativo.`

func (r Runner) runStatus(ctx context.Context, args []string) int {
	if len(args) > 1 || (len(args) == 1 && args[0] != "--json") {
		return r.writeUsage(fmt.Sprintf("opções %q inválidas, esperado %s", args, statusUsage))
	}
	inspector, ok := r.project.(projectInspector)
	if !ok {
		return r.writeError(fmt.Sprintf("projeto %T inválido, esperado serviço com InspectProject", r.project))
	}
	links, err := inspector.InspectProject(ctx, r.projectPath)
	if isConfigMissing(err) {
		return r.writeError(`catálogo "": esperado configuração criada por 'skills-manager config set <raiz>' ou escolhida na TUI`)
	}
	if err != nil {
		return r.writeError(err.Error())
	}
	return r.writeStatus(links, len(args) == 1)
}

func (r Runner) writeStatus(links []project.LinkAssessment, asJSON bool) int {
	var err error
	if asJSON {
		if links == nil {
			links = []project.LinkAssessment{}
		}
		err = json.NewEncoder(r.output).Encode(links)
	} else {
		_, err = fmt.Fprint(r.output, formatStatus(links))
	}
	if err != nil {
		return r.writeError(err.Error())
	}
	return SuccessExitCode
}

func formatStatus(links []project.LinkAssessment) string {
	var report strings.Builder
	installed, blocked := 0, 0
	for _, link := range links {
		switch link.State {
		case project.LinkInstalled:
			installed++
		case project.LinkAbsent:
		default:
			blocked++
		}
		quoted := strconv.Quote(link.Skill.Name)
		fmt.Fprintf(&report, "%-26s %s\n", quoted[1:len(quoted)-1], link.State.Label())
	}
	fmt.Fprintf(&report, "\nCatálogo %d • Instaladas %d • Disponíveis %d • Bloqueadas %d\n", len(links), installed, len(links)-installed-blocked, blocked)
	return report.String()
}
