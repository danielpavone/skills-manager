package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/danielpavone/skills-manager/internal/cli"
	"github.com/danielpavone/skills-manager/internal/config"
)

func TestCompiledCLIConfiguresAndShowsCatalog(t *testing.T) {
	binaryPath := buildTestCLI(t)
	rootPath, catalogPath := createCommandCatalog(t)
	configRoot := t.TempDir()
	runTestCLI(t, binaryPath, configRoot, "config", "set", rootPath)
	output := runTestCLI(t, binaryPath, configRoot, "config", "show")
	if !strings.Contains(output, "catálogo: "+catalogPath) || !strings.Contains(output, "destino: .agents/skills") {
		t.Fatalf("config show output = %q, want catalog and default target", output)
	}
	settings := filepath.Join(configRoot, "skills-manager", "config.json")
	if runtime.GOOS == "darwin" {
		settings = filepath.Join(configRoot, "Library", "Application Support", "skills-manager", "config.json")
	}
	if _, err := os.Stat(settings); err != nil {
		t.Fatalf("isolated config %q: %v, want temporary file", settings, err)
	}
}

func TestRunCLIWithIOHandlesVersionConfigStatusAndUsage(t *testing.T) {
	rootPath, catalogPath := createCommandCatalog(t)
	projectPath := t.TempDir()
	store := config.NewJSONStore(filepath.Join(t.TempDir(), "settings"))

	var stdout, stderr bytes.Buffer
	if code := runCLIWithIO(context.Background(), store, projectPath, []string{"--version"}, strings.NewReader(""), &stdout, &stderr); code != cli.SuccessExitCode || strings.TrimSpace(stdout.String()) != version {
		t.Fatalf("--version code=%d stdout=%q stderr=%q, want 0 and %q", code, stdout.String(), stderr.String(), version)
	}

	stdout.Reset()
	if code := runCLIWithIO(context.Background(), store, projectPath, []string{"config", "set", rootPath}, strings.NewReader(""), &stdout, &stderr); code != cli.SuccessExitCode || !strings.Contains(stdout.String(), catalogPath) {
		t.Fatalf("config set code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}

	stdout.Reset()
	if code := runCLIWithIO(context.Background(), store, projectPath, []string{"status", "--json"}, strings.NewReader(""), &stdout, &stderr); code != cli.SuccessExitCode || !strings.Contains(stdout.String(), `"tdd"`) {
		t.Fatalf("status --json code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}

	stderr.Reset()
	if code := runCLIWithIO(context.Background(), store, projectPath, []string{"unknown-cmd"}, strings.NewReader(""), &stdout, &stderr); code != cli.UsageExitCode {
		t.Fatalf("unknown command code=%d, want %d", code, cli.UsageExitCode)
	}
}

func TestRunCLIWithIOOpensFirstRunTutorialWhenConfigIsMissing(t *testing.T) {
	t.Run("cancel tutorial with q exits cleanly before chooser", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		projectPath := t.TempDir()
		store := config.NewJSONStore(filepath.Join(t.TempDir(), "settings"))
		stdout := newNotifiedBuffer()
		stderr := newNotifiedBuffer()
		input := &steppedTerminalInput{
			ctx:    ctx,
			stdout: stdout,
			turns: []inputTurn{
				{waitNeedle: "\x1b[?1049h", waitCount: 1, send: "q"},
			},
		}

		exitCode := runCLIWithIO(ctx, store, projectPath, nil, input, stdout, stderr)

		output := stdout.String()
		errOutput := stderr.String()
		if exitCode != cli.SuccessExitCode || errOutput != "" {
			t.Fatalf("exitCode=%d stderr=%q, want 0 and empty stderr", exitCode, errOutput)
		}
		if got := strings.Count(output, "\x1b[?1049h"); got != 1 {
			t.Fatalf("alt-screen count = %d, want 1 (tutorial only); stdout=%q", got, output)
		}
		if !strings.Contains(output, "operação cancelada") {
			t.Fatalf("stdout=%q, want cancellation message", output)
		}
		var domainErr *config.DomainError
		if _, err := store.Load(context.Background()); !errors.As(err, &domainErr) || domainErr.Code != config.ErrorConfigMissing {
			t.Fatalf("store.Load() error = %v, want config_missing", err)
		}
	})

	t.Run("skip tutorial with s proceeds to catalog chooser", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		projectPath := t.TempDir()
		store := config.NewJSONStore(filepath.Join(t.TempDir(), "settings"))
		stdout := newNotifiedBuffer()
		stderr := newNotifiedBuffer()
		input := &steppedTerminalInput{
			ctx:    ctx,
			stdout: stdout,
			turns: []inputTurn{
				{waitNeedle: "\x1b[?1049h", waitCount: 1, send: "s"},
				{waitNeedle: "\x1b[?1049h", waitCount: 2, send: "\x03"},
			},
		}

		exitCode := runCLIWithIO(ctx, store, projectPath, nil, input, stdout, stderr)

		output := stdout.String()
		errOutput := stderr.String()
		if exitCode != cli.SuccessExitCode || errOutput != "" {
			t.Fatalf("exitCode=%d stderr=%q, want 0 and empty stderr", exitCode, errOutput)
		}
		if got := strings.Count(output, "\x1b[?1049h"); got != 2 {
			t.Fatalf("alt-screen count = %d, want 2 (tutorial then catalog chooser); stdout=%q", got, output)
		}
		if !strings.Contains(output, "operação cancelada") {
			t.Fatalf("stdout=%q, want cancellation message", output)
		}
	})
}

type inputTurn struct {
	waitNeedle string
	waitCount  int
	send       string
}

type steppedTerminalInput struct {
	ctx    context.Context
	stdout *notifiedBuffer
	turns  []inputTurn

	mu      sync.Mutex
	index   int
	needEOF bool
}

func (r *steppedTerminalInput) Read(p []byte) (int, error) {
	r.mu.Lock()
	if r.needEOF {
		r.needEOF = false
		r.mu.Unlock()
		return 0, io.EOF
	}
	if r.index >= len(r.turns) {
		r.mu.Unlock()
		return 0, io.EOF
	}
	turn := r.turns[r.index]
	r.index++
	r.mu.Unlock()

	if !waitForBufferCount(r.ctx, r.stdout, turn.waitNeedle, turn.waitCount) {
		return 0, io.EOF
	}
	r.mu.Lock()
	r.needEOF = true
	r.mu.Unlock()
	return copy(p, turn.send), nil
}

type notifiedBuffer struct {
	mu      sync.Mutex
	buf     bytes.Buffer
	updated chan struct{}
}

func newNotifiedBuffer() *notifiedBuffer {
	return &notifiedBuffer{updated: make(chan struct{}, 1)}
}

func (b *notifiedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	n, err := b.buf.Write(p)
	b.mu.Unlock()
	select {
	case b.updated <- struct{}{}:
	default:
	}
	return n, err
}

func (b *notifiedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func waitForBufferCount(ctx context.Context, buf *notifiedBuffer, needle string, want int) bool {
	for strings.Count(buf.String(), needle) < want {
		select {
		case <-ctx.Done():
			return false
		case <-buf.updated:
		}
	}
	return true
}

func buildTestCLI(t *testing.T) string {
	t.Helper()
	binaryPath := filepath.Join(t.TempDir(), "skills-manager")
	build := exec.Command("go", "build", "-buildvcs=false", "-o", binaryPath, ".")
	build.Dir = "."
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build error = %v\n%s", err, output)
	}
	return binaryPath
}

func createCommandCatalog(t *testing.T) (string, string) {
	t.Helper()
	rootPath := t.TempDir()
	catalogPath := filepath.Join(rootPath, ".agents", "skills")
	if err := os.MkdirAll(filepath.Join(catalogPath, "tdd"), 0700); err != nil {
		t.Fatalf("Mkdir() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(catalogPath, "tdd", "SKILL.md"), []byte("# tdd"), 0600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	return rootPath, catalogPath
}

func runTestCLI(t *testing.T, binaryPath, configRoot string, args ...string) string {
	t.Helper()
	command := exec.Command(binaryPath, args...)
	command.Env = isolatedEnvironment(configRoot)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("CLI %v error = %v\n%s", args, err, output)
	}
	return string(output)
}

func isolatedEnvironment(configRoot string) []string {
	environment := os.Environ()
	return append(environment, "HOME="+configRoot, "XDG_CONFIG_HOME="+configRoot)
}
