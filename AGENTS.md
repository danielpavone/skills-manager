# AGENTS.md

Go CLI/TUI that links skills from a local catalog into `.agents/skills`, `.claude/skills`, or `.devin/skills` via symlinks.

## Commands

Run from repository root:

- **Test (Go — primary gate):** `go test ./...`
- **Race & static analysis:** `go test -race ./... && go vet ./...`
- **Build binary:** `go build ./cmd/skills-manager`
- **Format Go code:** `gofmt -w .`
- **Test POSIX installer:** `sh scripts/install_test.sh`
- **Test `docs/` interactive demo (Node 22+):** `node --test scripts/demo.test.mjs`

Run `gofmt`, `go vet ./...`, and every test suite affected by your changes before finishing.

## Stack & Platform Constraints

- **Go 1.25**, pure Go (`CGO_ENABLED=0`), targeting `linux` and `darwin` (`amd64`/`arm64`). Windows support is WSL2 (Linux binary); native Windows `.exe`/PowerShell is unsupported.
- **Charm v2 modules only:** `charm.land/bubbletea/v2`, `charm.land/bubbles/v2`, `charm.land/lipgloss/v2` (and `github.com/charmbracelet/x/ansi` wrapped by `internal/termtext` and used for width truncation in `internal/tui`). Do not import legacy `github.com/charmbracelet/bubbletea` v1 packages.
- **`skills.sh` integration (`internal/skillssh`):** shells out to `npx` (requires Node.js 22.20+); Unix process-group execution uses `//go:build darwin || linux`.
- **Static site (`docs/`):** published directly by GitHub Pages from `main` with no build step.

## Architecture & Dependency Boundaries

- `cmd/skills-manager/main.go` — composition root; the only place concrete adapters are wired together.
- `internal/cli` — argument parsing, exit codes (`0` success/cancel, `1` error, `2` usage), and CLI text/`status --json` output.
- `internal/app` — use cases (`ManageProject`, `CatalogConfigurator`, `CatalogAdder`, source listing). Defines consumer interfaces.
- `internal/agentdir` — single source of truth for supported directories (`.agents`, `.claude`, `.devin`).
- `internal/config` — `config.json` schema (`CurrentSchemaVersion = 1`), validation, and atomic persistence with restricted permissions. Legacy configs missing `target_directory` default to `.agents`.
- `internal/catalog` — filesystem catalog reader (each skill is a child directory with a readable `SKILL.md`) and folder browser lister.
- `internal/project` — link inspection, change planning, conflict descriptions, and symlink mutations.
- `internal/tui` — Bubble Tea v2 interactive UI, catalog browser, and `skills.sh` add picker.
- `internal/skillssh` — `npx skills` argument validation, command execution, and output parsing.
- `internal/folderdialog` — native OS folder picker (`osascript` on local macOS, `zenity` with `DISPLAY`/`WAYLAND_DISPLAY` on Linux).
- `internal/platform`, `internal/summary` & `internal/termtext` — symlink permission translation, plain-text batch summaries, and ANSI/control-character terminal sanitization.

**Hard dependency rules:**
- Declare interfaces in the consuming package (`internal/app`, `internal/cli`); inject dependencies via constructors/parameters.
- Keep all `charm.land/*` imports strictly inside `internal/tui`; domain/use-case packages must never import `internal/tui`.
- Wrap third-party libraries and OS/process I/O behind thin project-owned interfaces.

## Code & Domain Conventions

- **Language:** Go identifiers and comments in English; user-facing CLI/TUI messages, error strings, and docs in Brazilian Portuguese (`pt-BR`).
- **Structure & size:** Keep functions small and single-purpose (split when they mix responsibilities); keep files under 500 lines; prefer early returns with at most 2 levels of indentation.
- **Types & naming:** Explicit Go types (no `any`); specific, searchable names (avoid generic `data`, `handler`, `Manager`).
- **Errors:** Include both the offending value and the expected shape/state (e.g., `fmt.Errorf("diretório de agente %q: esperado .agents, .claude ou .devin", value)`).
- **Output:** Plain text for CLI output; JSON is used only for `skills-manager status --json`.
- **Symlink safety:** Re-inspect target state immediately before mutating; never overwrite existing conflicts; removals delete only local symlinks, never catalog sources.

## Testing

- Every new function gets a unit test; every bug fix gets a regression test.
- Keep tests F.I.R.S.T (fast, independent, repeatable, self-validating, timely).
- Mock external I/O (config store, catalog reader, commands, dialogs, DOM/clipboard) using **named fake types**, not inline stubs; use `t.TempDir()` for filesystem adapters.
- Test TUI models deterministically with explicit messages and fixed window sizes (`tea.WindowSizeMsg`).
- Installer tests (`scripts/install_test.sh`) must remain isolated and never touch real user installations.

## Boundaries

- **Always:** Run `gofmt`, `go vet ./...`, and relevant test commands before completing work; follow `.agents/skills/` procedures when explicitly invoked.
- **Ask first:** Before adding third-party Go dependencies (`go.mod`), bumping config `schema_version`, changing CLI flags/exit codes, or editing `.goreleaser.yml` / `.github/workflows/release.yml`.
- **Never:** Import `charm.land/*` outside `internal/tui`; break `CGO_ENABLED=0` or Linux/macOS builds; allow non-HTTPS downloads in `scripts/install.sh` outside `SKILLS_MANAGER_TEST_MODE=1`; overwrite symlink conflicts; create a duplicate `GEMINI.md` alongside this file.

## References

- User documentation & keybindings: `README.md`
- CI & release definitions: `.github/workflows/ci.yml`, `.github/workflows/release.yml`, `.github/workflows/release-please.yml`, `.goreleaser.yml`, `release-please-config.json`
- Project workflow skills (PRD, TechSpec, tasks, QA, review): `.agents/skills/`
