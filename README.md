# GitHub Pulse (`ghp`)

**GitHub Pulse** (`ghp`) is a CWD-aware GitHub dashboard CLI and TUI built with Charm (`charm.land`), designed to sit always-visible in a terminal pane alongside your editor. It surfaces CWD recent pull requests (open, draft, merged, closed, with review & CI check badges), pull requests waiting for your review across all repositories, your assigned issues, and a GitHub Notifications Inbox tab with live PR/issue state icons and Inbox Zero triage via the `gh` CLI with local caching and a persistent config file.

### Dark Mode

![GitHub Pulse TUI — Dark Mode](docs/screenshots/tui-dark.png)

### Light Mode

![GitHub Pulse TUI — Light Mode](docs/screenshots/tui-light.png)

> GitHub Pulse uses your terminal or tmux ANSI 0–15 palette and contrast-adjusted GitHub label colors, so it adapts automatically to dark and light themes.

### Notifications Inbox

![GitHub Pulse TUI — Notifications Inbox](docs/screenshots/tui-inbox-dark.png)

### Settings Modal

![GitHub Pulse TUI — Settings Modal](docs/screenshots/tui-settings-dark.png)

### Narrow tmux Pane

<img src="docs/screenshots/tui-narrow-dark.png" alt="GitHub Pulse TUI — Narrow Pane" width="600" />

### Short Pane

![GitHub Pulse TUI — Short Pane](docs/screenshots/tui-short-dark.png)

> When the pane is too short for everything, all sections stay visible and scroll individually: `j`/`k` moves through them, the mouse wheel scrolls the section under the pointer, and the header shows the visible range (e.g. `4-5/5`).

---

## Requirements

- **GitHub CLI (`gh`):** Must be installed and authenticated (`gh auth login`). For the Notifications Inbox tab, ensure the `notifications` scope is enabled (`gh auth refresh -s notifications`).
- **Terminal:** UTF-8 compatible TTY with minimum dimensions of **40 columns by 10 rows** (recommended `>= 110` columns for expanded layout).

---

## Installation

### Via Homebrew (macOS / Linux)

```sh
brew install gcg/tap/ghp
```

### Via Go Install

```sh
go install github.com/gcg/ghp/cmd/ghp@latest
```

### From GitHub Releases

Download the pre-compiled binary for your architecture directly from the [GitHub Releases](https://github.com/gcg/ghp/releases) page.

---

## Quick Start

Launch the interactive TUI dashboard in your current working directory:

```sh
ghp
```

### Non-Interactive & CLI Flags

- **Plain Text Output:**
  ```sh
  ghp --plain
  ```
- **JSON Output:**
  ```sh
  ghp --json
  ```
- **Use cached snapshot without automatic background refresh:**
  ```sh
  ghp --no-refresh
  ```
- **Specify Custom Target Repository Directory:**
  ```sh
  ghp -C /path/to/repo
  ```
- **Check Version:**
  ```sh
  ghp --version
  ```

---

## Configuration

`ghp` stores its persistent configuration file via `os.UserConfigDir()`:
- **macOS:** `~/Library/Application Support/ghp/config.yaml`
- **Linux:** `~/.config/ghp/config.yaml`

### Default Settings & Structure:
```yaml
refresh_interval: 5m
max_items: 50   # per dashboard section, up to 50
repos:
  org/app:
    issues_repo: org/issues
```

You can edit settings directly inside the TUI via the in-app settings screen (`s` or `,`) without editing files manually.

---

## Keyboard Shortcuts

| Key | Action |
| :--- | :--- |
| `Tab` / `1` / `2` | Switch between **Dashboard** and **Inbox** tabs (or click tab in top border) |
| `j` / `Down` | Move selection down |
| `k` / `Up` | Move selection up |
| `g` / `Home` | Jump to top |
| `G` / `End` | Jump to bottom |
| `PgUp` / `PgDn` | Page up / Page down |
| `o` / `Enter` | Open selected item in browser (on **Inbox**, also auto-marks thread **Done**) |
| `d` | Mark selected notification **Done** (**Inbox** tab) |
| `m` | Mark selected notification **Read** (**Inbox** tab) |
| `r` | Manual refresh |
| `s` / `,` | Open in-app settings screen |
| `a` | Open About modal |
| `q` / `Ctrl+C` | Quit |

*Note:* You can also open PRs and issues via mouse double-click or Cmd-click (including OSC 8 hyperlinks where supported by your terminal).

---

## Terminal Compatibility

- **Dark & Light Themes:** Automatically adapts TUI colors and label contrast to your terminal's dark or light background.
- **Color Support:** Fully respects standard `NO_COLOR` environment variables and `TERM=dumb`.
- **Responsive Layout:** Automatically scales cleanly from narrow tmux panes (`width < 110`) to wide split screens (`width >= 110`), and from short panes with individually scrolling sections to tall ones that show everything.

---

## Troubleshooting

1. **"gh command not found or not authenticated":**
   Ensure the GitHub CLI is installed (`brew install gh`) and authenticated (`gh auth login`).
2. **Stale Data / Rate Limits:**
   Press `r` to trigger a manual refresh or check your GitHub API rate limit status.
3. **Narrow Pane Rendering Issues:**
   Ensure your terminal emulator supports UTF-8 and is at least 40x10 columns.

---

## Development & Testing

Clone the repository and run checks using `make`:

```sh
make check
```

Or manually:
```sh
go vet ./...
go test -race ./...
go build -o bin/ghp ./cmd/ghp
```
