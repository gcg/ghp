package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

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

	snap             model.Snapshot
	inboxSnap        model.NotificationsSnapshot
	activeTab        tabState
	width            int
	height           int
	selectedIdx      int
	scrollY          int
	inboxSelectedIdx int
	inboxScrollY     int
	sectionScroll    [3]int // per-section offsets when the dashboard is too short to show everything

	refreshing      bool
	inboxRefreshing bool
	statusMsg       string
	statusTimer     time.Time
	lastClick       time.Time
	lastClickIdx    int

	repoKey      string
	modal        modalState
	settings     SettingsModel
	aboutLatest  string
	aboutLoading bool
	aboutErr     string
	refreshGen   int
}

type fetchedMsg model.Snapshot
type notificationsFetchedMsg model.NotificationsSnapshot
type notificationActionResultMsg struct {
	action  string
	item    model.Notification
	origIdx int
	err     error
}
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
	var inboxSnap model.NotificationsSnapshot
	var found bool
	if opts.Store != nil {
		if repoKey != "" {
			snap, found, _ = opts.Store.LoadCache(repoKey)
		}
		if !found {
			snap, found, _ = opts.Store.LoadCache("default")
		}
		if cachedInbox, ok, _ := opts.Store.LoadNotificationsCache(); ok {
			inboxSnap = cachedInbox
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
		inboxSnap:      inboxSnap,
		repoKey:        repoKey,
	}
}

