package main

import (
	"os"

	"github.com/charmbracelet/x/term"

	"github.com/gcg/ghp/internal/cli"
	"github.com/gcg/ghp/internal/gh"
	"github.com/gcg/ghp/internal/store"
)

var version = "dev"

func main() {
	st, err := store.Default()
	if err != nil {
		st = store.New("", "")
	}

	opts := cli.Options{
		Version: version,
		IsTTY: func() bool {
			return term.IsTerminal(os.Stdout.Fd())
		},
		Store:  st,
		Client: gh.NewClient(&gh.ExecRunner{}),
		RunTUI: nil,
	}

	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr, opts))
}
