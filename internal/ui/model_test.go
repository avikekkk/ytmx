package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"ytmx/internal/lastfm"
	"ytmx/internal/player"
	"ytmx/internal/youtube"
)

type fakeSearcher struct {
	tracks []youtube.Track
}

func (f fakeSearcher) Search(context.Context, string, int) (youtube.SearchPage, error) {
	return youtube.SearchPage{Tracks: f.tracks}, nil
}

type pagingSearcher struct {
	pages     map[int]youtube.SearchPage
	errors    map[int]error
	requested []int
}

func (f *pagingSearcher) Search(_ context.Context, _ string, page int) (youtube.SearchPage, error) {
	f.requested = append(f.requested, page)
	return f.pages[page], f.errors[page]
}

type fakePlayer struct {
	played       youtube.Track
	playedTracks []youtube.Track
	paused       bool
	stopped      bool
}

func (f *fakePlayer) Play(track youtube.Track) error {
	f.played = track
	f.playedTracks = append(f.playedTracks, track)
	return nil
}

func (f *fakePlayer) TogglePause() (bool, error) {
	f.paused = !f.paused
	return f.paused, nil
}

func (f *fakePlayer) Stop() error {
	f.stopped = true
	return nil
}
func (f *fakePlayer) Seek(time.Duration) error { return nil }
func (f *fakePlayer) AdjustVolume(int) error   { return nil }
func (f *fakePlayer) State() (player.State, error) {
	return player.State{Volume: 100}, nil
}
func (f *fakePlayer) Close() error { return nil }

type fakeScrobbler struct {
	nowPlaying []youtube.Track
	scrobbled  []youtube.Track
	startedAt  []time.Time
	err        error
}

type fakeConnector struct {
	fakeScrobbler
	connected     bool
	url           string
	beginErr      error
	finishErr     error
	profile       lastfm.Profile
	profileErr    error
	disconnectErr error
}

func (f *fakeConnector) Connected() bool {
	return f.connected
}

func (f *fakeConnector) BeginAuthorization() (string, error) {
	return f.url, f.beginErr
}

func (f *fakeConnector) FinishAuthorization() error {
	if f.finishErr == nil {
		f.connected = true
	}
	return f.finishErr
}

func (f *fakeConnector) Profile() (lastfm.Profile, error) {
	return f.profile, f.profileErr
}

func (f *fakeConnector) Disconnect() error {
	if f.disconnectErr == nil {
		f.connected = false
	}
	return f.disconnectErr
}

func (f *fakeScrobbler) UpdateNowPlaying(track youtube.Track) error {
	f.nowPlaying = append(f.nowPlaying, track)
	return f.err
}

func (f *fakeScrobbler) Scrobble(track youtube.Track, startedAt time.Time) error {
	f.scrobbled = append(f.scrobbled, track)
	f.startedAt = append(f.startedAt, startedAt)
	return f.err
}

func TestSearchAndPlayFlow(t *testing.T) {
	track := youtube.Track{ID: "one", Title: "First", URL: "https://example.test/one"}
	p := &fakePlayer{}
	model := New(fakeSearcher{tracks: []youtube.Track{track}}, p)
	model.input.SetValue("first")

	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if !model.loading || cmd == nil {
		t.Fatal("enter should start a search")
	}

	updated, _ = model.Update(searchResultMsg{tracks: []youtube.Track{track}})
	model = updated.(Model)
	if len(model.results) != 1 || model.input.Focused() {
		t.Fatal("search results should populate and focus should move to results")
	}

	updated, cmd = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("enter should play the selected result")
	}
	model.Update(cmd())
	if p.played.ID != track.ID {
		t.Fatalf("played %q, want %q", p.played.ID, track.ID)
	}
}

func TestRenderProgress(t *testing.T) {
	model := New(fakeSearcher{}, &fakePlayer{})
	model.width = 60
	model.position = 30 * time.Second
	model.duration = 2 * time.Minute
	model.volume = 75
	model.bitrate = 128000

	got := model.renderProgress()
	for _, want := range []string{"0:30", "2:00", "vol 75%", "128 kbps"} {
		if !strings.Contains(got, want) {
			t.Fatalf("renderProgress() missing %q: %q", want, got)
		}
	}
}

func TestNormalPlaybackEndIsNotAnError(t *testing.T) {
	track := youtube.Track{ID: "one", Title: "First"}
	model := New(fakeSearcher{}, &fakePlayer{})
	model.playing = &track
	model.position = time.Minute
	model.duration = 2 * time.Minute

	updated, _ := model.Update(playerStateMsg{err: player.ErrNotPlaying})
	model = updated.(Model)

	if model.playing != nil {
		t.Fatal("normal playback end should clear the playing track")
	}
	if model.err != nil {
		t.Fatalf("normal playback end should not show an error: %v", model.err)
	}
	if model.status != "Playback ended" {
		t.Fatalf("status = %q, want %q", model.status, "Playback ended")
	}
	if model.position != 0 || model.duration != 0 {
		t.Fatal("normal playback end should clear stale progress")
	}
}

