package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/help"
	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/table"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"ytmx/internal/lastfm"
	"ytmx/internal/player"
	"ytmx/internal/youtube"
)

const (
	screenPadding        = 2
	resultsPerPage       = 20
	tableArtistThreshold = 72
)

var (
	rosewaterColor = lipgloss.Color("#f5e0dc")
	mauveColor     = lipgloss.Color("#cba6f7")
	redColor       = lipgloss.Color("#f38ba8")
	greenColor     = lipgloss.Color("#a6e3a1")
	tealColor      = lipgloss.Color("#94e2d5")
	textColor      = lipgloss.Color("#cdd6f4")
	subtextColor   = lipgloss.Color("#a6adc8")
	overlayColor   = lipgloss.Color("#6c7086")
	surfaceColor   = lipgloss.Color("#313244")
	borderColor    = lipgloss.Color("#45475a")

	titleStyle    = lipgloss.NewStyle().Bold(true).Foreground(mauveColor)
	sectionStyle  = lipgloss.NewStyle().Bold(true).Foreground(rosewaterColor)
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(textColor).Background(surfaceColor)
	dimStyle      = lipgloss.NewStyle().Foreground(subtextColor)
	errorStyle    = lipgloss.NewStyle().Bold(true).Foreground(redColor)
	playingStyle  = lipgloss.NewStyle().Bold(true).Foreground(greenColor)
	keyStyle      = lipgloss.NewStyle().Bold(true).Foreground(mauveColor)
	borderStyle   = lipgloss.NewStyle().Foreground(borderColor)
)

type searchResultMsg struct {
	query   string
	page    int
	tracks  []youtube.Track
	hasNext bool
	err     error
}

type playbackMsg struct {
	track     youtube.Track
	paused    *bool
	startedAt time.Time
	err       error
}

type playerStateMsg struct {
	state player.State
	err   error
}

type playerActionMsg struct {
	status string
	err    error
}

type stoppedMsg struct {
	err error
}

type lastFMMsg struct {
	action string
	err    error
}

type lastFMBeginMsg struct {
	url string
	err error
}

type lastFMFinishMsg struct {
	err error
}

type lastFMOpenMsg struct {
	err error
}

type lastFMProfileMsg struct {
	profile lastfm.Profile
	err     error
}

type lastFMDisconnectMsg struct {
	err error
}

type pollPlayerMsg struct{}

type repeatMode int

const (
	repeatOff repeatMode = iota
	repeatAll
	repeatOne
)

func (r repeatMode) String() string {
	switch r {
	case repeatAll:
		return "all"
	case repeatOne:
		return "one"
	default:
		return "off"
	}
}

type keyMap struct {
	search     key.Binding
	move       key.Binding
	play       key.Binding
	pause      key.Binding
	previous   key.Binding
	next       key.Binding
	stop       key.Binding
	repeat     key.Binding
	seek       key.Binding
	volume     key.Binding
	page       key.Binding
	resultPage key.Binding
	topBottom  key.Binding
	showHelp   key.Binding
	connect    key.Binding
	quit       key.Binding
}

func newKeyMap() keyMap {
	return keyMap{
		search:     key.NewBinding(key.WithKeys("/", "tab"), key.WithHelp("/", "search")),
		move:       key.NewBinding(key.WithKeys("j", "k", "up", "down"), key.WithHelp("j/k", "move")),
		play:       key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "play")),
		pause:      key.NewBinding(key.WithKeys(" "), key.WithHelp("space", "play/pause")),
		previous:   key.NewBinding(key.WithKeys("p"), key.WithHelp("p", "prev")),
		next:       key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "next")),
		stop:       key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "stop")),
		repeat:     key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "repeat: off")),
		seek:       key.NewBinding(key.WithKeys("h", "l", "left", "right"), key.WithHelp("h/l", "seek")),
		volume:     key.NewBinding(key.WithKeys("-", "_", "+", "="), key.WithHelp("-/+", "volume")),
		page:       key.NewBinding(key.WithKeys("pgup", "pgdown", "ctrl+u", "ctrl+d"), key.WithHelp("pgup/dn", "page")),
		resultPage: key.NewBinding(key.WithKeys("[", "]"), key.WithHelp("[/]", "results page")),
		topBottom:  key.NewBinding(key.WithKeys("home", "end", "g", "G"), key.WithHelp("g/G", "top/bottom")),
		showHelp:   key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "more")),
		connect:    key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "Last.fm")),
		quit:       key.NewBinding(key.WithKeys("q", "ctrl+c", "esc"), key.WithHelp("q", "quit")),
	}
}

func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.search, k.move, k.play, k.pause, k.seek, k.volume, k.connect, k.showHelp, k.quit}
}

