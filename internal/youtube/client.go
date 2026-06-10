package youtube

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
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
	Search(context.Context, string) ([]Track, error)
}

type Client struct {
	Limit int
}

func NewClient() Client {
	return Client{Limit: defaultLimit}
}

type searchResult struct {
	ID         string      `json:"id"`
	Title      string      `json:"title"`
	Channel    string      `json:"channel"`
	Uploader   string      `json:"uploader"`
	Duration   interface{} `json:"duration"`
	WebpageURL string      `json:"webpage_url"`
	URL        string      `json:"url"`
}

func (c Client) Search(ctx context.Context, query string) ([]Track, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("search query is empty")
	}

	limit := c.Limit
	if limit <= 0 {
		limit = defaultLimit
	}

	cmd := exec.CommandContext(ctx, "yt-dlp",
		"--dump-single-json",
		"--flat-playlist",
		"--no-warnings",
		fmt.Sprintf("ytsearch%d:%s", limit, query),
	)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return nil, fmt.Errorf("yt-dlp search failed: %s", strings.TrimSpace(stderr.String()))
		}
		return nil, fmt.Errorf("yt-dlp search failed: %w", err)
	}

	var payload struct {
		Entries []searchResult `json:"entries"`
	}
	if err := json.Unmarshal(output, &payload); err != nil {
		return nil, fmt.Errorf("decode yt-dlp results: %w", err)
	}

	tracks := make([]Track, 0, len(payload.Entries))
	for _, entry := range payload.Entries {
		if entry.ID == "" || entry.Title == "" {
			continue
		}
		artist := entry.Channel
		if artist == "" {
			artist = entry.Uploader
		}
		url := entry.WebpageURL
		if url == "" || !strings.HasPrefix(url, "http") {
			url = entry.URL
		}
		if url == "" || !strings.HasPrefix(url, "http") {
			url = "https://www.youtube.com/watch?v=" + entry.ID
		}
		tracks = append(tracks, Track{
			ID:       entry.ID,
			Title:    entry.Title,
			Artist:   artist,
			Duration: parseDuration(entry.Duration),
			URL:      url,
		})
	}
	if len(tracks) == 0 && stderr.Len() > 0 {
		return nil, fmt.Errorf("yt-dlp search failed: %s", strings.TrimSpace(stderr.String()))
	}
	return tracks, nil
}

func parseDuration(value interface{}) time.Duration {
	switch duration := value.(type) {
	case float64:
		return time.Duration(duration * float64(time.Second))
	case string:
		seconds, err := strconv.ParseFloat(duration, 64)
		if err == nil {
			return time.Duration(seconds * float64(time.Second))
		}
	}
	return 0
}
