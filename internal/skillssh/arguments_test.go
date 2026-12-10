package skillssh

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/danielpavone/skills-manager/internal/agentdir"
)

func TestAddRequestUsesCatalogAgent(t *testing.T) {
	for directory, agent := range map[agentdir.Directory]string{
		agentdir.Agents: "codex", agentdir.Claude: "claude-code", agentdir.Devin: "devin",
	} {
		request, err := ParseAddRequest("./source with spaces", []string{"--skill", "golang", "-y"})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"skills", "add", "./source with spaces", "--skill", "golang", "-y", "--agent", agent}
		if got := request.Arguments(directory); !slices.Equal(got, want) {
			t.Errorf("Arguments(%q) = %q, want %q", directory, got, want)
		}
	}
}

func TestAddRequestPreservesExplicitAgent(t *testing.T) {
	options := [][]string{{"-a", "devin"}, {"--agent", "devin"}, {"--agent=devin"}, {"-yadevin"}}
	for _, extra := range options {
		extras := append(extra, "--copy", "-s", "golang")
		request, err := ParseAddRequest("owner/repo", extras)
		if err != nil {
			t.Fatal(err)
		}
		want := append([]string{"skills", "add", "owner/repo"}, extras...)
		if extra[0] != "-yadevin" {
			want = append(want, "-y")
		}
		if got := request.Arguments(agentdir.Agents); !slices.Equal(got, want) {
			t.Errorf("Arguments() = %q, want %q", got, want)
		}
	}
}

func TestAddRequestAcceptsSkillAndYesForms(t *testing.T) {
	for _, extras := range [][]string{{"--skill=x"}, {"-sx"}, {"--skill", "x", "y"}, {"-ysx"}, {"--yes", "-sx"}} {
		want := append([]string{"skills", "add", "owner/repo"}, extras...)
		want = append(want, "--agent", "codex")
		if !slices.Contains(extras, "--yes") && !slices.Contains(extras, "-ysx") {
			want = append(want, "-y")
		}
		assertAddArguments(t, extras, AddInstall, want)
	}
}

func TestAddRequestPreservesListMode(t *testing.T) {
	base := []string{"skills", "add", "owner/repo"}
	assertAddArguments(t, []string{"--copy", "-y"}, AddListForSelection, append(slices.Clone(base), "--list"))
	assertAddArguments(t, []string{"-l"}, AddList, append(slices.Clone(base), "-l"))
	assertAddArguments(t, []string{"--list", "-sx"}, AddList, append(slices.Clone(base), "--list", "-sx"))
}

func TestAddRequestKeepsGeneratedOptionsBeforeTerminator(t *testing.T) {
	assertAddArguments(t, []string{"--skill", "x", "--", "-y"}, AddInstall,
		[]string{"skills", "add", "owner/repo", "--skill", "x", "--agent", "codex", "-y", "--", "-y"})
}

func TestAddRequestRejectsAllOption(t *testing.T) {
	for _, option := range []string{"--all", "--all=true"} {
		_, err := ParseAddRequest("owner/repo", []string{"--skill", "*", option})
		assertUsageError(t, err, option)
	}
}

func assertAddArguments(t *testing.T, extras []string, mode AddMode, want []string) {
	t.Helper()
	request, err := ParseAddRequest("owner/repo", extras)
	if err != nil {
		t.Fatal(err)
	}
	if got := request.Arguments(agentdir.Agents); request.Mode() != mode || !slices.Equal(got, want) {
		t.Errorf("extras %q: mode = %v, args = %q; want %v, %q", extras, request.Mode(), got, mode, want)
	}
}

func TestAddRequestRejectsInvalidSource(t *testing.T) {
	for _, source := range []string{"", "  ", "-y"} {
		_, err := ParseAddRequest(source, nil)
		assertUsageError(t, err, source)
	}
}

func TestAddRequestRejectsGlobalOption(t *testing.T) {
	for _, option := range []string{"-g", "--global", "--global=false", "-yg"} {
		_, err := ParseAddRequest("owner/repo", []string{"--copy", option})
		assertUsageError(t, err, option)
	}
}

func assertUsageError(t *testing.T, err error, offending string) {
	t.Helper()
	var usage *UsageError
	if !errors.As(err, &usage) || !strings.Contains(err.Error(), `"`+offending+`"`) || !strings.Contains(err.Error(), "esperado") {
		t.Fatalf("error = %v, want usage error for %q", err, offending)
	}
}
