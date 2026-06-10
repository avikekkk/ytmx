package main

import (
	"fmt"
	"os"
	"os/exec"

	tea "github.com/charmbracelet/bubbletea"

	"ytmx/internal/player"
	"ytmx/internal/ui"
	"ytmx/internal/youtube"
)

func main() {
	if err := checkDependencies(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	p := player.NewMPV()
	model := ui.New(youtube.NewClient(), p)
	program := tea.NewProgram(model, tea.WithAltScreen())

	if _, err := program.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "ytmx: %v\n", err)
		p.Close()
		os.Exit(1)
	}
	p.Close()
}

func checkDependencies() error {
	for _, name := range []string{"yt-dlp", "mpv"} {
		if _, err := exec.LookPath(name); err != nil {
			return fmt.Errorf("missing required executable %q in PATH", name)
		}
	}
	return nil
}