func TestScrobbleThreshold(t *testing.T) {
	track := youtube.Track{
		ID:       "one",
		Title:    "Song",
		Artist:   "Artist",
		Duration: 10 * time.Minute,
	}
	scrobbler := &fakeScrobbler{}
	model := NewWithScrobbler(fakeSearcher{}, &fakePlayer{}, scrobbler)
	model.playing = &track
	model.startedAt = time.Now().Add(-4 * time.Minute)
	model.duration = track.Duration

	model.listened = 4*time.Minute - time.Second
	if model.shouldScrobble() {
		t.Fatal("track should not scrobble before four minutes")
	}
	model.listened = 4 * time.Minute
	if !model.shouldScrobble() {
		t.Fatal("track should scrobble after four minutes")
	}
	model.scrobbled = true
	if model.shouldScrobble() {
		t.Fatal("track should only scrobble once")
	}
}

func TestShortTrackScrobblesAfterHalf(t *testing.T) {
	track := youtube.Track{Title: "Song", Artist: "Artist", Duration: 2 * time.Minute}
	model := NewWithScrobbler(fakeSearcher{}, &fakePlayer{}, &fakeScrobbler{})
	model.playing = &track
	model.startedAt = time.Now()
	model.listened = time.Minute

	if !model.shouldScrobble() {
		t.Fatal("short track should scrobble after half its duration")
	}
}

func TestLastFMCommands(t *testing.T) {
	track := youtube.Track{Title: "Song", Artist: "Artist", Duration: 3 * time.Minute}
	startedAt := time.Now().Add(-2 * time.Minute)
	scrobbler := &fakeScrobbler{}

	nowPlaying := updateNowPlayingCmd(scrobbler, track)().(lastFMMsg)
	scrobble := scrobbleTrackCmd(scrobbler, track, startedAt)().(lastFMMsg)

	if nowPlaying.err != nil || scrobble.err != nil {
		t.Fatalf("Last.fm commands failed: now playing=%v scrobble=%v", nowPlaying.err, scrobble.err)
	}
	if len(scrobbler.nowPlaying) != 1 || len(scrobbler.scrobbled) != 1 {
		t.Fatalf("Last.fm calls = now playing %d scrobbles %d", len(scrobbler.nowPlaying), len(scrobbler.scrobbled))
	}
	if !scrobbler.startedAt[0].Equal(startedAt) {
		t.Fatalf("scrobble timestamp = %s, want %s", scrobbler.startedAt[0], startedAt)
	}
}

func TestPlayerStateDispatchesScrobbleOnce(t *testing.T) {
	track := youtube.Track{Title: "Song", Artist: "Artist", Duration: 2 * time.Minute}
	scrobbler := &fakeScrobbler{}
	model := NewWithScrobbler(fakeSearcher{}, &fakePlayer{}, scrobbler)
	model.playing = &track
	model.startedAt = time.Now().Add(-time.Minute)
	model.listened = time.Minute

	updated, cmd := model.Update(playerStateMsg{state: player.State{
		Position: time.Minute,
		Duration: track.Duration,
	}})
	model = updated.(Model)
	if !model.scrobbled || cmd == nil {
		t.Fatalf("threshold update should dispatch scrobble: scrobbled=%t cmd=%v", model.scrobbled, cmd)
	}
	runBatchCommand(cmd)
	if len(scrobbler.scrobbled) != 1 {
		t.Fatalf("scrobble calls = %d, want 1", len(scrobbler.scrobbled))
	}

	updated, _ = model.Update(playerStateMsg{state: player.State{
		Position: 90 * time.Second,
		Duration: track.Duration,
	}})
	model = updated.(Model)
	if model.shouldScrobble() {
		t.Fatal("later player update should not dispatch duplicate scrobble")
	}
}

func TestSeekForwardDoesNotCountAsListenedTime(t *testing.T) {
	track := youtube.Track{Title: "Song", Artist: "Artist", Duration: 10 * time.Minute}
	model := NewWithScrobbler(fakeSearcher{}, &fakePlayer{}, &fakeScrobbler{})
	model.playing = &track
	model.startedAt = time.Now().Add(-time.Second)
	model.observedAt = time.Now().Add(-500 * time.Millisecond)

	model.observePlayback(player.State{Position: 5 * time.Minute}, time.Now())

	if model.listened > time.Second {
		t.Fatalf("seek counted as listened time: %s", model.listened)
	}
	if model.shouldScrobble() {
		t.Fatal("seek forward should not make track eligible for scrobbling")
	}
}

