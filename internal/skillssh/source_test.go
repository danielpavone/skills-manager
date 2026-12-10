package skillssh

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danielpavone/skills-manager/internal/agentdir"
)

type FakeAddHomeDirectory struct {
	path  string
	err   error
	calls int
}

func (f *FakeAddHomeDirectory) Lookup() (string, error) {
	f.calls++
	return f.path, f.err
}

func TestAddRequestResolvesLocalSourceFromInvocationPath(t *testing.T) {
	parent := t.TempDir()
	invocationPath := filepath.Join(parent, "project")
	sources := map[string]string{
		"./my source": filepath.Join(invocationPath, "my source"),
		"../sibling":  filepath.Join(parent, "sibling"),
		".":           invocationPath,
		"..":          parent,
	}
	for source, want := range sources {
		assertResolvedAddSource(t, source, want, invocationPath, nil)
	}
}

func TestAddRequestPreservesAbsoluteAndRemoteSources(t *testing.T) {
	for _, source := range []string{"/absolute/source", "owner/repo", "https://github.com/owner/repo", "git@host:owner/repo.git"} {
		assertResolvedAddSource(t, source, source, "", nil)
	}
}

func TestAddRequestExpandsTildeWithInjectedHome(t *testing.T) {
	home := &FakeAddHomeDirectory{path: t.TempDir()}
	assertResolvedAddSource(t, "~/my source", filepath.Join(home.path, "my source"), "", home.Lookup)
	if home.calls != 1 {
		t.Fatalf("home lookups = %d, want 1", home.calls)
	}
}

func assertResolvedAddSource(t *testing.T, source, want, invocationPath string, homeDir func() (string, error)) {
	t.Helper()
	request, err := ParseAddRequest(source, []string{"-y"})
	if err != nil {
		t.Fatal(err)
	}
	resolved, err := request.ResolveSource(invocationPath, homeDir)
	if err != nil {
		t.Fatal(err)
	}
	if got := resolved.Arguments(agentdir.Agents)[2]; got != want {
		t.Errorf("ResolveSource(%q) = %q, want %q", source, got, want)
	}
}

func TestAbsoluteAddSourceReturnsHomeLookupFailure(t *testing.T) {
	cause := errors.New("home unavailable")
	home := &FakeAddHomeDirectory{err: cause}
	_, err := absoluteAddSource("~/source", "", home.Lookup)
	if !errors.Is(err, cause) || !strings.Contains(err.Error(), `fonte local "~/source": esperado diretório HOME absoluto`) {
		t.Fatalf("error = %v, want source, expected HOME and cause %v", err, cause)
	}
}

func TestAbsoluteAddSourceRejectsNonAbsoluteBases(t *testing.T) {
	home := &FakeAddHomeDirectory{path: "relative-home"}
	_, err := absoluteAddSource("~/source", "", home.Lookup)
	if err == nil || !strings.Contains(err.Error(), `HOME "relative-home": esperado diretório HOME absoluto`) {
		t.Errorf("home error = %v, want invalid home path", err)
	}
	_, err = absoluteAddSource("./source", "relative-caller", nil)
	if err == nil || !strings.Contains(err.Error(), `invocação "relative-caller": esperado diretório de invocação absoluto`) {
		t.Errorf("invocation error = %v, want invalid invocation path", err)
	}
}
