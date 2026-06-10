package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"ytmx/internal/player"
	"ytmx/internal/youtube"
)

var (
	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#ff4e6a"))
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#ff4e6a"))
	dimStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("#777777"))
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("#ff5f56"))
	playingStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#2dd4bf"))
)

type searchResultMsg struct {
	tracks []youtube.Track
	err    error
}

type playbackMsg struct {
	track  youtube.Track
	paused *bool
	err    error
}

type playerStateMsg struct {
	state player.State
	err   error
}

type playerActionMsg struct {
	status string
	err    error
}

type pollPlayerMsg struct{}

type Model struct {
	searcher youtube.Searcher
	player   player.Player
	input    textinput.Model
	spinner  spinner.Model

	results  []youtube.Track
	selected int
	playing  *youtube.Track
	paused   bool
	position time.Duration
	duration time.Duration
	volume   int
	loading  bool
	status   string
	err      error
	width    int
	height   int
}

func New(searcher youtube.Searcher, p player.Player) Model {
	input := textinput.New()
	input.Placeholder = "Search songs, artists, albums..."
	input.Prompt = "/ "
	input.CharLimit = 200
	input.Focus()

	spin := spinner.New()
	spin.Spinner = spinner.Dot

	return Model{
		searcher: searcher,
		player:   p,
		input:    input,
		spinner:  spin,
		status:   "Type a query and press enter",
	}
}

func (m Model) Init() tea.Cmd {
	return tea.Batch(textinput.Blink, pollPlayerCmd())
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case searchResultMsg:
		m.loading = false
		m.err = msg.err
		m.results = msg.tracks
		m.selected = 0
		if msg.err == nil {
			m.status = fmt.Sprintf("%d results", len(msg.tracks))
			m.input.Blur()
		}
		return m, nil
	case playbackMsg:
		m.err = msg.err
		if msg.err != nil {
			return m, nil
		}
		if msg.paused != nil {
			m.paused = *msg.paused
			if m.paused {
				m.status = "Paused"
			} else {
				m.status = "Playing"
			}
		} else {
			track := msg.track
			m.playing = &track
			m.paused = false
			m.status = "Playing"
		}
		return m, getPlayerStateCmd(m.player)
	case playerStateMsg:
		if msg.err == nil {
			m.position = msg.state.Position
			m.duration = msg.state.Duration
			m.volume = msg.state.Volume
			m.paused = msg.state.Paused
			if msg.state.Idle && m.playing != nil {
				m.status = "Playback ended"
			}
		} else if m.playing != nil && !strings.Contains(msg.err.Error(), "property unavailable") {
			if strings.Contains(msg.err.Error(), "nothing is playing") {
				m.status = "Playback ended"
				m.playing = nil
			} else {
				m.err = msg.err
			}
		}
		return m, pollPlayerCmd()
	case playerActionMsg:
		m.err = msg.err
		if msg.err == nil {
			m.status = msg.status
		}
		return m, getPlayerStateCmd(m.player)
	case pollPlayerMsg:
		if m.playing == nil {
			return m, pollPlayerCmd()
		}
		return m, getPlayerStateCmd(m.player)
	case tea.KeyMsg:
		if m.input.Focused() {
			switch msg.String() {
			case "ctrl+c", "esc":
				return m, tea.Quit
			case "enter":
				if strings.TrimSpace(m.input.Value()) == "" || m.loading {
					return m, nil
				}
				m.loading = true
				m.err = nil
				m.status = "Searching..."
				return m, tea.Batch(m.spinner.Tick, searchCmd(m.searcher, m.input.Value()))
			case "tab", "down":
				if len(m.results) > 0 {
					m.input.Blur()
				}
				return m, nil
			}
		} else {
			switch msg.String() {
			case "q", "ctrl+c", "esc":
				return m, tea.Quit
			case "/", "tab":
				m.input.Focus()
				return m, textinput.Blink
			case "j", "down":
				if m.selected < len(m.results)-1 {
					m.selected++
				}
				return m, nil
			case "k", "up":
				if m.selected > 0 {
					m.selected--
				}
				return m, nil
			case "enter":
				return m, m.playSelectedCmd()
			case " ":
				return m, togglePauseCmd(m.player)
			case "h", "left":
				return m, playerActionCmd(func() error { return m.player.Seek(-10 * time.Second) }, "Seeked back 10s")
			case "l", "right":
				return m, playerActionCmd(func() error { return m.player.Seek(10 * time.Second) }, "Seeked forward 10s")
			case "-", "_":
				return m, playerActionCmd(func() error { return m.player.AdjustVolume(-5) }, "Volume down")
			case "+", "=":
				return m, playerActionCmd(func() error { return m.player.AdjustVolume(5) }, "Volume up")
			case "n":
				if len(m.results) > 0 {
					m.selected = (m.selected + 1) % len(m.results)
				}
				return m, m.playSelectedCmd()
			}
		}
	case spinner.TickMsg:
		if m.loading {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
	}

	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	return m, cmd
}