func TestLastFMConnectCommandFlow(t *testing.T) {
	connector := &fakeConnector{
		url:     "https://www.last.fm/api/auth/?token=test",
		profile: lastfm.Profile{Username: "listener", Playcount: 1234},
	}
	model := NewWithLastFM(fakeSearcher{}, &fakePlayer{}, connector)
	model.input.SetValue("lastfm-connect")

	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if cmd == nil || !model.lastFMConnecting {
		t.Fatalf("connect command should begin authorization: cmd=%v connecting=%t", cmd, model.lastFMConnecting)
	}

	updated, _ = model.Update(cmd())
	model = updated.(Model)
	if model.lastFMURL != connector.url {
		t.Fatalf("authorization URL = %q, want %q", model.lastFMURL, connector.url)
	}
	if view := ansi.Strip(model.View()); !strings.Contains(view, "CONNECT LAST.FM") ||
		!strings.Contains(view, "Open Last.fm login") || !strings.Contains(view, "o open browser") {
		t.Fatalf("connection panel missing:\n%s", view)
	}

	updated, cmd = model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("enter should finish authorization")
	}
	updated, cmd = model.Update(cmd())
	model = updated.(Model)
	if !connector.connected || model.scrobbler == nil || model.lastFMURL != "" {
		t.Fatalf("connection did not activate scrobbling: connected=%t scrobbler=%v url=%q", connector.connected, model.scrobbler, model.lastFMURL)
	}
	if cmd == nil {
		t.Fatal("completed connection should fetch profile")
	}
	updated, _ = model.Update(cmd())
	model = updated.(Model)
	if view := ansi.Strip(model.renderHeader(80)); !strings.Contains(view, "hello, listener") ||
		!strings.Contains(view, "1234 scrobbles") {
		t.Fatalf("personalized header missing: %q", view)
	}
}

func TestConnectedLastFMProfileLoadsAtStartup(t *testing.T) {
	connector := &fakeConnector{
		connected: true,
		profile: lastfm.Profile{
			Username:  "listener",
			RealName:  "Test Listener",
			Country:   "Somewhere",
			URL:       "https://www.last.fm/user/listener",
			Playcount: 42,
		},
	}
	model := NewWithLastFM(fakeSearcher{}, &fakePlayer{}, connector)
	model.lastFMProfile = connector.profile

	msg := model.Init()()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		t.Fatalf("Init() message = %T, want tea.BatchMsg", msg)
	}
	for _, cmd := range batch {
		if profile, ok := cmd().(lastFMProfileMsg); ok {
			updated, _ := model.Update(profile)
			model = updated.(Model)
			break
		}
	}
	if view := ansi.Strip(model.renderHeader(80)); !strings.Contains(view, "hello, listener") {
		t.Fatalf("startup profile greeting missing: %q", view)
	}
}

func TestConnectedLastFMShortcutOpensAccountPanel(t *testing.T) {
	connector := &fakeConnector{
		connected: true,
		profile: lastfm.Profile{
			Username:  "listener",
			RealName:  "Test Listener",
			Country:   "Somewhere",
			URL:       "https://www.last.fm/user/listener",
			Playcount: 42,
		},
	}
	model := NewWithLastFM(fakeSearcher{}, &fakePlayer{}, connector)
	model.lastFMProfile = connector.profile

	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	model = updated.(Model)

	if cmd != nil || !model.lastFMPanel {
		t.Fatalf("connected shortcut should open account panel: cmd=%v panel=%t", cmd, model.lastFMPanel)
	}
	if view := ansi.Strip(model.View()); !strings.Contains(view, "LAST.FM ACCOUNT") ||
		!strings.Contains(view, "Test Listener") || !strings.Contains(view, "Somewhere") ||
		!strings.Contains(view, "Open Last.fm profile") || !strings.Contains(view, "d disconnect") {
		t.Fatalf("account panel missing:\n%s", view)
	}
}

func TestLastFMDisconnectCommand(t *testing.T) {
	connector := &fakeConnector{
		connected: true,
		profile:   lastfm.Profile{Username: "listener"},
	}
	model := NewWithLastFM(fakeSearcher{}, &fakePlayer{}, connector)
	model.lastFMProfile = connector.profile
	model.input.SetValue("lastfm-disconnect")

	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)
	if cmd == nil {
		t.Fatal("disconnect command should run")
	}
	updated, _ = model.Update(cmd())
	model = updated.(Model)

	if connector.connected || model.scrobbler != nil || model.lastFMProfile.Username != "" {
		t.Fatalf("disconnect preserved account state: connector=%t scrobbler=%v profile=%+v", connector.connected, model.scrobbler, model.lastFMProfile)
	}
	if model.status != "Last.fm disconnected" {
		t.Fatalf("disconnect status = %q", model.status)
	}
}