func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.search, k.move, k.page, k.resultPage, k.topBottom},
		{k.play, k.pause, k.previous, k.next, k.stop, k.repeat},
		{k.seek, k.volume, k.connect, k.showHelp, k.quit},
	}
}

type playerKeyMap struct {
	previous key.Binding
	pause    key.Binding
	next     key.Binding
	stop     key.Binding
	repeat   key.Binding
}

func (k playerKeyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.previous, k.pause, k.next, k.stop, k.repeat}
}

func (k playerKeyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{k.ShortHelp()}
}

type Model struct {
	searcher  youtube.Searcher
	player    player.Player
	scrobbler lastfm.Scrobbler
	connector lastfm.Connector
	input     textinput.Model
	spinner   spinner.Model
	table     table.Model
	progress  progress.Model
	help      help.Model
	keys      keyMap

	results          []youtube.Track
	selected         int
	query            string
	page             int
	hasNext          bool
	playing          *youtube.Track
	paused           bool
	position         time.Duration
	duration         time.Duration
	bitrate          int
	volume           int
	startedAt        time.Time
	scrobbled        bool
	listened         time.Duration
	observedAt       time.Time
	observedPosition time.Duration
	observedPaused   bool
	lastFMURL        string
	lastFMConnecting bool
	lastFMProfile    lastfm.Profile
	lastFMPanel      bool
	loading          bool
	repeat           repeatMode
	status           string
	err              error
	width            int
	height           int
}

func New(searcher youtube.Searcher, p player.Player) Model {
	return newModel(searcher, p, nil, nil)
}

func NewWithScrobbler(searcher youtube.Searcher, p player.Player, scrobbler lastfm.Scrobbler) Model {
	return newModel(searcher, p, scrobbler, nil)
}

func NewWithLastFM(searcher youtube.Searcher, p player.Player, connector lastfm.Connector) Model {
	var scrobbler lastfm.Scrobbler
	if connector != nil && connector.Connected() {
		scrobbler = connector
	}
	return newModel(searcher, p, scrobbler, connector)
}

func newModel(searcher youtube.Searcher, p player.Player, scrobbler lastfm.Scrobbler, connector lastfm.Connector) Model {
	input := textinput.New()
	input.Placeholder = "Search songs, artists, albums..."
	input.Prompt = "/ "
	input.CharLimit = 200
	input.PromptStyle = keyStyle
	input.TextStyle = lipgloss.NewStyle().Foreground(textColor)
	input.PlaceholderStyle = lipgloss.NewStyle().Foreground(overlayColor)
	input.Cursor.Style = lipgloss.NewStyle().Foreground(tealColor)
	input.Focus()

	spin := spinner.New()
	spin.Spinner = spinner.Dot
	spin.Style = lipgloss.NewStyle().Foreground(tealColor)

	keys := newKeyMap()
	trackTable := table.New(
		table.WithColumns(trackColumns(80-2*screenPadding)),
		table.WithFocused(false),
		table.WithKeyMap(trackTableKeyMap()),
		table.WithStyles(trackTableStyles()),
	)

	progressBar := progress.New(
		progress.WithScaledGradient(string(mauveColor), string(tealColor)),
		progress.WithFillCharacters('━', '─'),
		progress.WithoutPercentage(),
	)
	progressBar.EmptyColor = string(borderColor)

	helpView := help.New()
	helpView.ShortSeparator = "   "
	helpView.Styles.ShortKey = keyStyle
	helpView.Styles.ShortDesc = dimStyle
	helpView.Styles.ShortSeparator = dimStyle
	helpView.Styles.Ellipsis = dimStyle

	return Model{
		searcher:  searcher,
		player:    p,
		scrobbler: scrobbler,
		connector: connector,
		input:     input,
		spinner:   spin,
		table:     trackTable,
		progress:  progressBar,
		help:      helpView,
		keys:      keys,
		volume:    100,
		status:    "Type a query and press enter",
	}
}

