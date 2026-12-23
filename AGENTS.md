# AGENTS.md

Go 1.25 CLI/TUI that symlinks skills from a local catalog into `.agents/skills`, `.claude/skills`, or `.devin/skills`.

## Verification Gates

Run from repository root before finishing (matches `.github/workflows/ci.yml` on Linux and macOS):

```sh
gofmt -w . && test -z "$(gofmt -l .)"
go vet ./...
go test -race ./...
CGO_ENABLED=0 go build ./cmd/skills-manager
```

When touching the corresponding areas, also run:
- Installer (`scripts/install.sh`): `sh scripts/install_test.sh` (must stay isolated from real user installs)
- Static site (`docs/`, published directly by GitHub Pages from `main`, no build step): `node --test scripts/demo.test.mjs` (Node 22+)

## Architecture Invariants

- **Composition root:** `cmd/skills-manager/main.go` is the only place concrete adapters are wired together.
- **Dependency direction:** Declare interfaces in consuming packages (`internal/app`, `internal/cli`) and inject dependencies via constructors/builders. Wrap third-party libraries and OS/process I/O behind thin project-owned interfaces.
- **TUI isolation:** All `charm.land/*` imports live strictly in `internal/tui`. Domain and use-case packages never import `internal/tui`.
- **Supported targets:** `internal/agentdir` is the single source of truth for `.agents`, `.claude`, and `.devin`.
- **First-run onboarding:** On `config_missing`, `internal/cli.Runner` runs optional `FirstRunTutorial` (100% in-memory, zero disk I/O) before `ChooseCatalogRoot`. Keep both optional so unit tests and callers remain decoupled.
- **CLI contract:** Exit codes are `0` (success or explicit cancel), `1` (runtime/config error), `2` (usage error). Plain text on stdout; JSON is used only for `skills-manager status --json`.

## Non-Obvious Gotchas

- **Charm v2 API only:** Use `charm.land/bubbletea/v2`, `charm.land/bubbles/v2`, `charm.land/lipgloss/v2`, and `github.com/charmbracelet/x/ansi` (via `internal/termtext` or width truncation in `internal/tui`). Use v2 types (`tea.KeyPressMsg`, `tea.NewView`), never legacy v1 `github.com/charmbracelet/bubbletea` or `tea.KeyMsg`.
- **Bubble Tea v2 + `cancelreader` test race:** Passing an open `*os.File` (e.g., `os.Pipe()`) to `tea.WithInput` triggers an upstream `muesli/cancelreader` `kqueue`/`epoll` shutdown race under `go test -race` if the pipe stays open when a program exits—especially across sequential TUI programs. In tests, use a non-`*os.File` `io.Reader` that returns `io.EOF` between sessions, or close the pipe writer right after the last keystroke.
- **Strict config schema:** `internal/config` decodes with `DisallowUnknownFields`, persists atomically (`0700` dir / `0600` file), and keeps `CurrentSchemaVersion = 1`. Legacy configs missing `target_directory` must continue defaulting to `.agents`.
- **Symlink safety:** Re-inspect target state immediately before mutating; never overwrite existing conflicts; removals delete only local symlinks, never catalog sources.
- **Terminal sanitization:** Pass untrusted paths, skill names, and CLI arguments through `internal/termtext` (`SingleLine`/`MultiLine`) before printing or rendering.
- **Platform constraints:** Pure Go (`CGO_ENABLED=0`) targeting `linux` and `darwin` (`amd64`/`arm64`); Windows is supported only via WSL2. `internal/skillssh` shells out to `npx` (Node 22.20+) with `//go:build darwin || linux`; `internal/folderdialog` uses `osascript` (local macOS) or `zenity` (`DISPLAY`/`WAYLAND_DISPLAY` on Linux).

## Code & Testing Conventions

- **Language:** Go identifiers and comments in English; all user-facing CLI/TUI copy, errors, and docs in Brazilian Portuguese (`pt-BR`).
- **Errors:** State both the offending value and the expected shape/state (e.g., `fmt.Errorf("diretório de agente %q: esperado .agents, .claude ou .devin", value)`).
- **Shape & types:** Keep Go files under 500 lines, prefer early returns (≤ 2 indentation levels), and use explicit types (no `any`).
- **Tests:** Cover new behavior with unit tests and bug fixes with regression tests. Mock external I/O with **named fake types** (no inline stubs) and use `t.TempDir()` for filesystem adapters. Test TUI models deterministically with explicit messages and fixed `tea.WindowSizeMsg`.
- **Commits:** Use Conventional Commits (`feat:`, `fix:`, `test:`, `docs:`)—Release Please derives `CHANGELOG.md` and version bumps from them on `main`.

## Boundaries

- **Ask first:** Adding Go dependencies (`go.mod`), bumping `config.CurrentSchemaVersion`, changing CLI commands/flags/exit codes, or editing `.goreleaser.yml` / `.github/workflows/release.yml`.
- **Never:** Import `charm.land/*` outside `internal/tui`; break `CGO_ENABLED=0` or Linux/macOS builds; allow non-HTTPS downloads in `scripts/install.sh` outside `SKILLS_MANAGER_TEST_MODE=1`; overwrite symlink conflicts; create a duplicate `GEMINI.md` alongside this file.

## Progressive Disclosure

Read only when relevant to your task:
- User docs & keybindings: `README.md`
- CI & release automation: `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `.github/workflows/release-please.yml`, `.goreleaser.yml`, `release-please-config.json`
- Project workflow skills (PRD → TechSpec → tasks → QA → review): `.agents/skills/` (follow when explicitly invoked)