func TestLastFMDisconnectFailurePreservesConnection(t *testing.T) {
	connector := &fakeConnector{
		connected:     true,
		disconnectErr: errors.New("unset LASTFM_SESSION_KEY before disconnecting Last.fm"),
	}
	model := NewWithLastFM(fakeSearcher{}, &fakePlayer{}, connector)

	updated, cmd := model.disconnectLastFM()
	model = updated.(Model)
	updated, _ = model.Update(cmd())
	model = updated.(Model)

	if !connector.connected || model.scrobbler == nil {
		t.Fatal("failed disconnect should preserve active connection")
	}
	if model.err == nil || !strings.Contains(model.err.Error(), "unset LASTFM_SESSION_KEY") {
		t.Fatalf("disconnect error = %v", model.err)
	}
}

func TestLastFMDisconnectWhenAlreadyDisconnectedIsGraceful(t *testing.T) {
	model := New(fakeSearcher{}, &fakePlayer{})

	updated, cmd := model.disconnectLastFM()
	model = updated.(Model)

	if cmd != nil || model.status != "Last.fm is not connected" {
		t.Fatalf("already-disconnected result = cmd %v status %q", cmd, model.status)
	}
}

func TestLastFMConnectShortcutWorksWhileEmptySearchIsFocused(t *testing.T) {
	connector := &fakeConnector{url: "https://www.last.fm/api/auth/?token=test"}
	model := NewWithLastFM(fakeSearcher{}, &fakePlayer{}, connector)
	if !model.input.Focused() || model.input.Value() != "" {
		t.Fatal("test requires empty focused search input")
	}

	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	model = updated.(Model)

	if cmd == nil || !model.lastFMConnecting || model.input.Value() != "" {
		t.Fatalf("c should connect instead of entering search: cmd=%v connecting=%t value=%q", cmd, model.lastFMConnecting, model.input.Value())
	}
}

func TestCRemainsSearchTextAfterQueryStarts(t *testing.T) {
	model := New(fakeSearcher{}, &fakePlayer{})
	model.input.SetValue("ro")

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'c'}})
	model = updated.(Model)

	if got := model.input.Value(); got != "roc" {
		t.Fatalf("search input = %q, want %q", got, "roc")
	}
}

func TestLastFMConnectWithoutAPIConfiguration(t *testing.T) {
	model := New(fakeSearcher{}, &fakePlayer{})
	model.input.SetValue("lastfm-connect")

	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(Model)

	if cmd != nil || !strings.Contains(model.status, "LASTFM_API_KEY") {
		t.Fatalf("unconfigured connect = cmd %v status %q", cmd, model.status)
	}
}

func runBatchCommand(cmd tea.Cmd) {
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, child := range batch {
			child()
		}
	}
}

func TestRepeatModeCyclesThroughAllStages(t *testing.T) {
	model := New(fakeSearcher{}, &fakePlayer{})
	model.input.Blur()

	for _, want := range []repeatMode{repeatAll, repeatOne, repeatOff} {
		updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})
		model = updated.(Model)
		if model.repeat != want {
			t.Fatalf("repeat mode = %s, want %s", model.repeat, want)
		}
		if !strings.Contains(model.keys.repeat.Help().Desc, want.String()) {
			t.Fatalf("repeat help = %q, want mode %q", model.keys.repeat.Help().Desc, want)
		}
	}
}

func TestRepeatOneReplaysEndedTrack(t *testing.T) {
	track := youtube.Track{ID: "one", Title: "First"}
	p := &fakePlayer{}
	model := New(fakeSearcher{}, p)
	model.playing = &track
	model.repeat = repeatOne

	updated, cmd := model.Update(playerStateMsg{err: player.ErrNotPlaying})
	model = updated.(Model)
	if cmd == nil || model.status != "Repeating track" {
		t.Fatalf("repeat one should replay: cmd=%v status=%q", cmd, model.status)
	}
	model.Update(cmd())
	if p.played.ID != track.ID {
		t.Fatalf("repeat one played %q, want %q", p.played.ID, track.ID)
	}
}

func TestRepeatAllAdvancesAndWrapsResults(t *testing.T) {
	tracks := []youtube.Track{{ID: "one"}, {ID: "two"}, {ID: "three"}}
	p := &fakePlayer{}
	model := New(fakeSearcher{}, p)
	model.results = tracks
	model.repeat = repeatAll

	model.playing = &tracks[1]
	updated, cmd := model.Update(playerStateMsg{err: player.ErrNotPlaying})
	model = updated.(Model)
	model.Update(cmd())
	if model.selected != 2 || p.played.ID != "three" {
		t.Fatalf("repeat all selected=%d played=%q, want selected=2 played=three", model.selected, p.played.ID)
	}

	model.playing = &tracks[2]
	updated, cmd = model.Update(playerStateMsg{err: player.ErrNotPlaying})
	model = updated.(Model)
	model.Update(cmd())
	if model.selected != 0 || p.played.ID != "one" {
		t.Fatalf("repeat all wrap selected=%d played=%q, want selected=0 played=one", model.selected, p.played.ID)
	}
}