func (m Model) Init() tea.Cmd {
	var profileCmd tea.Cmd
	if m.connector != nil && m.connector.Connected() {
		profileCmd = lastFMProfileCmd(m.connector)
	}
	return tea.Batch(textinput.Blink, pollPlayerCmd(), profileCmd)
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.configureComponents()
		return m, tea.ClearScreen
	case searchResultMsg:
		m.loading = false
		m.err = msg.err
		if msg.err != nil {
			m.status = m.pageStatus()
			return m, nil
		}
		m.query = msg.query
		m.page = msg.page
		m.hasNext = msg.hasNext
		m.results = msg.tracks
		m.selected = 0
		m.configureComponents()
		m.status = m.pageStatus()
		m.input.Blur()
		m.table.Focus()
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
			m.startedAt = msg.startedAt
			m.scrobbled = false
			m.listened = 0
			m.observedAt = msg.startedAt
			m.observedPosition = 0
			m.observedPaused = false
			m.status = "Playing"
		}
		if m.scrobbler != nil && msg.paused == nil {
			return m, tea.Batch(getPlayerStateCmd(m.player), updateNowPlayingCmd(m.scrobbler, msg.track))
		}
		return m, getPlayerStateCmd(m.player)
	case playerStateMsg:
		if msg.err == nil {
			m.err = nil
			m.observePlayback(msg.state, time.Now())
			m.position = msg.state.Position
			m.duration = msg.state.Duration
			m.bitrate = msg.state.AudioBitrate
			m.volume = msg.state.Volume
			m.paused = msg.state.Paused
			var scrobbleCmd tea.Cmd
			if m.shouldScrobble() {
				m.scrobbled = true
				track := *m.playing
				if m.duration > 0 {
					track.Duration = m.duration
				}
				scrobbleCmd = scrobbleTrackCmd(m.scrobbler, track, m.startedAt)
			}
			if msg.state.Idle && m.playing != nil {
				updated, cmd := m.handlePlaybackEnd()
				return updated, tea.Batch(scrobbleCmd, cmd)
			}
			if scrobbleCmd != nil {
				return m, tea.Batch(scrobbleCmd, pollPlayerCmd())
			}
		} else if m.playing != nil {
			if errors.Is(msg.err, player.ErrNotPlaying) {
				m.err = nil
				return m.handlePlaybackEnd()
			} else if strings.Contains(msg.err.Error(), "property unavailable") {
				m.err = nil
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
	case stoppedMsg:
		m.err = msg.err
		if msg.err == nil {
			m.clearPlayback()
			m.status = "Stopped"
		}
		return m, nil
	case lastFMMsg:
		if msg.err != nil {
			m.status = "Last.fm " + msg.action + " failed: " + msg.err.Error()
		} else if msg.action == "scrobble" {
			m.status = "Scrobbled to Last.fm"
		}
		return m, nil
	case lastFMBeginMsg:
		m.lastFMConnecting = false
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.lastFMURL = msg.url
		m.status = "Authorize Last.fm, then press Enter"
		return m, nil
	case lastFMFinishMsg:
		m.lastFMConnecting = false
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.scrobbler = m.connector
		m.lastFMURL = ""
		m.err = nil
		m.status = "Last.fm connected"
		return m, lastFMProfileCmd(m.connector)
	case lastFMOpenMsg:
		if msg.err != nil {
			m.err = msg.err
		} else {
			m.status = "Opened Last.fm authorization in browser"
		}
		return m, nil
	case lastFMProfileMsg:
		if msg.err != nil {
			m.status = "Last.fm profile unavailable: " + msg.err.Error()
			return m, nil
		}
		m.lastFMProfile = msg.profile
		m.status = "Last.fm connected as " + msg.profile.Username
		return m, nil
	case lastFMDisconnectMsg:
		if msg.err != nil {
			m.err = msg.err
			return m, nil
		}
		m.scrobbler = nil
		m.lastFMProfile = lastfm.Profile{}
		m.lastFMPanel = false
		m.err = nil
		m.status = "Last.fm disconnected"
		return m, nil
	case pollPlayerMsg:
		if m.playing == nil {
			return m, pollPlayerCmd()
		}
		return m, getPlayerStateCmd(m.player)
	case tea.KeyMsg:
		if m.lastFMURL != "" {
			switch msg.String() {
			case "esc":
				m.lastFMURL = ""
				m.lastFMConnecting = false
				m.status = "Last.fm connection cancelled"
				return m, nil
			case "o":
				return m, openURLCmd(m.lastFMURL)
			case "enter":
				if m.lastFMConnecting {
					return m, nil
				}
				m.lastFMConnecting = true
				m.err = nil
				m.status = "Finishing Last.fm connection..."
				return m, finishLastFMConnectCmd(m.connector)
			}
			return m, nil
		}
		if m.lastFMPanel {
			switch msg.String() {
			case "esc", "c":
				m.lastFMPanel = false
				return m, nil
			case "d":
				m.err = nil
				m.status = "Disconnecting Last.fm..."
				return m, disconnectLastFMCmd(m.connector)
			}
			return m, nil
		}
		if m.input.Focused() {
			switch msg.String() {
			case "ctrl+c", "esc":
				return m, tea.Quit
			case "c":
				if m.input.Value() == "" {
					m.input.Blur()
					return m.beginLastFMConnect()
				}
			case "enter":
				if isLastFMConnectCommand(m.input.Value()) {
					m.input.Blur()
					return m.beginLastFMConnect()
				}
				if isLastFMDisconnectCommand(m.input.Value()) {
					m.input.Blur()
					return m.disconnectLastFM()
				}
				if strings.TrimSpace(m.input.Value()) == "" || m.loading {
					return m, nil
				}
				m.loading = true
				m.err = nil
				m.status = "Searching page 1..."
				return m, tea.Batch(m.spinner.Tick, searchCmd(m.searcher, m.input.Value(), 1))
			case "tab", "down":
				if len(m.results) > 0 {
					m.input.Blur()
					m.table.Focus()
				}
				return m, nil
			}
		} else {
			switch msg.String() {
			case "q", "ctrl+c", "esc":
				return m, tea.Quit
			case "?":
				m.help.ShowAll = !m.help.ShowAll
				return m, nil
			case "c":
				return m.beginLastFMConnect()
			case "/", "tab":
				m.input.Focus()
				m.table.Blur()
				return m, textinput.Blink
			case "enter":
				return m, m.playSelectedCmd()
			case " ":
				return m, togglePauseCmd(m.player)
			case "s":
				return m, m.stopCmd()
			case "r":
				m.cycleRepeat()
				return m, nil
			case "h", "left":
				return m, playerActionCmd(func() error { return m.player.Seek(-10 * time.Second) }, "Seeked back 10s")
			case "l", "right":
				return m, playerActionCmd(func() error { return m.player.Seek(10 * time.Second) }, "Seeked forward 10s")
			case "-", "_":
				return m, playerActionCmd(func() error { return m.player.AdjustVolume(-5) }, "Volume down")
			case "+", "=":
				return m, playerActionCmd(func() error { return m.player.AdjustVolume(5) }, "Volume up")
			case "n":
				return m.playRelative(1)
			case "p":
				return m.playRelative(-1)
			case "]":
				return m, m.changeSearchPage(1)
			case "[":
				return m, m.changeSearchPage(-1)
			}
			var cmd tea.Cmd
			m.table, cmd = m.table.Update(msg)
			m.selected = m.table.Cursor()
			return m, cmd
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
	width := m.contentWidth()
	if m.width > 0 && m.width < 42 {
		return lipgloss.NewStyle().Width(max(1, m.width)).Render("ytmx needs a terminal at least 42 columns wide")
	}
	if m.height > 0 && m.height < 15 {
		return "ytmx needs a terminal at least 15 rows tall"
	}

	m.configureComponents()
	status := m.renderStatus(width)
	bottom := m.renderPlayer(width) + "\n" + status + "\n" + m.renderFooter(width)

	var resultsSection string
	if m.lastFMURL != "" {
		resultsSection = m.renderLastFMConnect(width)
	} else if m.lastFMPanel {
		resultsSection = m.renderLastFMAccount(width)
	} else if m.loading {
		resultsSection = sectionStyle.Render("TRACKS") + "\n" +
			m.spinner.View() + " Searching YouTube..."
	} else if len(m.results) > 0 {
		resultsSection = sectionStyle.Render("TRACKS") + "\n" + m.renderTable(width)
	} else if m.query != "" {
		resultsSection = sectionStyle.Render("TRACKS") + "\n" +
			dimStyle.Render("No results found.")
	}

	top := m.renderHeader(width) + "\n" + m.input.View()
	if resultsSection != "" {
		top += "\n" + resultsSection
	} else {
		top += "\n"
	}

	spacer := max(1, m.height-lipgloss.Height(top)-lipgloss.Height(bottom))
	layout := top + strings.Repeat("\n", spacer) + bottom
	return indentLines(layout, screenPadding)
}

func (m Model) renderProgress() string {
	return m.renderProgressWidth(m.contentWidth())
}

func (m Model) renderProgressWidth(totalWidth int) string {
	timing := fmt.Sprintf("  %s / %s  vol %d%%", durationText(m.position), durationText(m.duration), m.volume)
	if m.bitrate > 0 {
		timing += fmt.Sprintf("  %d kbps", (m.bitrate+500)/1000)
	}
	if lipgloss.Width(timing)+4 > totalWidth {
		timing = fmt.Sprintf("  %s/%s", durationText(m.position), durationText(m.duration))
	}
	if lipgloss.Width(timing)+4 > totalWidth {
		timing = truncate(timing, max(0, totalWidth-4))
	}
	width := max(1, totalWidth-lipgloss.Width(timing))
	ratio := 0.0
	if m.duration > 0 {
		ratio = min(1, max(0, float64(m.position)/float64(m.duration)))
	}
	progressBar := m.progress
	progressBar.Width = width
	bar := progressBar.ViewAs(ratio)
	return bar + timing
}

func (m Model) renderHeader(width int) string {
	title := titleStyle.Render("ytmx")
	taglineText := "music, minus the noise"
	if m.lastFMProfile.Username != "" {
		taglineText = fmt.Sprintf("hello, %s · %d scrobbles", m.lastFMProfile.Username, m.lastFMProfile.Playcount)
	}
	tagline := dimStyle.Render(taglineText)
	if lipgloss.Width(title)+lipgloss.Width(tagline)+2 > width {
		return title
	}
	gap := max(1, width-lipgloss.Width(title)-lipgloss.Width(tagline))
	return title + strings.Repeat(" ", gap) + tagline
}

func (m Model) renderPlayer(width int) string {
	state := dimStyle.Render("IDLE")
	trackTitle := "Nothing playing"
	if m.playing != nil {
		label := "PLAYING"
		if m.paused {
			label = "PAUSED"
		}
		state = playingStyle.Render(label)
		track := m.playing.Title
		if m.playing.Artist != "" {
			track += " - " + m.playing.Artist
		}
		trackTitle = track
	}

	innerWidth := max(1, width-4)
	titleWidth := max(1, innerWidth-lipgloss.Width(state)-2)
	title := truncateTerminal(trackTitle, titleWidth, "...")
	if m.playing == nil {
		title = dimStyle.Render(title)
	}
	playerHelp := m.help
	playerHelp.Width = innerWidth
	playerHelp.ShowAll = false
	controls := playerHelp.View(playerKeyMap{
		previous: m.keys.previous,
		pause:    m.keys.pause,
		next:     m.keys.next,
		stop:     m.keys.stop,
		repeat:   m.keys.repeat,
	})
	body := state + "  " + title + "\n" + m.renderProgressWidth(innerWidth) + "\n" + truncateANSI(controls, innerWidth)
	return renderBox(strings.Split(body, "\n"), width)
}

func (m Model) renderFooter(width int) string {
	helpView := m.help
	helpView.Width = width
	helpView.ShowAll = m.help.ShowAll && (m.height == 0 || m.height >= 20)
	return truncateANSI(helpView.View(m.keys), width)
}

func (m Model) renderLastFMConnect(width int) string {
	link := ansi.SetHyperlink(m.lastFMURL) + keyStyle.Render("Open Last.fm login") + ansi.ResetHyperlink()
	status := "o open browser   enter finish connection   esc cancel"
	if m.lastFMConnecting {
		status = m.spinner.View() + " Finishing Last.fm connection..."
	}
	return renderBox([]string{
		sectionStyle.Render("CONNECT LAST.FM"),
		link,
		dimStyle.Render(status),
	}, width)
}

func (m Model) renderLastFMAccount(width int) string {
	name := m.lastFMProfile.Username
	if name == "" {
		name = "connected user"
	}
	details := fmt.Sprintf("hello, %s", name)
	if m.lastFMProfile.Playcount > 0 {
		details += fmt.Sprintf(" · %d scrobbles", m.lastFMProfile.Playcount)
	}
	lines := []string{
		sectionStyle.Render("LAST.FM ACCOUNT"),
		truncateTerminal(details, max(1, width-4), "..."),
	}
	if m.lastFMProfile.RealName != "" {
		lines = append(lines, truncateTerminal("name: "+m.lastFMProfile.RealName, max(1, width-4), "..."))
	}
	if m.lastFMProfile.Country != "" {
		lines = append(lines, truncateTerminal("country: "+m.lastFMProfile.Country, max(1, width-4), "..."))
	}
	if m.lastFMProfile.URL != "" {
		lines = append(lines, ansi.SetHyperlink(m.lastFMProfile.URL)+keyStyle.Render("Open Last.fm profile")+ansi.ResetHyperlink())
	}
	lines = append(lines, dimStyle.Render("d disconnect   esc close"))
	return renderBox(lines, width)
}

func (m Model) renderStatus(width int) string {
	if m.err != nil {
		return errorStyle.Render(truncate("Error: "+m.err.Error(), width))
	}
	return dimStyle.Render(truncate(m.status, width))
}

func (m Model) renderTable(width int) string {
	columns := m.table.Columns()
	rows := m.table.Rows()
	visibleRows := max(1, m.table.Height())
	start := max(0, m.selected-visibleRows+1)
	end := min(len(rows), start+visibleRows)

	lines := []string{renderTableRow(table.Row(columnTitles(columns)), columns, trackTableStyles().Header, width-4)}
	for i := start; i < end; i++ {
		style := trackTableStyles().Cell
		if i == m.selected {
			style = selectedStyle
		}
		lines = append(lines, renderTableRow(rows[i], columns, style, width-4))
	}
	for len(lines) < visibleRows+1 {
		lines = append(lines, "")
	}
	return renderBox(lines, width)
}

func (m Model) contentWidth() int {
	if m.width <= 0 {
		return 80 - 2*screenPadding
	}
	return max(1, m.width-2*screenPadding)
}

func (m *Model) configureComponents() {
	width := m.contentWidth()
	m.input.Width = max(10, width-3)
	m.help.Width = width

	tableHeight := 8
	if m.height > 0 {
		bottom := m.renderPlayer(width) + "\n" + m.renderStatus(width) + "\n" + m.renderFooter(width)
		const fixedTopHeight = 3 // header, search input, and TRACKS heading
		const minimumSpacer = 1
		tableHeight = max(4, m.height-fixedTopHeight-lipgloss.Height(bottom)-minimumSpacer)
	}
	rows := trackRows(m.results, tableInnerWidth(width), resultStartIndex(m.page))
	m.table.SetRows(nil)
	m.configureTable(tableHeight)
	m.table.SetRows(rows)
	m.table.SetCursor(m.selected)
}

func (m Model) playRelative(delta int) (tea.Model, tea.Cmd) {
	if len(m.results) == 0 {
		return m, nil
	}
	m.selected = (m.selected + delta + len(m.results)) % len(m.results)
	m.table.SetCursor(m.selected)
	return m, m.playSelectedCmd()
}

func (m *Model) cycleRepeat() {
	m.repeat = (m.repeat + 1) % 3
	m.keys.repeat.SetHelp("r", "repeat: "+m.repeat.String())
	m.status = "Repeat " + m.repeat.String()
}

func (m Model) handlePlaybackEnd() (tea.Model, tea.Cmd) {
	ended := m.playing
	m.clearPlayback()
	if ended == nil {
		m.status = "Playback ended"
		return m, pollPlayerCmd()
	}

	switch m.repeat {
	case repeatOne:
		m.status = "Repeating track"
		return m, playTrackCmd(m.player, *ended)
	case repeatAll:
		if len(m.results) == 0 {
			m.status = "Playback ended"
			return m, pollPlayerCmd()
		}
		m.selected = (m.trackIndex(*ended) + 1) % len(m.results)
		m.table.SetCursor(m.selected)
		m.status = "Playing next track"
		return m, m.playSelectedCmd()
	default:
		m.status = "Playback ended"
		return m, pollPlayerCmd()
	}
}

func (m Model) trackIndex(track youtube.Track) int {
	for i, candidate := range m.results {
		if (candidate.ID != "" && candidate.ID == track.ID) ||
			(candidate.URL != "" && candidate.URL == track.URL) {
			return i
		}
	}
	return m.selected
}

func (m *Model) changeSearchPage(delta int) tea.Cmd {
	if m.loading || m.query == "" {
		return nil
	}
	nextPage := m.page + delta
	if nextPage < 1 || delta > 0 && !m.hasNext {
		return nil
	}
	m.loading = true
	m.err = nil
	m.status = fmt.Sprintf("Searching page %d...", nextPage)
	return tea.Batch(m.spinner.Tick, searchCmd(m.searcher, m.query, nextPage))
}

func (m Model) pageStatus() string {
	status := fmt.Sprintf("Page %d - %d results", max(1, m.page), len(m.results))
	if m.hasNext {
		status += " - ] next page"
	}
	if m.page > 1 {
		status += " - [ previous page"
	}
	return status
}

func (m *Model) configureTable(height int) {
	width := m.contentWidth()
	innerWidth := tableInnerWidth(width)
	m.table.SetColumns(trackColumns(innerWidth))
	m.table.SetWidth(innerWidth)
	m.table.SetHeight(max(2, height-2))
	styles := trackTableStyles()
	styles.Selected = styles.Selected.Width(innerWidth)
	m.table.SetStyles(styles)
}

func tableInnerWidth(width int) int {
	return max(1, width-4)
}

func trackTableKeyMap() table.KeyMap {
	keys := table.DefaultKeyMap()
	keys.PageDown.SetKeys("pgdown")
	keys.PageUp.SetKeys("pgup")
	return keys
}

func trackTableStyles() table.Styles {
	return table.Styles{
		Header:   lipgloss.NewStyle().Bold(true).Foreground(subtextColor).Padding(0, 1),
		Cell:     lipgloss.NewStyle().Padding(0, 1),
		Selected: selectedStyle,
	}
}

func trackColumns(width int) []table.Column {
	const (
		cellFrameWidth = 2
		numberWidth    = 3
		durationWidth  = 7
	)

	if width < tableArtistThreshold {
		titleWidth := max(8, width-numberWidth-durationWidth-3*cellFrameWidth)
		return []table.Column{
			{Title: "#", Width: numberWidth},
			{Title: "TRACK", Width: titleWidth},
			{Title: "TIME", Width: durationWidth},
		}
	}

	artistWidth := min(30, max(14, width/5))
	titleWidth := max(12, width-numberWidth-durationWidth-artistWidth-4*cellFrameWidth)
	return []table.Column{
		{Title: "#", Width: numberWidth},
		{Title: "TRACK", Width: titleWidth},
		{Title: "ARTIST", Width: artistWidth},
		{Title: "TIME", Width: durationWidth},
	}
}

func trackRows(tracks []youtube.Track, width, startIndex int) []table.Row {
	rows := make([]table.Row, 0, len(tracks))
	for i, track := range tracks {
		row := table.Row{fmt.Sprintf("%02d", startIndex+i), track.Title}
		if width >= tableArtistThreshold {
			row = append(row, track.Artist)
		}
		row = append(row, track.DurationText())
		rows = append(rows, row)
	}
	return rows
}

func columnTitles(columns []table.Column) []string {
	titles := make([]string, len(columns))
	for i, column := range columns {
		titles[i] = column.Title
	}
	return titles
}

func renderTableRow(row table.Row, columns []table.Column, style lipgloss.Style, width int) string {
	var line strings.Builder
	for i, column := range columns {
		value := ""
		if i < len(row) {
			value = row[i]
		}
		value = truncateTerminal(value, column.Width, "…")
		line.WriteString(" ")
		line.WriteString(padTerminal(value, column.Width))
		line.WriteString(" ")
	}
	rendered := padTerminal(line.String(), width)
	return style.UnsetPadding().UnsetWidth().UnsetMaxWidth().Render(rendered)
}

func renderBox(lines []string, width int) string {
	width = max(4, width)
	contentWidth := width - 4
	top := borderStyle.Render("╭" + strings.Repeat("─", width-2) + "╮")
	bottom := borderStyle.Render("╰" + strings.Repeat("─", width-2) + "╯")
	left := borderStyle.Render("│")
	right := borderStyle.Render("│")

	rendered := make([]string, 0, len(lines)+2)
	rendered = append(rendered, top)
	for _, line := range lines {
		rendered = append(rendered, left+" "+padTerminal(line, contentWidth)+" "+right)
	}
	rendered = append(rendered, bottom)
	return strings.Join(rendered, "\n")
}

func indentLines(s string, width int) string {
	padding := strings.Repeat(" ", max(0, width))
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = padding + lines[i]
	}
	return strings.Join(lines, "\n")
}

func padTerminal(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-terminalTextWidth(s)))
}

