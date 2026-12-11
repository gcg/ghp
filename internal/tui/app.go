package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/gcg/ghp/internal/gh"
	"github.com/gcg/ghp/internal/model"
	"github.com/gcg/ghp/internal/store"
)

type AppOptions struct {
	CWD         string
	Version     string
	Store       *store.Store
	Client      *gh.Client
	OpenBrowser BrowserOpener
	Now         func() time.Time
	DarkBg      *bool
}

type App struct {
	cwd         string
	version     string
	store       *store.Store
	client      *gh.Client
	openBrowser BrowserOpener
	nowFunc     func() time.Time
	darkBg      bool

	snap        model.Snapshot
	width       int
	height      int
	selectedIdx int
	scrollY     int

	refreshing   bool
	statusMsg    string
	statusTimer  time.Time
	lastClick    time.Time
	lastClickIdx int

	repoKey string
}

type fetchedMsg model.Snapshot
type clockTickMsg time.Time
type autoRefreshMsg time.Time
type clearStatusMsg struct{}

func NewApp(opts AppOptions) *App {
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	opener := opts.OpenBrowser
	if opener == nil {
		opener = DefaultBrowserOpener
	}
	client := opts.Client
	if client == nil {
		client = gh.NewClient(&gh.ExecRunner{})
	}

	repoCtx := client.DetectRepo(context.Background(), opts.CWD)
	repoKey := ""
	if repoCtx.IsGitRepo && repoCtx.Owner != "" && repoCtx.Name != "" {
		repoKey = repoCtx.Owner + "/" + repoCtx.Name
	}

	var snap model.Snapshot
	var found bool
	if opts.Store != nil {
		if repoKey != "" {
			snap, found, _ = opts.Store.LoadCache(repoKey)
		}
		if !found {
			snap, found, _ = opts.Store.LoadCache("default")
		}
	}
	if !found || snap.RepoContext.Path == "" {
		snap.RepoContext = repoCtx
	}

	darkBg := true
	if opts.DarkBg != nil {
		darkBg = *opts.DarkBg
	}

	return &App{
		cwd:         opts.CWD,
		version:     opts.Version,
		store:       opts.Store,
		client:      client,
		openBrowser: opener,
		nowFunc:     now,
		darkBg:      darkBg,
		snap:        snap,
		repoKey:     repoKey,
	}
}

func (a *App) bodyWidth() int {
	w := a.width - 2
	if w < 10 {
		return a.width
	}
	return w
}

func (a *App) bodyHeight() int {
	h := a.height - 3
	if h < 1 {
		return 1
	}
	return h
}

func (a *App) paneHeight() int {
	h := a.height - 1
	if h < 3 {
		return 3
	}
	return h
}

func (a *App) Init() tea.Cmd {
	cmds := []tea.Cmd{
		a.fetchSnapshotCmd(),
		tea.Tick(time.Second, func(t time.Time) tea.Msg {
			return clockTickMsg(t)
		}),
	}
	if a.store != nil {
		cfg, err := a.store.LoadConfig()
		if err == nil {
			dur := cfg.RefreshDuration()
			if dur > 0 {
				cmds = append(cmds, tea.Tick(dur, func(t time.Time) tea.Msg {
					return autoRefreshMsg(t)
				}))
			}
		}
	}
	return tea.Batch(cmds...)
}