func TestPreviousAndNextWrapAround(t *testing.T) {
	tracks := []youtube.Track{{ID: "one"}, {ID: "two"}, {ID: "three"}}
	p := &fakePlayer{}
	model := New(fakeSearcher{}, p)
	model.results = tracks

	updated, cmd := model.playRelative(-1)
	model = updated.(Model)
	if model.selected != 2 {
		t.Fatalf("previous selected = %d, want 2", model.selected)
	}
	cmd()
	if p.played.ID != "three" {
		t.Fatalf("previous played %q, want three", p.played.ID)
	}

	updated, cmd = model.playRelative(1)
	model = updated.(Model)
	if model.selected != 0 {
		t.Fatalf("next selected = %d, want 0", model.selected)
	}
	cmd()
	if p.played.ID != "one" {
		t.Fatalf("next played %q, want one", p.played.ID)
	}
}

func TestTableNavigationUpdatesSelectedTrack(t *testing.T) {
	tracks := []youtube.Track{{ID: "one"}, {ID: "two"}, {ID: "three"}}
	model := New(fakeSearcher{}, &fakePlayer{})
	updated, _ := model.Update(searchResultMsg{tracks: tracks})
	model = updated.(Model)

	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(Model)
	if model.selected != 1 || model.table.Cursor() != 1 {
		t.Fatalf("selected = %d, table cursor = %d; want both 1", model.selected, model.table.Cursor())
	}

	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyEnd})
	model = updated.(Model)
	if model.selected != 2 || model.table.Cursor() != 2 {
		t.Fatalf("selected = %d, table cursor = %d; want both 2", model.selected, model.table.Cursor())
	}
}

func TestTableHasBorderAndFullWidthSelectedRow(t *testing.T) {
	tracks := []youtube.Track{
		{Title: "First track", Artist: "First artist", Duration: 3 * time.Minute},
		{Title: "Second track", Artist: "Second artist", Duration: 4 * time.Minute},
	}
	model := New(fakeSearcher{}, &fakePlayer{})
	model.width = 100
	model.height = 24
	updated, _ := model.Update(searchResultMsg{tracks: tracks})
	model = updated.(Model)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(Model)

	view := model.View()
	plain := ansi.Strip(view)
	for _, border := range []string{"╭", "╮", "╰", "╯"} {
		if !strings.Contains(plain, border) {
			t.Fatalf("table view missing %q border", border)
		}
	}

	model.configureTable(8)
	selected := model.table.View()
	selectedLines := strings.Split(selected, "\n")
	if len(selectedLines) < 3 {
		t.Fatalf("unexpected table view: %q", selected)
	}
	selectedLine := selectedLines[2]
	if got := lipgloss.Width(selectedLine); got != tableInnerWidth(model.contentWidth()) {
		t.Fatalf("selected row width = %d, want %d", got, tableInnerWidth(model.contentWidth()))
	}
	if got := model.table.Columns(); len(got) == 0 {
		t.Fatal("table should retain responsive columns")
	}
}

func TestHelpToggleShowsExpandedTableControls(t *testing.T) {
	model := New(fakeSearcher{}, &fakePlayer{})
	model.input.Blur()

	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	model = updated.(Model)
	if !model.help.ShowAll {
		t.Fatal("? should show expanded help")
	}
	footer := model.renderFooter(120)
	for _, want := range []string{"pgup/dn", "top/bottom"} {
		if !strings.Contains(footer, want) {
			t.Fatalf("expanded help missing %q: %q", want, footer)
		}
	}
}

func TestSearchResultPaginationFetchesTwentyResultPages(t *testing.T) {
	pageOne := youtube.SearchPage{
		Tracks:  []youtube.Track{{ID: "one", Title: "Page one"}},
		HasNext: true,
	}
	pageTwo := youtube.SearchPage{
		Tracks: []youtube.Track{{ID: "two", Title: "Page two"}},
	}
	searcher := &pagingSearcher{pages: map[int]youtube.SearchPage{1: pageOne, 2: pageTwo}}
	model := New(searcher, &fakePlayer{})

	updated, _ := model.Update(searchResultMsg{
		query:   "music",
		page:    1,
		tracks:  pageOne.Tracks,
		hasNext: pageOne.HasNext,
	})
	model = updated.(Model)

	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	model = updated.(Model)
	if cmd == nil || !model.loading {
		t.Fatal("] should fetch the next result page")
	}
	msg := runSearchCommand(t, cmd)
	updated, _ = model.Update(msg)
	model = updated.(Model)
	if model.page != 2 || model.results[0].ID != "two" || model.hasNext {
		t.Fatalf("unexpected page 2 state: page=%d results=%+v hasNext=%t", model.page, model.results, model.hasNext)
	}
	rows := trackRows(model.results, tableInnerWidth(model.contentWidth()), resultStartIndex(model.page))
	if got := rows[0][0]; got != "21" {
		t.Fatalf("page 2 first result index = %q, want 21", got)
	}

	updated, cmd = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'['}})
	model = updated.(Model)
	msg = runSearchCommand(t, cmd)
	updated, _ = model.Update(msg)
	model = updated.(Model)
	if model.page != 1 || model.results[0].ID != "one" {
		t.Fatalf("unexpected previous-page state: page=%d results=%+v", model.page, model.results)
	}
	if fmt.Sprint(searcher.requested) != "[2 1]" {
		t.Fatalf("requested pages = %v, want [2 1]", searcher.requested)
	}
}