func truncateTerminal(s string, width int, tail string) string {
	if width <= 0 {
		return ""
	}
	if terminalTextWidth(s) <= width {
		return s
	}

	tailWidth := terminalTextWidth(tail)
	if tailWidth > width {
		return ""
	}

	var truncated strings.Builder
	used := 0
	for _, r := range s {
		runeWidth := terminalRuneWidth(r)
		if used+runeWidth > width-tailWidth {
			break
		}
		truncated.WriteRune(r)
		used += runeWidth
	}
	truncated.WriteString(tail)
	return truncated.String()
}

func terminalTextWidth(s string) int {
	width := 0
	for _, r := range ansi.Strip(s) {
		width += terminalRuneWidth(r)
	}
	return width
}

func terminalRuneWidth(r rune) int {
	// VTE-style terminals reserve cells for Indic marks instead of treating
	// the full grapheme as one cell. Conservative sizing prevents line wraps.
	if isIndicRune(r) {
		return 1
	}
	return ansi.StringWidth(string(r))
}

func isIndicRune(r rune) bool {
	return r >= '\u0900' && r <= '\u0dff' ||
		r >= '\u1cd0' && r <= '\u1cff' ||
		r >= '\ua8e0' && r <= '\ua8ff' ||
		r >= '\U00011b00' && r <= '\U00011b5f'
}