func (a *App) fetchSnapshotCmd() tea.Cmd {
	return func() tea.Msg {
		issuesRepo := ""
		if a.store != nil {
			rKey := a.repoKey
			if rKey == "" {
				rKey = "default"
			}
			issuesRepo = a.store.ResolveIssuesRepo(rKey)
		}
		snap := a.client.FetchAll(context.Background(), a.cwd, issuesRepo)
		if a.store != nil {
			rKey := a.repoKey
			if rKey == "" {
				rKey = "default"
			}
			_ = a.store.SaveCache(rKey, snap)
		}
		return fetchedMsg(snap)
	}
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	now := a.nowFunc()

	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = m.Width
		a.height = m.Height
		a.clampScroll()
		return a, nil

	case clockTickMsg:
		cmd := tea.Tick(time.Second, func(t time.Time) tea.Msg {
			return clockTickMsg(t)
		})
		return a, cmd

	case autoRefreshMsg:
		var cmds []tea.Cmd
		cmds = append(cmds, a.fetchSnapshotCmd())
		if a.store != nil {
			cfg, err := a.store.LoadConfig()
			if err == nil {
				dur := cfg.RefreshDuration()
				if dur > 0 {
					cmds = append(cmds, tea.Tick(dur, func(t time.Time) tea.Msg {
						return autoRefreshMsg(t)
					}))
				}
			}
		}
		a.refreshing = true
		return a, tea.Batch(cmds...)

	case fetchedMsg:
		a.refreshing = false
		oldSnap := a.snap
		a.snap = model.Snapshot(m)
		if a.snap.RepoContext.Path == "" {
			a.snap.RepoContext = oldSnap.RepoContext
		}
		items := SelectableItems(a.snap)
		maxIdx := len(items) - 1
		if maxIdx < 0 {
			maxIdx = 0
		}
		if a.selectedIdx > maxIdx {
			a.selectedIdx = maxIdx
		}
		if a.selectedIdx < 0 {
			a.selectedIdx = 0
		}
		a.ensureVisible()
		return a, nil

	case clearStatusMsg:
		a.statusMsg = ""
		return a, nil

	case tea.KeyMsg:
		items := SelectableItems(a.snap)
		maxIdx := len(items) - 1
		if maxIdx < 0 {
			maxIdx = 0
		}

		switch m.String() {
		case "q", "ctrl+c":
			return a, tea.Quit

		case "j", "down":
			if a.selectedIdx < maxIdx {
				a.selectedIdx++
				a.ensureVisible()
			}
		case "k", "up":
			if a.selectedIdx > 0 {
				a.selectedIdx--
				a.ensureVisible()
			}
		case "g", "home":
			a.selectedIdx = 0
			a.scrollY = 0
		case "G", "end":
			if len(items) > 0 {
				a.selectedIdx = len(items) - 1
				a.ensureVisible()
			}
		case "pgdown":
			a.selectedIdx += 10
			if a.selectedIdx > maxIdx {
				a.selectedIdx = maxIdx
			}
			a.ensureVisible()
		case "pgup":
			a.selectedIdx -= 10
			if a.selectedIdx < 0 {
				a.selectedIdx = 0
			}
			a.ensureVisible()
		case "r":
			a.refreshing = true
			return a, a.fetchSnapshotCmd()
		case "o", "enter":
			if len(items) > 0 && a.selectedIdx < len(items) {
				url := items[a.selectedIdx].URL
				if url != "" {
					if err := a.openBrowser(url); err != nil {
						a.statusMsg = "Failed to open browser: " + err.Error()
						a.statusTimer = now
						return a, tea.Tick(3*time.Second, func(time.Time) tea.Msg { return clearStatusMsg{} })
					}
				}
			}
		}

	case tea.MouseMsg:
		if m.Action == tea.MouseActionPress {
			if m.Button == tea.MouseButtonWheelUp {
				if a.scrollY > 0 {
					a.scrollY--
				}
				a.clampScroll()
				return a, nil
			} else if m.Button == tea.MouseButtonWheelDown {
				a.scrollY++
				a.clampScroll()
				return a, nil
			} else if m.Button == tea.MouseButtonLeft {
				paneH := a.paneHeight()
				if m.Y >= 1 && m.Y <= paneH-2 {
					clickedLine := (m.Y - 1) + a.scrollY
					_, itemLineMap := renderDashboardBody(a.snap, a.selectedIdx, a.bodyWidth(), a.darkBg)
					for idx, lNum := range itemLineMap {
						if lNum == clickedLine {
							if idx == a.lastClickIdx && now.Sub(a.lastClick) < 400*time.Millisecond {
								items := SelectableItems(a.snap)
								if idx < len(items) {
									url := items[idx].URL
									a.selectedIdx = idx
									if url != "" {
										if err := a.openBrowser(url); err != nil {
											a.statusMsg = "Failed to open browser: " + err.Error()
											return a, tea.Tick(3*time.Second, func(time.Time) tea.Msg { return clearStatusMsg{} })
										}
									}
								}
							} else {
								a.selectedIdx = idx
								a.lastClick = now
								a.lastClickIdx = idx
								a.ensureVisible()
							}
							break
						}
					}
				}
			}
		}
	}

	return a, nil
}

func (a *App) ensureVisible() {
	_, itemLineMap := renderDashboardBody(a.snap, a.selectedIdx, a.bodyWidth(), a.darkBg)
	if a.selectedIdx < len(itemLineMap) {
		lineNum := itemLineMap[a.selectedIdx]
		bodyH := a.bodyHeight()
		if lineNum < a.scrollY {
			a.scrollY = lineNum
		} else if lineNum >= a.scrollY+bodyH {
			a.scrollY = lineNum - bodyH + 1
		}
	}
	a.clampScroll()
}

func (a *App) clampScroll() {
	lines, _ := renderDashboardBody(a.snap, a.selectedIdx, a.bodyWidth(), a.darkBg)
	bodyH := a.bodyHeight()
	maxScroll := len(lines) - bodyH
	if maxScroll < 0 {
		maxScroll = 0
	}
	if a.scrollY > maxScroll {
		a.scrollY = maxScroll
	}
	if a.scrollY < 0 {
		a.scrollY = 0
	}
}

func (a *App) View() string {
	if a.width < 40 || a.height < 10 {
		return fmt.Sprintf("Terminal too small (need at least 40x10), got %dx%d", a.width, a.height)
	}

	paneH := a.paneHeight()
	lines, _ := renderDashboardBody(a.snap, a.selectedIdx, a.bodyWidth(), a.darkBg)
	bodyH := a.bodyHeight()

	endY := a.scrollY + bodyH
	if endY > len(lines) {
		endY = len(lines)
	}

	var visibleLines []string
	for i := a.scrollY; i < endY; i++ {
		visibleLines = append(visibleLines, lines[i])
	}
	for len(visibleLines) < bodyH {
		visibleLines = append(visibleLines, "")
	}

	bodyContent := strings.Join(visibleLines, "\n")

	metaStr := ""
	if a.refreshing {
		metaStr = "refreshing…"
	} else if !a.snap.LastRefreshed.IsZero() {
		metaStr = "synced " + model.FormatRelativeTime(a.snap.LastRefreshed, a.nowFunc())
	}

	boxedPane := renderTitledPane("GHP", metaStr, bodyContent, a.width, paneH, true)

	footer := "j/k move  o open  r refresh  s settings  a about  q quit"
	if a.statusMsg != "" {
		footer = a.statusMsg
	}
	if ansi.StringWidth(footer) > a.width {
		footer = ansi.Truncate(footer, a.width, "")
	} else if pad := a.width - ansi.StringWidth(footer); pad > 0 {
		footer += strings.Repeat(" ", pad)
	}

	return boxedPane + "\n" + footer
}

func Run(ctx context.Context, opts AppOptions) error {
	app := NewApp(opts)
	p := tea.NewProgram(app, tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithContext(ctx))
	_, err := p.Run()
	return err
}
