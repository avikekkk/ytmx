package main

import (
	"fmt"
	"os"
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"

	"ytmx/internal/lastfm"
	"ytmx/internal/player"
	"ytmx/internal/ui"
	"ytmx/internal/youtube"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "lastfm-auth" {
		if err := lastfm.Authorize(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "ytmx: %v\n", err)
			os.Exit(1)
		}
		return
	}

	if err := checkDependencies(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	p, err := player.NewMPV()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ytmx: %v\n", err)
		os.Exit(1)
	}
	scrobbler, err := lastfm.NewFromEnvironment()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ytmx: configure Last.fm: %v\n", err)
		p.Close()
		os.Exit(1)
	}
	model := ui.NewWithLastFM(youtube.NewClient(), p, scrobbler)
	program := tea.NewProgram(model, tea.WithAltScreen())

	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "ytmx: %v\n", err)
		p.Close()
		os.Exit(1)
	}
	p.Close()
}

func checkDependencies() error {
	for _, name := range []string{"yt-dlp"} {
		if _, err := exec.LookPath(name); err != nil {
			return fmt.Errorf("missing required executable %q in PATH", name)
		}
	}
	return nil
}
