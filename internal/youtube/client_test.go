package youtube

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestDurationText(t *testing.T) {
	track := Track{Duration: 4*time.Minute + 9*time.Second}
	if got := track.DurationText(); got != "4:09" {
		t.Fatalf("DurationText() = %q, want %q", got, "4:09")
	}
}

func TestParseMusicDuration(t *testing.T) {
	tests := map[string]time.Duration{
		"4:05":    4*time.Minute + 5*time.Second,
		"1:02:03": time.Hour + 2*time.Minute + 3*time.Second,
		"bad":     0,
		"":        0,
	}
	for input, want := range tests {
		if got := parseMusicDuration(input); got != want {
			t.Errorf("parseMusicDuration(%q) = %s, want %s", input, got, want)
		}
	}
}

func TestSearchMapsBrookTubeSongs(t *testing.T) {
	provider := &fakeMusicProvider{
		pages: map[string]fakeMusicPage{
			"": {
				songs: []musicSong{{
					VideoID:  "song-id",
					Title:    "Song title",
					Artist:   "First Artist",
					Duration: "4:05",
				}},
				continuation: "next-token",
			},
		},
	}

	page, err := (Client{Limit: defaultLimit, provider: provider}).Search(context.Background(), "song", 1)
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if !page.HasNext || len(page.Tracks) != 1 {
		t.Fatalf("Search() page = %+v, want one track with next page", page)
	}
	track := page.Tracks[0]
	if track.ID != "song-id" || track.Title != "Song title" || track.Artist != "First Artist" {
		t.Fatalf("Search() track = %+v", track)
	}
	if track.Duration != 4*time.Minute+5*time.Second {
		t.Fatalf("Search() duration = %s", track.Duration)
	}
	if track.URL != "https://music.youtube.com/watch?v=song-id" {
		t.Fatalf("Search() URL = %q", track.URL)
	}
}

func TestSearchFollowsContinuationsForRequestedPage(t *testing.T) {
	provider := &fakeMusicProvider{
		pages: map[string]fakeMusicPage{
			"": {
				songs:        []musicSong{{VideoID: "first", Title: "First"}},
				continuation: "page-2",
			},
			"page-2": {
				songs:        []musicSong{{VideoID: "second", Title: "Second"}},
				continuation: "page-3",
			},
		},
	}

	page, err := (Client{Limit: defaultLimit, provider: provider}).Search(context.Background(), "song", 2)
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if !page.HasNext || len(page.Tracks) != 1 || page.Tracks[0].ID != "second" {
		t.Fatalf("Search() page = %+v, want second page with continuation", page)
	}
	if want := []string{"", "page-2"}; !reflect.DeepEqual(provider.calls, want) {
		t.Fatalf("provider calls = %q, want %q", provider.calls, want)
	}
}

func TestSearchReturnsEmptyWhenPageUnavailable(t *testing.T) {
	provider := &fakeMusicProvider{
		pages: map[string]fakeMusicPage{
			"": {songs: []musicSong{{VideoID: "first", Title: "First"}}},
		},
	}

	page, err := (Client{provider: provider}).Search(context.Background(), "song", 2)
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}
	if len(page.Tracks) != 0 || page.HasNext {
		t.Fatalf("Search() page = %+v, want empty page", page)
	}
}

func TestSearchReportsProviderErrors(t *testing.T) {
	provider := &fakeMusicProvider{
		pages: map[string]fakeMusicPage{
			"": {err: errors.New("network blocked")},
		},
	}

	_, err := (Client{provider: provider}).Search(context.Background(), "song", 1)
	if err == nil || !strings.Contains(err.Error(), "YouTube Music search failed: network blocked") {
		t.Fatalf("Search() error = %v", err)
	}
}

func TestLiveYtMusicSearch(t *testing.T) {
	if os.Getenv("YTMX_LIVE_TEST") == "" {
		t.Skip("set YTMX_LIVE_TEST=1 to query YouTube Music")
	}

	client := NewClient()
	first, err := client.Search(context.Background(), "Oasis Wonderwall", 1)
	if err != nil {
		t.Fatalf("Search(page 1) error = %v", err)
	}
	if len(first.Tracks) == 0 {
		t.Fatal("Search(page 1) returned no tracks")
	}
	if !strings.HasPrefix(first.Tracks[0].URL, "https://music.youtube.com/watch?v=") {
		t.Fatalf("Search() first URL = %q", first.Tracks[0].URL)
	}
	if !first.HasNext {
		t.Skip("live search did not return a continuation")
	}

	second, err := client.Search(context.Background(), "Oasis Wonderwall", 2)
	if err != nil {
		t.Fatalf("Search(page 2) error = %v", err)
	}
	if len(second.Tracks) == 0 {
		t.Fatal("Search(page 2) returned no tracks")
	}
}

type fakeMusicPage struct {
	songs        []musicSong
	continuation string
	err          error
}

type fakeMusicProvider struct {
	pages map[string]fakeMusicPage
	calls []string
}

func (f *fakeMusicProvider) SearchSongs(_ context.Context, _ string, continuation string) ([]musicSong, string, error) {
	f.calls = append(f.calls, continuation)
	page := f.pages[continuation]
	return page.songs, page.continuation, page.err
}
