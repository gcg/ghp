# AGENTS.md — ghp Engineering Guide

## Overview

**ghp** (*GitHub Pulse / Pane*, Go module `github.com/gcg/ghp`, Go 1.27) is a CWD-aware GitHub dashboard CLI/TUI built with Charm (`charm.land`), designed to sit always-visible in a terminal pane alongside your editor. It replaces an editor startup dashboard by surfacing CWD recent PRs (open/closed/merged), PRs waiting for your review across all repos, and your assigned issues (configurable repo, defaulting to the CWD git repo) via the `gh` CLI with local caching and a persistent config file.

## Repository Layout

```text
cmd/ghp/                 # Binary entrypoint
internal/
  model/                 # PR/Issue structs, dashboard sections, sort/filter, relative-time formatting
  gh/                    # Injectable `gh` CLI runner, CWD git repo detection, GitHub JSON decoding
  store/                 # Config file & local atomic response cache (issues repo, refresh rate, last-refreshed state)
  cli/                   # Cobra subcommands and non-interactive formatters (Markdown & JSON)
  tui/                   # Responsive Bubble Tea TUI, settings screen, browser open, auto-refresh ticker
docs/                    # TUI screenshots
```

## Go & Charm Conventions

- **Dependencies:** Always start with the most recent stable version when adding or picking up a dependency (Go modules, GitHub Actions, CLI tools, etc.) unless the user explicitly specifies otherwise. Use `make outdated` and `make update` to check and refresh Go dependencies.
- **Testability first:** Keep CLI entrypoints, subcommands, and `gh`/`git` execution injectable (e.g., `run(args []string, stdout, stderr io.Writer) int` and a command runner interface) and write table-driven tests using `t.TempDir()`. Never shell out to real `gh` or hit the network in unit tests.
- **GitHub & `gh` CLI contract:**
  - Fetch data exclusively through the local `gh` CLI (reusing the user's existing `gh auth` session; never manage GitHub tokens directly).
  - Core dashboard sections:
    1. **Recent PRs** — recent open, closed, and merged PRs for the CWD git repository.
    2. **Waiting for Review** — PRs awaiting the user's review across all repositories (not scoped to CWD).
    3. **Assigned Issues** — open issues assigned to the user in the configured issues repository (defaults to the CWD git repository).
- **Config & cache invariants:**
  - Persist configuration (issues repo, refresh interval, etc.) and cached GitHub responses atomically (temp file in target directory + rename).
  - Load cached results immediately on startup and refresh asynchronously in the background so the TUI is responsive from the first frame.
  - Never modify the user's repository files or root `.gitignore`.
- **TUI invariants:**
  - In-app settings screen edits and writes directly to the config file (never launch `$EDITOR`).
  - Open any PR or issue in the browser via `o`, mouse double-click, or Cmd-click (including OSC 8 hyperlinks where supported).
  - Display a live relative freshness indicator (e.g., `last refreshed 2s ago`) alongside configurable auto-refresh and manual refresh.
  - Responsive layout must work cleanly in narrow tmux panes (`width < 110` cols) and expand cleanly at `width >= 110` cols.
  - Adapt TUI colors (and any Markdown rendering) to the terminal's dark or light background.
  - **Screenshots & README (mandatory on every UI/design update):** Every time the UI or design is updated (layout, tabs, chrome, colors, modals, footer, or new views), the agent responsible for the change MUST regenerate the affected screenshots in `docs/screenshots/` (and add new ones for new views/tabs) and update `README.md` to match before considering the task complete.
  - No OS desktop notifications or background daemons.

## Verification Commands

Every PR must build cleanly and pass all tests and static checks:

```sh
go test -race ./...
go vet ./...
go build -o bin/ghp ./cmd/ghp
```

Or via `Makefile`: `make test`, `make vet`, `make build`.

## PR Policy

- **Assignee:** Every PR opened by an agent on the user's behalf must be assigned to the user (`--assignee @me`).
- One logical change per PR (one feature slice, one refactor, one bug fix). Never mix refactoring with behavior changes.
- Target under **300 changed lines**; hard limit **500** (lockfiles, generated code, snapshots, and migrations don't count; tests count and may push past the target).
- If a task exceeds the limit, split it into a sequence of PRs, each building and passing tests on its own. Propose the split plan before starting.
- Pure mechanical changes (renames, formatting, dependency bumps) can be larger in their own PR and must say so in the title.
- Exceptions require explicit user approval before writing code, the `large-pr-approved` label, no unapproved behavior changes, and a review guide in the PR description.

## Plans

- Ignore default plan folders (such as `docs/superpowers/plans/`). Use the `promptbook` skill to store implementation plans in `.promptbook/plans/` and mirror them to GitHub issues.
