package youtube

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ghoshRitesh12/brooktube"
)

const defaultLimit = 20

type Track struct {
	ID       string
	Title    string
	Artist   string
	Duration time.Duration
	URL      string
}

func (t Track) DurationText() string {
	if t.Duration <= 0 {
		return "--:--"
	}
	total := int(t.Duration.Seconds())
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

type Searcher interface {
	Search(context.Context, string, int) (SearchPage, error)
}

type SearchPage struct {
	Tracks  []Track
	HasNext bool
}

type Client struct {
	Limit    int
	provider musicProvider
}

func NewClient() Client {
	return Client{
		Limit:    defaultLimit,
		provider: brookProvider{},
	}
}

type musicSong struct {
	VideoID  string
	Title    string
	Artist   string
	Duration string
}

type musicProvider interface {
	SearchSongs(context.Context, string, string) ([]musicSong, string, error)
}

type brookProvider struct{}

type brookResult struct {
	songs        []musicSong
	continuation string
	err          error
}

func (p brookProvider) SearchSongs(ctx context.Context, query, continuation string) ([]musicSong, string, error) {
	result := make(chan brookResult, 1)
	go func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				result <- brookResult{err: fmt.Errorf("BrookTube panic: %v", recovered)}
			}
		}()

		client := brooktube.New()
		if continuation == "" {
			page, err := client.Search.GetSongResults(query)
			if err != nil {
				result <- brookResult{err: err}
				return
			}
			songs := make([]musicSong, 0, len(page.Contents))
			for _, song := range page.Contents {
				songs = append(songs, musicSong{
					VideoID:  song.VideoId,
					Title:    song.Name,
					Artist:   song.ChannelName,
					Duration: song.Duration,
				})
			}
			result <- brookResult{
				songs:        songs,
				continuation: page.Info.ContinuationToken,
			}
			return
		}

		page, err := client.Search.GetNextSongResults(query, continuation)
		if err != nil {
			result <- brookResult{err: err}
			return
		}
		songs := make([]musicSong, 0, len(page.Contents))
		for _, song := range page.Contents {
			songs = append(songs, musicSong{
				VideoID:  song.VideoId,
				Title:    song.Name,
				Artist:   song.ChannelName,
				Duration: song.Duration,
			})
		}
		result <- brookResult{
			songs:        songs,
			continuation: page.Info.ContinuationToken,
		}
	}()

	select {
	case <-ctx.Done():
		return nil, "", ctx.Err()
	case page := <-result:
		return page.songs, page.continuation, page.err
	}
}

func (c Client) Search(ctx context.Context, query string, page int) (SearchPage, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return SearchPage{}, errors.New("search query is empty")
	}
	if page < 1 {
		page = 1
	}

	provider := c.provider
	if provider == nil {
		provider = brookProvider{}
	}

	var (
		songs        []musicSong
		continuation string
		err          error
	)
	for currentPage := 1; currentPage <= page; currentPage++ {
		songs, continuation, err = provider.SearchSongs(ctx, query, continuation)
		if err != nil {
			return SearchPage{}, fmt.Errorf("YouTube Music search failed: %w", err)
		}
		if currentPage < page && continuation == "" {
			return SearchPage{}, nil
		}
	}

	limit := c.Limit
	if limit <= 0 {
		limit = defaultLimit
	}
	songs = songs[:min(limit, len(songs))]

	tracks := make([]Track, 0, len(songs))
	for _, song := range songs {
		if song.VideoID == "" || song.Title == "" {
			continue
		}
		tracks = append(tracks, Track{
			ID:       song.VideoID,
			Title:    song.Title,
			Artist:   song.Artist,
			Duration: parseMusicDuration(song.Duration),
			URL:      "https://music.youtube.com/watch?v=" + song.VideoID,
		})
	}
	return SearchPage{Tracks: tracks, HasNext: continuation != ""}, nil
}

func parseMusicDuration(value string) time.Duration {
	parts := strings.Split(value, ":")
	if len(parts) == 0 {
		return 0
	}

	var seconds int64
	for _, part := range parts {
		number, err := strconv.ParseInt(part, 10, 64)
		if err != nil || number < 0 {
			return 0
		}
		seconds = seconds*60 + number
	}
	return time.Duration(seconds) * time.Second
}