func TestResultIndexesContinueAcrossPages(t *testing.T) {
	tracks := []youtube.Track{{Title: "First"}, {Title: "Second"}}

	for _, test := range []struct {
		name  string
		page  int
		wants []string
	}{
		{name: "page one", page: 1, wants: []string{"01", "02"}},
		{name: "page two", page: 2, wants: []string{"21", "22"}},
		{name: "page three", page: 3, wants: []string{"41", "42"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			rows := trackRows(tracks, 100, resultStartIndex(test.page))
			for i, want := range test.wants {
				if got := rows[i][0]; got != want {
					t.Fatalf("row %d index = %q, want %q", i, got, want)
				}
			}
		})
	}
}

func TestSearchPaginationGuardsUnavailableAndFailedPages(t *testing.T) {
	searcher := &pagingSearcher{
		pages:  map[int]youtube.SearchPage{},
		errors: map[int]error{2: errors.New("network failed")},
	}
	model := New(searcher, &fakePlayer{})
	model.input.Blur()
	model.query = "music"
	model.page = 1
	model.results = []youtube.Track{{ID: "one"}}

	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	model = updated.(Model)
	if cmd != nil || model.loading {
		t.Fatal("] should do nothing when no next page exists")
	}

	model.hasNext = true
	updated, cmd = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{']'}})
	model = updated.(Model)
	msg := runSearchCommand(t, cmd)
	updated, _ = model.Update(msg)
	model = updated.(Model)
	if model.page != 1 || len(model.results) != 1 || model.results[0].ID != "one" {
		t.Fatal("failed page fetch should preserve the current results and page")
	}
	if model.err == nil || model.loading {
		t.Fatalf("failed page fetch should show error and stop loading: err=%v loading=%t", model.err, model.loading)
	}
}

func TestStopClearsNowPlayingState(t *testing.T) {
	track := youtube.Track{ID: "one"}
	p := &fakePlayer{}
	model := New(fakeSearcher{}, p)
	model.playing = &track
	model.position = time.Minute
	model.duration = 3 * time.Minute

	msg := model.stopCmd()()
	updated, _ := model.Update(msg)
	model = updated.(Model)

	if !p.stopped {
		t.Fatal("stop should call the player")
	}
	if model.playing != nil || model.position != 0 || model.duration != 0 {
		t.Fatal("stop should clear now-playing state")
	}
	if model.status != "Stopped" {
		t.Fatalf("status = %q, want Stopped", model.status)
	}
}

func TestViewFitsWindowAndShowsPlaybackControls(t *testing.T) {
	model := New(fakeSearcher{}, &fakePlayer{})
	model.width = 80
	model.height = 24
	model.results = []youtube.Track{{
		Title:    strings.Repeat("A very long track title ", 8),
		Artist:   "An artist",
		Duration: 4*time.Minute + 12*time.Second,
	}}

	view := model.View()
	if got := lipgloss.Height(view); got > model.height {
		t.Fatalf("view height = %d, want <= %d", got, model.height)
	}
	for _, line := range strings.Split(view, "\n") {
		if got := lipgloss.Width(line); got > model.width {
			t.Fatalf("line width = %d, want <= %d: %q", got, model.width, line)
		}
	}
	for _, control := range []string{"prev", "play/pause", "next", "stop", "repeat: off"} {
		if !strings.Contains(view, control) {
			t.Fatalf("view missing %q control", control)
		}
	}
	for _, heading := range []string{"TRACK", "ARTIST", "TIME"} {
		if !strings.Contains(view, heading) {
			t.Fatalf("view missing %q table heading", heading)
		}
	}
}

func TestViewUsesSidePaddingAndFullWidthProgress(t *testing.T) {
	model := New(fakeSearcher{}, &fakePlayer{})
	model.width = 100
	model.height = 24

	view := model.View()
	lines := strings.Split(view, "\n")
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !strings.HasPrefix(line, strings.Repeat(" ", screenPadding)) {
			t.Fatalf("line missing %d-column left padding: %q", screenPadding, line)
		}
	}

	progress := model.renderProgressWidth(80)
	if got := lipgloss.Width(progress); got != 80 {
		t.Fatalf("progress width = %d, want 80", got)
	}

	player := model.renderPlayer(model.contentWidth())
	if got := lipgloss.Width(player); got != model.contentWidth() {
		t.Fatalf("player width = %d, want %d", got, model.contentWidth())
	}
	if got := lipgloss.Height(player); got != 5 {
		t.Fatalf("player height = %d, want 5; content likely wrapped", got)
	}
}