func resultStartIndex(page int) int {
	return (max(1, page)-1)*resultsPerPage + 1
}

func (m Model) stopCmd() tea.Cmd {
	return func() tea.Msg {
		return stoppedMsg{err: m.player.Stop()}
	}
}

func (m *Model) clearPlayback() {
	m.playing = nil
	m.paused = false
	m.position = 0
	m.duration = 0
	m.bitrate = 0
	m.startedAt = time.Time{}
	m.scrobbled = false
	m.listened = 0
	m.observedAt = time.Time{}
	m.observedPosition = 0
	m.observedPaused = false
}

func (m Model) shouldScrobble() bool {
	if m.scrobbler == nil || m.scrobbled || m.playing == nil || m.startedAt.IsZero() {
		return false
	}
	if m.playing.Title == "" || m.playing.Artist == "" {
		return false
	}
	duration := m.duration
	if duration <= 0 {
		duration = m.playing.Duration
	}
	if duration <= 30*time.Second {
		return false
	}
	threshold := min(duration/2, 4*time.Minute)
	return m.listened >= threshold
}

func (m Model) beginLastFMConnect() (tea.Model, tea.Cmd) {
	if m.connector == nil {
		m.status = "Set LASTFM_API_KEY and LASTFM_API_SECRET to connect Last.fm"
		return m, nil
	}
	if m.connector.Connected() {
		m.lastFMPanel = true
		m.status = "Last.fm account"
		return m, nil
	}
	m.lastFMConnecting = true
	m.err = nil
	m.status = "Starting Last.fm connection..."
	return m, beginLastFMConnectCmd(m.connector)
}