func (a *App) bodyWidth() int {
	hPad := paneHorizontalPadding(a.width)
	w := a.width - 2 - (2 * hPad)
	if w < 10 {
		w = a.width - 2
	}
	if w < 1 {
		return 1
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
		a.inboxRefreshing = true
		cmds = append(cmds, a.fetchSnapshotCmd(), a.fetchNotificationsCmd())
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
		limit := store.MaxItemsCap
		rKey := a.repoKey
		if rKey == "" {
			rKey = "default"
		}
		if a.store != nil {
			issuesRepo = a.store.ResolveIssuesRepo(rKey)
			if cfg, err := a.store.LoadConfig(); err == nil {
				limit = cfg.ItemLimit()
			}
		}
		snap := a.client.FetchAll(context.Background(), a.cwd, issuesRepo, limit)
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

func (a *App) fetchNotificationsCmd() tea.Cmd {
	return func() tea.Msg {
		notifs, err := a.client.FetchNotifications(context.Background(), a.cwd)
		next := model.NotificationsSnapshot{
			Notifications: notifs,
			LastRefreshed: a.nowFunc(),
		}
		if err != nil {
			next.Err = err.Error()
		}
		if a.store != nil {
			toSave := next
			if cached, found, cacheErr := a.store.LoadNotificationsCache(); cacheErr == nil && found {
				toSave = model.MergeNotificationsSnapshot(cached, next)
			}
			_ = a.store.SaveNotificationsCache(toSave)
		}
		return notificationsFetchedMsg(next)
	}
}

func (a *App) triageSelectedNotification(action string, openInBrowser bool) tea.Cmd {
	if len(a.inboxSnap.Notifications) == 0 || a.inboxSelectedIdx < 0 || a.inboxSelectedIdx >= len(a.inboxSnap.Notifications) {
		return nil
	}
	target := a.inboxSnap.Notifications[a.inboxSelectedIdx]
	if openInBrowser && target.URL != "" {
		if err := a.openBrowser(target.URL); err != nil {
			a.statusMsg = "Failed to open browser: " + err.Error()
			a.statusTimer = a.nowFunc()
			return tea.Tick(3*time.Second, func(time.Time) tea.Msg { return clearStatusMsg{} })
		}
	}

	updated, removed, origIdx := removeNotificationByID(a.inboxSnap.Notifications, target.ID)
	if removed == nil {
		return nil
	}
	a.inboxSnap.Notifications = updated
	if a.inboxSelectedIdx >= len(a.inboxSnap.Notifications) {
		a.inboxSelectedIdx = len(a.inboxSnap.Notifications) - 1
	}
	if a.inboxSelectedIdx < 0 {
		a.inboxSelectedIdx = 0
	}
	a.ensureVisible()

	if a.store != nil {
		_ = a.store.SaveNotificationsCache(a.inboxSnap)
	}

	item := *removed
	return func() tea.Msg {
		var err error
		if action == "read" {
			err = a.client.MarkNotificationRead(context.Background(), a.cwd, item.ID)
		} else {
			err = a.client.MarkNotificationDone(context.Background(), a.cwd, item.ID)
		}
		return notificationActionResultMsg{
			action:  action,
			item:    item,
			origIdx: origIdx,
			err:     err,
		}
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
		a.revealSelectedInSection()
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
		cmds = append(cmds, a.fetchSnapshotCmd(), a.fetchNotificationsCmd())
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
		a.inboxRefreshing = true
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
		a.revealSelectedInSection()
		if a.activeTab == tabDashboard {
			a.ensureVisible()
		}
		return a, nil

	case notificationsFetchedMsg:
		a.inboxRefreshing = false
		a.inboxSnap = model.MergeNotificationsSnapshot(a.inboxSnap, model.NotificationsSnapshot(m))
		maxIdx := len(a.inboxSnap.Notifications) - 1
		if maxIdx < 0 {
			maxIdx = 0
		}
		if a.inboxSelectedIdx > maxIdx {
			a.inboxSelectedIdx = maxIdx
		}
		if a.inboxSelectedIdx < 0 {
			a.inboxSelectedIdx = 0
		}
		if a.activeTab == tabInbox {
			a.ensureVisible()
		}
		return a, nil

	case notificationActionResultMsg:
		if m.err != nil {
			a.inboxSnap.Notifications = insertNotificationAt(a.inboxSnap.Notifications, m.item, m.origIdx)
			if a.store != nil {
				_ = a.store.SaveNotificationsCache(a.inboxSnap)
			}
			a.statusMsg = fmt.Sprintf("Failed to mark %s: %s", m.action, m.err.Error())
			a.statusTimer = now
			return a, tea.Tick(3*time.Second, func(time.Time) tea.Msg { return clearStatusMsg{} })
		}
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

					if newIssuesRepo != oldIssuesRepo || newCfg.ItemLimit() != oldCfg.ItemLimit() {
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

		itemCount := len(SelectableItems(a.snap))
		if a.activeTab == tabInbox {
			itemCount = len(a.inboxSnap.Notifications)
		}
		maxIdx := itemCount - 1
		if maxIdx < 0 {
			maxIdx = 0
		}

		switch m.String() {
		case "q", "ctrl+c":
			return a, tea.Quit

		case "tab":
			if a.activeTab == tabDashboard {
				a.activeTab = tabInbox
			} else {
				a.activeTab = tabDashboard
			}
			a.clampScroll()
			return a, nil

		case "1":
			a.activeTab = tabDashboard
			a.clampScroll()
			return a, nil

		case "2":
			a.activeTab = tabInbox
			a.clampScroll()
			return a, nil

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
			if a.currentSelectedIdx() < maxIdx {
				a.setCurrentSelectedIdx(a.currentSelectedIdx() + 1)
				a.ensureVisible()
			}
		case "k", "up":
			if a.currentSelectedIdx() > 0 {
				a.setCurrentSelectedIdx(a.currentSelectedIdx() - 1)
				a.ensureVisible()
			}
		case "g", "home":
			a.setCurrentSelectedIdx(0)
			a.setCurrentScrollY(0)
			if a.activeTab == tabDashboard {
				a.sectionScroll = [3]int{}
			}
		case "G", "end":
			if itemCount > 0 {
				a.setCurrentSelectedIdx(itemCount - 1)
				a.ensureVisible()
			}
		case "pgdown":
			next := a.currentSelectedIdx() + 10
			if next > maxIdx {
				next = maxIdx
			}
			a.setCurrentSelectedIdx(next)
			a.ensureVisible()
		case "pgup":
			next := a.currentSelectedIdx() - 10
			if next < 0 {
				next = 0
			}
			a.setCurrentSelectedIdx(next)
			a.ensureVisible()
		case "r":
			a.refreshing = true
			a.inboxRefreshing = true
			return a, tea.Batch(a.fetchSnapshotCmd(), a.fetchNotificationsCmd())
		case "d":
			if a.activeTab == tabInbox {
				return a, a.triageSelectedNotification("done", false)
			}
		case "m":
			if a.activeTab == tabInbox {
				return a, a.triageSelectedNotification("read", false)
			}
		case "o", "enter":
			if a.activeTab == tabInbox {
				return a, a.triageSelectedNotification("done", true)
			}
			items := SelectableItems(a.snap)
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
				if a.scrollSectionAt(m.Y-1, -1) {
					return a, nil
				}
				if a.currentScrollY() > 0 {
					a.setCurrentScrollY(a.currentScrollY() - 1)
				}
				a.clampScroll()
				return a, nil
			} else if m.Button == tea.MouseButtonWheelDown {
				if a.scrollSectionAt(m.Y-1, 1) {
					return a, nil
				}
				a.setCurrentScrollY(a.currentScrollY() + 1)
				a.clampScroll()
				return a, nil
			} else if m.Button == tea.MouseButtonLeft {
				if m.Y == 0 {
					if targetTab, ok := tabClickTarget(m.X, len(a.inboxSnap.Notifications), a.inboxRefreshing); ok {
						a.activeTab = targetTab
						a.clampScroll()
						return a, nil
					}
				}
				paneH := a.paneHeight()
				if m.Y >= 1 && m.Y <= paneH-2 {
					clickedLine := (m.Y - 1) + a.currentScrollY()
					_, itemLineMap := a.renderActiveBody()
					for idx, lNum := range itemLineMap {
						if lNum == clickedLine {
							if idx == a.lastClickIdx && now.Sub(a.lastClick) < 400*time.Millisecond {
								a.setCurrentSelectedIdx(idx)
								if a.activeTab == tabInbox {
									return a, a.triageSelectedNotification("done", true)
								}
								items := SelectableItems(a.snap)
								if idx < len(items) {
									url := items[idx].URL
									if url != "" {
										if err := a.openBrowser(url); err != nil {
											a.statusMsg = "Failed to open browser: " + err.Error()
											return a, tea.Tick(3*time.Second, func(time.Time) tea.Msg { return clearStatusMsg{} })
										}
									}
								}
							} else {
								a.setCurrentSelectedIdx(idx)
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

func (a *App) currentSelectedIdx() int {
	if a.activeTab == tabInbox {
		return a.inboxSelectedIdx
	}
	return a.selectedIdx
}

func (a *App) setCurrentSelectedIdx(idx int) {
	if a.activeTab == tabInbox {
		a.inboxSelectedIdx = idx
		return
	}
	a.selectedIdx = idx
}

func (a *App) currentScrollY() int {
	if a.activeTab == tabInbox {
		return a.inboxScrollY
	}
	return a.scrollY
}

func (a *App) setCurrentScrollY(y int) {
	if a.activeTab == tabInbox {
		a.inboxScrollY = y
		return
	}
	a.scrollY = y
}

func (a *App) renderActiveBody() ([]string, []int) {
	if a.activeTab == tabInbox {
		return renderInboxBody(a.inboxSnap, a.inboxSelectedIdx, a.bodyWidth(), a.inboxRefreshing, a.nowFunc())
	}
	l := a.dashboardLayout()
	return l.lines, l.itemLineMap
}

func (a *App) dashboardLayout() dashboardLayout {
	w := a.bodyWidth()
	return renderDashboardContent(a.snap, a.selectedIdx, w, a.darkBg).layout(w, a.bodyHeight(), a.sectionScroll)
}

// scrollSectionAt scrolls the dashboard section under the given body line. It
// reports false when sections are not individually scrollable.
func (a *App) scrollSectionAt(line, delta int) bool {
	if a.activeTab != tabDashboard {
		return false
	}
	l := a.dashboardLayout()
	if !l.windowed {
		return false
	}
	target := 0
	for i, top := range l.sectionTops {
		if line >= top {
			target = i
		}
	}
	a.sectionScroll = l.offsets
	a.sectionScroll[target] += delta
	a.sectionScroll = a.dashboardLayout().offsets // clamp
	return true
}

// revealSelectedInSection scrolls the selected item's section just enough to
// show it when the dashboard sections are windowed.
func (a *App) revealSelectedInSection() {
	d := renderDashboardContent(a.snap, a.selectedIdx, a.bodyWidth(), a.darkBg)
	l := d.layout(a.bodyWidth(), a.bodyHeight(), a.sectionScroll)
	a.sectionScroll = l.offsets
	if !l.windowed {
		return
	}
	row := a.selectedIdx
	for i, s := range d.sections {
		if row < s.itemCount {
			a.sectionScroll[i] = max(row-l.rowHeights[i]+1, min(l.offsets[i], row))
			return
		}
		row -= s.itemCount
	}
}

func (a *App) ensureVisible() {
	if a.activeTab == tabDashboard {
		a.revealSelectedInSection()
	}
	_, itemLineMap := a.renderActiveBody()
	selIdx := a.currentSelectedIdx()
	if selIdx < len(itemLineMap) {
		lineNum := itemLineMap[selIdx]
		bodyH := a.bodyHeight()
		scrollY := a.currentScrollY()
		if lineNum < scrollY {
			a.setCurrentScrollY(lineNum)
		} else if lineNum >= scrollY+bodyH {
			a.setCurrentScrollY(lineNum - bodyH + 1)
		}
	}
	a.clampScroll()
}

func (a *App) clampScroll() {
	lines, _ := a.renderActiveBody()
	bodyH := a.bodyHeight()
	maxScroll := len(lines) - bodyH
	if maxScroll < 0 {
		maxScroll = 0
	}
	scrollY := a.currentScrollY()
	if scrollY > maxScroll {
		a.setCurrentScrollY(maxScroll)
	}
	if a.currentScrollY() < 0 {
		a.setCurrentScrollY(0)
	}
}

func (a *App) View() string {
	if a.width < 40 || a.height < 10 {
		return fmt.Sprintf("Terminal too small (need at least 40x10), got %dx%d", a.width, a.height)
	}

	paneH := a.paneHeight()
	lines, _ := a.renderActiveBody()
	bodyH := a.bodyHeight()
	scrollY := a.currentScrollY()

	endY := scrollY + bodyH
	if endY > len(lines) {
		endY = len(lines)
	}

	var visibleLines []string
	for i := scrollY; i < endY; i++ {
		visibleLines = append(visibleLines, lines[i])
	}
	for len(visibleLines) < bodyH {
		visibleLines = append(visibleLines, "")
	}

	bodyContent := strings.Join(visibleLines, "\n")

	metaStr := ""
	if a.activeTab == tabInbox {
		if a.inboxRefreshing {
			metaStr = styleWarn.Render("refreshing…")
		} else if !a.inboxSnap.LastRefreshed.IsZero() {
			metaStr = styleMuted.Render("synced " + model.FormatRelativeTime(a.inboxSnap.LastRefreshed, a.nowFunc()))
		}
	} else {
		if a.refreshing {
			metaStr = styleWarn.Render("refreshing…")
		} else if !a.snap.LastRefreshed.IsZero() {
			metaStr = styleMuted.Render("synced " + model.FormatRelativeTime(a.snap.LastRefreshed, a.nowFunc()))
		}
	}

	leftTitle := renderTopTabTitle(a.activeTab, len(a.inboxSnap.Notifications), a.inboxRefreshing)
	boxedPane := renderTitledPane(leftTitle, metaStr, bodyContent, a.width, paneH, true)

	footer := renderFooterBar(a.statusMsg, a.activeTab, a.width)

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