func TestResponsiveLayoutMatrix(t *testing.T) {
	longTrack := youtube.Track{
		Title:    "MARTIN GARRIX LIVE @ A VERY LONG FESTIVAL NAME WITH EXTRA DETAILS 🚩",
		Artist:   "Martin Garrix and Ed Sheeran with an extremely long artist name",
		Duration: 126*time.Minute + 6*time.Second,
	}

	for _, size := range []struct {
		width  int
		height int
	}{
		{width: 42, height: 15},
		{width: 60, height: 18},
		{width: 71, height: 24},
		{width: 72, height: 24},
		{width: 80, height: 24},
		{width: 120, height: 30},
		{width: 200, height: 40},
	} {
		for _, expandedHelp := range []bool{false, true} {
			name := fmt.Sprintf("%dx%d/help=%t", size.width, size.height, expandedHelp)
			t.Run(name, func(t *testing.T) {
				model := New(fakeSearcher{}, &fakePlayer{})
				model.width = size.width
				model.height = size.height
				model.results = make([]youtube.Track, 20)
				for i := range model.results {
					model.results[i] = longTrack
				}
				model.playing = &longTrack
				model.position = 83 * time.Minute
				model.duration = longTrack.Duration
				model.help.ShowAll = expandedHelp

				assertViewFits(t, model.View(), size.width, size.height)
			})
		}
	}
}

func TestSequentialResizesReflowTablesAndBorders(t *testing.T) {
	longTrack := youtube.Track{
		Title:    strings.Repeat("Long track title ", 8),
		Artist:   strings.Repeat("Long artist name ", 5),
		Duration: 126*time.Minute + 6*time.Second,
	}
	model := New(fakeSearcher{}, &fakePlayer{})
	model.results = make([]youtube.Track, 20)
	for i := range model.results {
		model.results[i] = longTrack
	}
	model.playing = &longTrack
	model.input.Blur()
	model.table.Focus()

	for _, size := range []tea.WindowSizeMsg{
		{Width: 120, Height: 30},
		{Width: 60, Height: 18},
		{Width: 100, Height: 40},
		{Width: 72, Height: 20},
		{Width: 160, Height: 24},
	} {
		updated, cmd := model.Update(size)
		model = updated.(Model)
		if cmd == nil {
			t.Fatalf("resize to %dx%d should request a full repaint", size.Width, size.Height)
		}

		view := model.View()
		assertViewFits(t, view, size.Width, size.Height)
		assertBorderWidths(t, view, model.contentWidth())

		hasArtist := strings.Contains(ansi.Strip(view), "ARTIST")
		if wantArtist := tableInnerWidth(model.contentWidth()) >= 72; hasArtist != wantArtist {
			t.Fatalf("resize to width %d: artist column visible=%t, want %t", size.Width, hasArtist, wantArtist)
		}
	}
}

func TestInitialViewDoesNotShowRedundantResultsPrompt(t *testing.T) {
	model := New(fakeSearcher{}, &fakePlayer{})
	model.width = 100
	model.height = 24

	view := ansi.Strip(model.View())
	for _, redundant := range []string{"TRACKS", "Search for a song, artist, or album."} {
		if strings.Contains(view, redundant) {
			t.Fatalf("initial view should not contain %q:\n%s", redundant, view)
		}
	}
	if !strings.Contains(view, "Search songs, artists, albums...") {
		t.Fatalf("initial view should retain the search placeholder:\n%s", view)
	}
}

func TestEmptySearchResultsShowEmptyState(t *testing.T) {
	model := New(fakeSearcher{}, &fakePlayer{})
	model.width = 100
	model.height = 24
	updated, _ := model.Update(searchResultMsg{query: "missing", page: 1})
	model = updated.(Model)

	view := ansi.Strip(model.View())
	for _, want := range []string{"TRACKS", "No results found."} {
		if !strings.Contains(view, want) {
			t.Fatalf("empty result view should contain %q:\n%s", want, view)
		}
	}
}