func isLastFMConnectCommand(value string) bool {
	switch strings.TrimSpace(value) {
	case "lastfm-connect", "/lastfm-connect", ":lastfm-connect":
		return true
	default:
		return false
	}
}

func isLastFMDisconnectCommand(value string) bool {
	switch strings.TrimSpace(value) {
	case "lastfm-disconnect", "/lastfm-disconnect", ":lastfm-disconnect":
		return true
	default:
		return false
	}
}

func (m Model) disconnectLastFM() (tea.Model, tea.Cmd) {
	if m.connector == nil || !m.connector.Connected() {
		m.status = "Last.fm is not connected"
		return m, nil
	}
	m.err = nil
	m.status = "Disconnecting Last.fm..."
	return m, disconnectLastFMCmd(m.connector)
}

func (m *Model) observePlayback(state player.State, now time.Time) {
	if m.playing != nil && !m.observedAt.IsZero() && !m.observedPaused {
		positionDelta := state.Position - m.observedPosition
		wallDelta := now.Sub(m.observedAt)
		if positionDelta > 0 && wallDelta > 0 {
			m.listened += min(positionDelta, wallDelta)
		}
	}
	m.observedAt = now
	m.observedPosition = state.Position
	m.observedPaused = state.Paused
}

func (m Model) playSelectedCmd() tea.Cmd {
	if len(m.results) == 0 || m.selected < 0 || m.selected >= len(m.results) {
		return nil
	}
	track := m.results[m.selected]
	return playTrackCmd(m.player, track)
}

