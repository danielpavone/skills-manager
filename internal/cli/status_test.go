package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/danielpavone/skills-manager/internal/app"
	"github.com/danielpavone/skills-manager/internal/catalog"
	"github.com/danielpavone/skills-manager/internal/config"
	"github.com/danielpavone/skills-manager/internal/project"
)

type FakeInspector struct {
	FakeProjectUseCase
	links       []project.LinkAssessment
	inspections int
}

func (f *FakeInspector) InspectProject(_ context.Context, path string) ([]project.LinkAssessment, error) {
	f.projectPath = path
	f.inspections++
	return f.links, f.err
}

func TestHelpAndInvalidStatusNeedNoCatalog(t *testing.T) {
	var out, stderr bytes.Buffer
	inspector := &FakeInspector{}
	runner := NewRunner(app.CatalogConfigurator{}, "dev", &out, &stderr, inspector)
	for _, arg := range []string{"-h", "--help", "help"} {
		out.Reset()
		if runner.Run(t.Context(), []string{arg}) != 0 || !strings.Contains(out.String(), statusUsage) || !strings.Contains(out.String(), "? para abrir o tutorial interativo") || stderr.Len() != 0 {
			t.Fatalf("%s: stdout=%q stderr=%q, expected status usage and tutorial hint", arg, out.String(), stderr.String())
		}
	}
	if runner.Run(t.Context(), []string{"status", "--bad"}) != 2 || !strings.Contains(stderr.String(), "--bad") || inspector.inspections != 0 {
		t.Fatalf("stderr=%q calls=%d, expected invalid option before inspection", stderr.String(), inspector.inspections)
	}
}

func TestStatusReportsLinksWithoutOpeningSession(t *testing.T) {
	var out, stderr bytes.Buffer
	inspector := &FakeInspector{links: []project.LinkAssessment{
		{Skill: catalog.Skill{Name: "tdd"}, State: project.LinkInstalled},
		{Skill: catalog.Skill{Name: "review"}, State: project.LinkAbsent},
		{Skill: catalog.Skill{Name: "old\nname"}, State: project.LinkBroken},
	}}
	runner := NewRunnerWithProject(app.CatalogConfigurator{}, inspector, "/project", "dev", &out, &stderr)
	if runner.Run(t.Context(), []string{"status"}) != 0 || inspector.callCount != 0 || inspector.projectPath != "/project" {
		t.Fatalf("inspector=%+v, expected only read of /project", inspector)
	}
	for _, part := range []string{"tdd", "disponível", `old\nname`, "link quebrado", "Catálogo 3 • Instaladas 1 • Disponíveis 1 • Bloqueadas 1"} {
		if !strings.Contains(out.String(), part) {
			t.Fatalf("report %q missing %q", out.String(), part)
		}
	}
}

func TestStatusJSONRoundTrip(t *testing.T) {
	var out, stderr bytes.Buffer
	inspector := &FakeInspector{links: []project.LinkAssessment{{Skill: catalog.Skill{Name: "tdd"}, State: project.LinkConflict, LinkPath: "/test"}}}
	runner := NewRunner(app.CatalogConfigurator{}, "dev", &out, &stderr, inspector)
	code := runner.Run(t.Context(), []string{"status", "--json"})
	var actual []project.LinkAssessment
	if code != 0 || json.Unmarshal(out.Bytes(), &actual) != nil || !reflect.DeepEqual(actual, inspector.links) {
		t.Fatalf("stdout=%q stderr=%q, expected links as JSON", out.String(), stderr.String())
	}
}

func TestStatusJSONEncodesNilLinksAsEmptyArray(t *testing.T) {
	var out, stderr bytes.Buffer
	inspector := &FakeInspector{}
	runner := NewRunner(app.CatalogConfigurator{}, "dev", &out, &stderr, inspector)
	if code := runner.Run(t.Context(), []string{"status", "--json"}); code != 0 || strings.TrimSpace(out.String()) != "[]" {
		t.Fatalf("code=%d stdout=%q stderr=%q, want []", code, out.String(), stderr.String())
	}
}

func TestStatusMissingCatalogSkipsChooser(t *testing.T) {
	var out, stderr bytes.Buffer
	chooser := &FakeCatalogRootChooser{}
	inspector := &FakeInspector{}
	inspector.err = &config.DomainError{Code: config.ErrorConfigMissing}
	runner := NewRunner(app.CatalogConfigurator{}, "dev", &out, &stderr, inspector).WithCatalogRootChooser(chooser, nil)
	if runner.Run(t.Context(), []string{"status", "--json"}) != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), "config set") || len(chooser.starts) > 0 {
		t.Fatalf("stdout=%q stderr=%q, expected setup hint only", out.String(), stderr.String())
	}
}
