package ui

import (
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"ytmx/internal/player"
	"ytmx/internal/youtube"
)

type fakeSearcher struct {
	tracks []youtube.Track
}

func (f fakeSearcher) Search(context.Context, string) ([]youtube.Track, error) {
	return f.tracks, nil
}

type fakePlayer struct {
	played youtube.Track
	paused bool
}

func (f *fakePlayer) Play(track youtube.Track) error {
	f.played = track
	return nil
}

func (f *fakePlayer) TogglePause() (bool, error) {
	f.paused = !f.paused
	return f.paused, nil
}

func (f *fakePlayer) Seek(time.Duration) error { return nil }
func (f *fakePlayer) AdjustVolume(int) error   { return nil }
func (f *fakePlayer) State() (player.State, error) {
	return player.State{Volume: 100}, nil
}
func (f *fakePlayer) Close() error { return nil }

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

	got := model.renderProgress()
	for _, want := range []string{"0:30", "2:00", "vol 75%"} {
		if !strings.Contains(got, want) {
			t.Fatalf("renderProgress() missing %q: %q", want, got)
		}
	}
}