func playTrackCmd(p player.Player, track youtube.Track) tea.Cmd {
	return func() tea.Msg {
		startedAt := time.Now()
		return playbackMsg{track: track, startedAt: startedAt, err: p.Play(track)}
	}
}

func updateNowPlayingCmd(scrobbler lastfm.Scrobbler, track youtube.Track) tea.Cmd {
	return func() tea.Msg {
		return lastFMMsg{action: "now playing", err: scrobbler.UpdateNowPlaying(track)}
	}
}

func scrobbleTrackCmd(scrobbler lastfm.Scrobbler, track youtube.Track, startedAt time.Time) tea.Cmd {
	return func() tea.Msg {
		return lastFMMsg{action: "scrobble", err: scrobbler.Scrobble(track, startedAt)}
	}
}

func beginLastFMConnectCmd(connector lastfm.Connector) tea.Cmd {
	return func() tea.Msg {
		url, err := connector.BeginAuthorization()
		return lastFMBeginMsg{url: url, err: err}
	}
}

func finishLastFMConnectCmd(connector lastfm.Connector) tea.Cmd {
	return func() tea.Msg {
		return lastFMFinishMsg{err: connector.FinishAuthorization()}
	}
}

func lastFMProfileCmd(connector lastfm.Connector) tea.Cmd {
	return func() tea.Msg {
		profile, err := connector.Profile()
		return lastFMProfileMsg{profile: profile, err: err}
	}
}

func disconnectLastFMCmd(connector lastfm.Connector) tea.Cmd {
	return func() tea.Msg {
		return lastFMDisconnectMsg{err: connector.Disconnect()}
	}
}

func openURLCmd(url string) tea.Cmd {
	return func() tea.Msg {
		return lastFMOpenMsg{err: openURL(url)}
	}
}

func searchCmd(searcher youtube.Searcher, query string, page int) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		result, err := searcher.Search(ctx, query, page)
		return searchResultMsg{query: query, page: page, tracks: result.Tracks, hasNext: result.HasNext, err: err}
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

func truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) <= width {
		return s
	}
	if width <= 3 {
		return strings.Repeat(".", width)
	}

	var b strings.Builder
	for _, r := range s {
		if lipgloss.Width(b.String()+string(r)) > width-3 {
			break
		}
		b.WriteRune(r)
	}
	return b.String() + "..."
}

func truncateANSI(s string, width int) string {
	return lipgloss.NewStyle().MaxWidth(width).Render(s)
}
