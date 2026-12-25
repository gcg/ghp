package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/gcg/ghp/internal/gh"
	"github.com/gcg/ghp/internal/model"
	"github.com/gcg/ghp/internal/store"
	"github.com/gcg/ghp/internal/tui"
)

type Options struct {
	Version string
	IsTTY   func() bool
	Store   *store.Store
	Client  *gh.Client
	RunTUI  func(ctx context.Context, cwd string) error
	Now     func() time.Time
}

func Run(args []string, stdout, stderr io.Writer, opts Options) int {
	var (
		dir       string
		jsonFlag  bool
		plainFlag bool
		noRefresh bool
	)

	version := opts.Version
	if version == "" {
		version = "dev"
	}

	rootCmd := &cobra.Command{
		Use:           "ghp",
		Short:         "GitHub Pulse / Pane dashboard",
		Long:          `ghp is a CWD-aware GitHub dashboard CLI/TUI built with Charm.`,
		Version:       version,
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, cmdArgs []string) error {
			ctx := cmd.Context()

			if dir == "" {
				var err error
				dir, err = os.Getwd()
				if err != nil {
					dir = "."
				}
			}

			st := opts.Store

			client := opts.Client
			if client == nil {
				client = gh.NewClient(&gh.ExecRunner{})
			}

			isTTY := false
			if opts.IsTTY != nil {
				isTTY = opts.IsTTY()
			}

			if isTTY && !jsonFlag && !plainFlag {
				runTUI := opts.RunTUI
				if runTUI == nil {
					runTUI = func(ctx context.Context, cwd string) error {
						return tui.Run(ctx, tui.AppOptions{
							CWD:       cwd,
							Version:   version,
							Store:     st,
							Client:    client,
							NoRefresh: noRefresh,
						})
					}
				}
				return runTUI(ctx, dir)
			}

			repoCtx := client.DetectRepo(ctx, dir)
			repoKey := "default"
			if repoCtx.IsGitRepo && repoCtx.Owner != "" && repoCtx.Name != "" {
				repoKey = repoCtx.Owner + "/" + repoCtx.Name
			}

			var snap model.Snapshot
			var found bool
			var loadErr error

			if st != nil {
				snap, found, loadErr = st.LoadCache(repoKey)
			}

			needsFetch := !noRefresh || !found || loadErr != nil

			if needsFetch {
				issuesRepo := ""
				limit := store.MaxItemsCap
				if st != nil {
					issuesRepo = st.ResolveIssuesRepo(repoKey)
					if cfg, err := st.LoadConfig(); err == nil {
						limit = cfg.ItemLimit()
					}
				}
				fetched := client.FetchAll(ctx, dir, issuesRepo, limit)
				if found && loadErr == nil {
					snap = model.MergeSnapshot(snap, fetched)
				} else {
					snap = fetched
				}
				if st != nil {
					_ = st.SaveCache(repoKey, snap)
				}
			} else if found {
				if snap.RepoContext.Path == "" {
					snap.RepoContext = repoCtx
				}
			}

			nowFunc := opts.Now
			if nowFunc == nil {
				nowFunc = time.Now
			}
			now := nowFunc()

			if jsonFlag {
				data, err := FormatJSON(snap)
				if err != nil {
					return err
				}
				_, _ = stdout.Write(data)
				_, _ = stdout.Write([]byte("\n"))
			} else {
				plain := FormatPlain(snap, now)
				_, _ = stdout.Write([]byte(plain))
			}

			return nil
		},
	}

	rootCmd.PersistentFlags().StringVarP(&dir, "dir", "C", "", "Working directory override")
	rootCmd.Flags().BoolVar(&jsonFlag, "json", false, "Output JSON snapshot")
	rootCmd.Flags().BoolVar(&plainFlag, "plain", false, "Output plain text snapshot")
	rootCmd.Flags().BoolVar(&noRefresh, "no-refresh", false, "Use cached snapshot without automatic background refresh")

	rootCmd.SetVersionTemplate("ghp {{.Version}}\n")

	rootCmd.SetArgs(args)
	rootCmd.SetOut(stdout)
	rootCmd.SetErr(stderr)

	if err := rootCmd.Execute(); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}

	return 0
}