func (m Model) View() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("ytmx"))
	b.WriteString(dimStyle.Render("  YouTube Music in your terminal"))
	b.WriteString("\n\n")
	b.WriteString(m.input.View())
	b.WriteString("\n\n")

	if m.loading {
		b.WriteString(m.spinner.View() + " Searching YouTube...")
	} else if len(m.results) == 0 {
		b.WriteString(dimStyle.Render("No results yet."))
	} else {
		b.WriteString(m.renderResults())
	}

	b.WriteString("\n\n")
	if m.playing != nil {
		state := "PLAYING"
		if m.paused {
			state = "PAUSED"
		}
		b.WriteString(playingStyle.Render(state))
		b.WriteString("  " + m.playing.Title)
		if m.playing.Artist != "" {
			b.WriteString(dimStyle.Render(" - " + m.playing.Artist))
		}
		b.WriteString("\n")
		b.WriteString(m.renderProgress())
		b.WriteString("\n")
	}
	if m.err != nil {
		b.WriteString(errorStyle.Render("Error: " + m.err.Error()))
	} else {
		b.WriteString(dimStyle.Render(m.status))
	}
	b.WriteString("\n")
	b.WriteString(dimStyle.Render("/ search  j/k move  enter play  space pause  h/l seek  +/- volume  n next  q quit"))
	return b.String()
}

func (m Model) renderProgress() string {
	width := m.width - 24
	if width < 12 {
		width = 12
	}
	if width > 60 {
		width = 60
	}
	ratio := 0.0
	if m.duration > 0 {
		ratio = min(1, max(0, float64(m.position)/float64(m.duration)))
	}
	filled := int(float64(width) * ratio)
	bar := playingStyle.Render(strings.Repeat("━", filled)) + dimStyle.Render(strings.Repeat("─", width-filled))
	return fmt.Sprintf("%s  %s / %s  vol %d%%", bar, durationText(m.position), durationText(m.duration), m.volume)
}

func (m Model) renderResults() string {
	available := m.height - 10
	if available < 3 {
		available = 3
	}
	start := 0
	if m.selected >= available {
		start = m.selected - available + 1
	}
	end := min(len(m.results), start+available)

	var b strings.Builder
	for i := start; i < end; i++ {
		track := m.results[i]
		cursor := "  "
		style := lipgloss.NewStyle()
		if i == m.selected {
			cursor = "> "
			style = selectedStyle
		}
		line := fmt.Sprintf("%s%-7s %s", cursor, track.DurationText(), track.Title)
		if track.Artist != "" {
			line += "  " + dimStyle.Render(track.Artist)
		}
		b.WriteString(style.Render(line))
		b.WriteByte('\n')
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func (m Model) playSelectedCmd() tea.Cmd {
	if len(m.results) == 0 || m.selected < 0 || m.selected >= len(m.results) {
		return nil
	}
	track := m.results[m.selected]
	return func() tea.Msg {
		return playbackMsg{track: track, err: m.player.Play(track)}
	}
}

func searchCmd(searcher youtube.Searcher, query string) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		tracks, err := searcher.Search(ctx, query)
		return searchResultMsg{tracks: tracks, err: err}
	}
}

func togglePauseCmd(p player.Player) tea.Cmd {
	return func() tea.Msg {
		paused, err := p.TogglePause()
		return playbackMsg{paused: &paused, err: err}
	}
}

func getPlayerStateCmd(p player.Player) tea.Cmd {
	return func() tea.Msg {
		state, err := p.State()
		return playerStateMsg{state: state, err: err}
	}
}

func playerActionCmd(action func() error, status string) tea.Cmd {
	return func() tea.Msg {
		return playerActionMsg{status: status, err: action()}
	}
}

func pollPlayerCmd() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg {
		return pollPlayerMsg{}
	})
}

func durationText(duration time.Duration) string {
	if duration < 0 {
		duration = 0
	}
	total := int(duration.Seconds())
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}
