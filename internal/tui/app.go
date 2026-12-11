package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/gcg/ghp/internal/gh"
	"github.com/gcg/ghp/internal/model"
	"github.com/gcg/ghp/internal/store"
)

type modalState int

const (
	modalNone modalState = iota
	modalSettings
	modalAbout
)

type AppOptions struct {
	CWD            string
	Version        string
	Store          *store.Store
	Client         *gh.Client
	OpenBrowser    BrowserOpener
	ReleaseFetcher LatestReleaseFetcher
	Now            func() time.Time
	DarkBg         *bool
	NoRefresh      bool
}

type App struct {
	cwd            string
	version        string
	store          *store.Store
	client         *gh.Client
	openBrowser    BrowserOpener
	releaseFetcher LatestReleaseFetcher
	nowFunc        func() time.Time
	darkBg         bool
	noRefresh      bool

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

	repoKey      string
	modal        modalState
	settings     SettingsModel
	aboutLatest  string
	aboutLoading bool
	aboutErr     string
	refreshGen   int
}

type fetchedMsg model.Snapshot
type clockTickMsg time.Time
type autoRefreshMsg struct {
	gen int
	t   time.Time
}
type clearStatusMsg struct{}

func autoRefreshTickCmd(gen int, dur time.Duration) tea.Cmd {
	return tea.Tick(dur, func(t time.Time) tea.Msg {
		return autoRefreshMsg{gen: gen, t: t}
	})
}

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
	fetcher := opts.ReleaseFetcher
	if fetcher == nil {
		fetcher = defaultLatestReleaseFetcher()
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
	if !found {
		snap.RepoContext = repoCtx
	} else if snap.RepoContext.Path == "" {
		snap.RepoContext.Path = repoCtx.Path
	}

	var darkBg bool
	if opts.DarkBg != nil {
		darkBg = *opts.DarkBg
	} else {
		darkBg = lipgloss.HasDarkBackground()
	}

	return &App{
		cwd:            opts.CWD,
		version:        opts.Version,
		store:          opts.Store,
		client:         client,
		openBrowser:    opener,
		releaseFetcher: fetcher,
		nowFunc:        now,
		darkBg:         darkBg,
		noRefresh:      opts.NoRefresh,
		snap:           snap,
		repoKey:        repoKey,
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

func mergeSnapshot(prev, next model.Snapshot) model.Snapshot {
	return model.MergeSnapshot(prev, next)
}

func (a *App) Init() tea.Cmd {
	cmds := []tea.Cmd{
		tea.Tick(time.Second, func(t time.Time) tea.Msg {
			return clockTickMsg(t)
		}),
	}
	if !a.noRefresh {
		cmds = append(cmds, a.fetchSnapshotCmd())
		if a.store != nil {
			cfg, err := a.store.LoadConfig()
			if err == nil {
				dur := cfg.RefreshDuration()
				if dur > 0 {
					cmds = append(cmds, autoRefreshTickCmd(a.refreshGen, dur))
				}
			}
		}
	}
	return tea.Batch(cmds...)
}

func (a *App) fetchSnapshotCmd() tea.Cmd {
	return func() tea.Msg {
		issuesRepo := ""
		rKey := a.repoKey
		if rKey == "" {
			rKey = "default"
		}
		if a.store != nil {
			issuesRepo = a.store.ResolveIssuesRepo(rKey)
		}
		snap := a.client.FetchAll(context.Background(), a.cwd, issuesRepo)
		if a.store != nil {
			toSave := snap
			if cached, found, err := a.store.LoadCache(rKey); err == nil && found {
				toSave = mergeSnapshot(cached, snap)
			}
			_ = a.store.SaveCache(rKey, toSave)
		}
		return fetchedMsg(snap)
	}
}

func (a *App) fetchReleaseCmd() tea.Cmd {
	return func() tea.Msg {
		tag, err := a.releaseFetcher(context.Background())
		return LatestReleaseMsg{Tag: tag, Err: err}
	}
}

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	now := a.nowFunc()

	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		a.width = m.Width
		a.height = m.Height
		a.settings.SetSize(a.width, a.height)
		a.clampScroll()
		return a, nil

	case clockTickMsg:
		cmd := tea.Tick(time.Second, func(t time.Time) tea.Msg {
			return clockTickMsg(t)
		})
		return a, cmd

	case autoRefreshMsg:
		if m.gen != a.refreshGen {
			return a, nil
		}
		var cmds []tea.Cmd
		cmds = append(cmds, a.fetchSnapshotCmd())
		if a.store != nil {
			cfg, err := a.store.LoadConfig()
			if err == nil {
				dur := cfg.RefreshDuration()
				if dur > 0 {
					cmds = append(cmds, autoRefreshTickCmd(a.refreshGen, dur))
				}
			}
		}
		a.refreshing = true
		return a, tea.Batch(cmds...)

	case fetchedMsg:
		a.refreshing = false
		a.snap = mergeSnapshot(a.snap, model.Snapshot(m))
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

	case LatestReleaseMsg:
		a.aboutLoading = false
		if m.Err != nil {
			a.aboutErr = m.Err.Error()
		} else {
			a.aboutLatest = m.Tag
		}
		return a, nil

	case clearStatusMsg:
		a.statusMsg = ""
		return a, nil

	case tea.KeyMsg:
		if m.String() == "ctrl+c" {
			return a, tea.Quit
		}

		if a.modal == modalSettings {
			rKey := a.repoKey
			if rKey == "" {
				rKey = "default"
			}
			oldCfg := store.DefaultConfig()
			if a.store != nil {
				if c, err := a.store.LoadConfig(); err == nil {
					oldCfg = c
				}
			}
			oldIssuesRepo := ""
			if a.store != nil {
				oldIssuesRepo = a.store.ResolveIssuesRepo(rKey)
			}

			newModel, cmd := a.settings.Update(m)
			if sm, ok := newModel.(SettingsModel); ok {
				a.settings = sm
				if sm.Cancelled() {
					a.modal = modalNone
				} else if sm.Saved() {
					a.modal = modalNone
					newCfg := store.DefaultConfig()
					if a.store != nil {
						if c, err := a.store.LoadConfig(); err == nil {
							newCfg = c
						}
					}
					newIssuesRepo := ""
					if a.store != nil {
						newIssuesRepo = a.store.ResolveIssuesRepo(rKey)
					}

					var cmds []tea.Cmd
					if cmd != nil {
						cmds = append(cmds, cmd)
					}

					if oldCfg.RefreshInterval != newCfg.RefreshInterval {
						a.refreshGen++
						dur := newCfg.RefreshDuration()
						if dur > 0 {
							cmds = append(cmds, autoRefreshTickCmd(a.refreshGen, dur))
						}
					}

					if newIssuesRepo != oldIssuesRepo {
						a.refreshing = true
						cmds = append(cmds, a.fetchSnapshotCmd())
					}

					if len(cmds) > 0 {
						return a, tea.Batch(cmds...)
					}
					return a, nil
				}
			}
			return a, cmd
		}

		if a.modal == modalAbout {
			switch m.String() {
			case "esc", "q", "a", "enter", " ":
				a.modal = modalNone
			}
			return a, nil
		}

		items := SelectableItems(a.snap)
		maxIdx := len(items) - 1
		if maxIdx < 0 {
			maxIdx = 0
		}

		switch m.String() {
		case "q", "ctrl+c":
			return a, tea.Quit

		case "s", ",":
			a.settings = NewSettingsModel(a.store, a.repoKey)
			a.settings.SetSize(a.width, a.height)
			a.modal = modalSettings
			return a, nil

		case "a":
			a.modal = modalAbout
			if !a.aboutLoading && a.aboutLatest == "" && a.aboutErr == "" {
				a.aboutLoading = true
				return a, a.fetchReleaseCmd()
			}
			return a, nil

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
		if a.modal != modalNone {
			return a, nil
		}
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

	baseView := boxedPane + "\n" + footer

	if a.modal == modalSettings {
		return a.settings.View()
	}
	if a.modal == modalAbout {
		return renderAboutPopup(a.version, a.aboutLatest, a.aboutLoading, a.aboutErr, a.width, a.height)
	}

	return baseView
}

func Run(ctx context.Context, opts AppOptions) error {
	app := NewApp(opts)
	p := tea.NewProgram(app, tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithContext(ctx))
	_, err := p.Run()
	return err
}