func TestResponsiveTableColumnsHaveGuttersAndTruncate(t *testing.T) {
	track := youtube.Track{
		Title:    strings.Repeat("Very long track title ", 10),
		Artist:   strings.Repeat("Very long artist name ", 5),
		Duration: 126*time.Minute + 6*time.Second,
	}

	wide := New(fakeSearcher{}, &fakePlayer{})
	wide.width = 100
	wide.height = 24
	wide.results = []youtube.Track{track}
	wideView := wide.View()
	if !strings.Contains(wideView, "ARTIST") {
		t.Fatal("wide table should show artist column")
	}
	if !strings.Contains(wideView, "…") {
		t.Fatal("wide table should truncate overflowing cells with an ellipsis")
	}
	plainWideView := ansi.Strip(wideView)
	if !strings.Contains(plainWideView, "…  126:06") {
		t.Fatalf("artist and duration columns should have a visible gutter:\n%s", plainWideView)
	}
	assertViewFits(t, wideView, wide.width, wide.height)

	narrow := New(fakeSearcher{}, &fakePlayer{})
	narrow.width = 60
	narrow.height = 20
	narrow.results = []youtube.Track{track}
	narrowView := narrow.View()
	if strings.Contains(narrowView, "ARTIST") {
		t.Fatal("narrow table should hide artist column")
	}
	if !strings.Contains(narrowView, "TIME") {
		t.Fatal("narrow table should preserve duration column")
	}
	assertViewFits(t, narrowView, narrow.width, narrow.height)
}

func TestIndicTextDoesNotBreakTableOrPlayerLayout(t *testing.T) {
	tracks := []youtube.Track{
		{
			Title:    "खुदा भी पूरा वीडियो गाना | सनी लियोनी | मोहित चौहान | एक पहेली लीला",
			Artist:   "टी-सीरीज",
			Duration: 3*time.Minute + 12*time.Second,
		},
		{
			Title:    "मोहम्मद रफ़ी: खुदा भी आसमान से | राजेंद्र कुमार, वहीदा रहमान",
			Artist:   "सुपरहिट गाने",
			Duration: 7*time.Minute + 37*time.Second,
		},
	}
	model := New(fakeSearcher{}, &fakePlayer{})
	model.width = 100
	model.height = 24
	model.results = tracks
	model.playing = &tracks[0]
	model.input.Blur()
	model.table.Focus()

	view := model.View()
	assertViewFits(t, view, model.width, model.height)
	assertBorderWidths(t, view, model.contentWidth())

	tableView := model.renderTable(model.contentWidth())
	for lineNumber, line := range strings.Split(tableView, "\n") {
		if got := terminalTextWidth(line); got != model.contentWidth() {
			t.Fatalf("table line %d terminal width = %d, want %d: %q", lineNumber+1, got, model.contentWidth(), ansi.Strip(line))
		}
	}
	playerView := model.renderPlayer(model.contentWidth())
	for lineNumber, line := range strings.Split(playerView, "\n") {
		if got := terminalTextWidth(line); got != model.contentWidth() {
			t.Fatalf("player line %d terminal width = %d, want %d: %q", lineNumber+1, got, model.contentWidth(), ansi.Strip(line))
		}
	}
}

func TestTerminalTextWidthUsesConservativeIndicWidth(t *testing.T) {
	text := "खुदा भी पूरा वीडियो गाना"
	if got, graphemeWidth := terminalTextWidth(text), lipgloss.Width(text); got <= graphemeWidth {
		t.Fatalf("terminal width = %d, want greater than grapheme width %d", got, graphemeWidth)
	}
	if got := terminalTextWidth(padTerminal(text, 30)); got != 30 {
		t.Fatalf("padded Indic text width = %d, want 30", got)
	}
}

func assertViewFits(t *testing.T, view string, width, height int) {
	t.Helper()
	if got := lipgloss.Height(view); got > height {
		t.Fatalf("view height = %d, want <= %d", got, height)
	}
	for lineNumber, line := range strings.Split(view, "\n") {
		if got := terminalTextWidth(line); got > width {
			t.Fatalf("line %d width = %d, want <= %d: %q", lineNumber+1, got, width, line)
		}
	}
}

func assertBorderWidths(t *testing.T, view string, width int) {
	t.Helper()
	found := 0
	for lineNumber, line := range strings.Split(ansi.Strip(view), "\n") {
		line = strings.TrimPrefix(line, strings.Repeat(" ", screenPadding))
		line = strings.TrimSuffix(line, strings.Repeat(" ", screenPadding))
		if line == "" || !strings.ContainsRune("╭│╰", []rune(line)[0]) {
			continue
		}
		found++
		if got := terminalTextWidth(line); got != width {
			t.Fatalf("border line %d width = %d, want %d: %q", lineNumber+1, got, width, line)
		}
		last := []rune(line)[len([]rune(line))-1]
		if !strings.ContainsRune("╮│╯", last) {
			t.Fatalf("border line %d has an open right edge: %q", lineNumber+1, line)
		}
	}
	if found == 0 {
		t.Fatal("view contains no bordered component lines")
	}
}

func runSearchCommand(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected search command")
	}
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return msg
	}
	for _, batchedCmd := range batch {
		if batchedCmd == nil {
			continue
		}
		if result := batchedCmd(); result != nil {
			if _, ok := result.(searchResultMsg); ok {
				return result
			}
		}
	}
	t.Fatal("batch did not contain search result command")
	return nil
}
