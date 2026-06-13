package lastfm

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	gobble "github.com/twoscott/gobble-fm/lastfm"
	"github.com/twoscott/gobble-fm/session"

	"ytmx/internal/youtube"
)

const (
	apiKeyEnv     = "LASTFM_API_KEY"
	apiSecretEnv  = "LASTFM_API_SECRET"
	sessionKeyEnv = "LASTFM_SESSION_KEY"
)

type Scrobbler interface {
	UpdateNowPlaying(youtube.Track) error
	Scrobble(youtube.Track, time.Time) error
}

type Connector interface {
	Scrobbler
	Connected() bool
	BeginAuthorization() (string, error)
	FinishAuthorization() error
	Profile() (Profile, error)
	Disconnect() error
}

type Profile struct {
	Username  string
	RealName  string
	URL       string
	Country   string
	Playcount int
}

type Client struct {
	client       *session.Client
	pendingToken string
}

func New(apiKey, secret, sessionKey string) (*Client, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, errors.New("LASTFM_API_KEY is required")
	}
	if strings.TrimSpace(secret) == "" {
		return nil, errors.New("LASTFM_API_SECRET is required")
	}
	client := session.NewClientWithTimeout(apiKey, secret, 10)
	if strings.TrimSpace(sessionKey) != "" {
		client.SetSessionKey(sessionKey)
	}
	return &Client{client: client}, nil
}

func NewFromEnvironment() (*Client, error) {
	apiKey := os.Getenv(apiKeyEnv)
	secret := os.Getenv(apiSecretEnv)
	sessionKey := os.Getenv(sessionKeyEnv)
	if apiKey == "" && secret == "" && sessionKey == "" {
		return nil, nil
	}
	if sessionKey == "" {
		var err error
		sessionKey, err = readSessionKey()
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("read Last.fm session key: %w", err)
		}
	}
	return New(apiKey, secret, sessionKey)
}

func (c *Client) UpdateNowPlaying(track youtube.Track) error {
	if !c.Connected() {
		return errors.New("Last.fm is not connected")
	}
	result, err := c.client.Track.UpdateNowPlaying(gobble.UpdateNowPlayingParams{
		Artist:   track.Artist,
		Track:    track.Title,
		Duration: gobble.Duration(track.Duration),
	})
	if err != nil {
		return err
	}
	if result.Ignored.Code != gobble.ScrobbleNotIgnored {
		return errors.New(result.Ignored.Message)
	}
	return nil
}

func (c *Client) Scrobble(track youtube.Track, startedAt time.Time) error {
	if !c.Connected() {
		return errors.New("Last.fm is not connected")
	}
	result, err := c.client.Track.Scrobble(gobble.ScrobbleParams{
		Artist:   track.Artist,
		Track:    track.Title,
		Duration: gobble.Duration(track.Duration),
		Time:     startedAt,
	})
	if err != nil {
		return err
	}
	if result.Scrobble.Ignored.Code != gobble.ScrobbleNotIgnored {
		return errors.New(result.Scrobble.Ignored.Message())
	}
	return nil
}

func (c *Client) Connected() bool {
	return c != nil && c.client != nil && strings.TrimSpace(c.client.SessionKey) != ""
}

func (c *Client) BeginAuthorization() (string, error) {
	token, err := c.client.Auth.Token()
	if err != nil {
		return "", fmt.Errorf("get Last.fm auth token: %w", err)
	}
	c.pendingToken = token
	return c.client.AuthTokenURL(token), nil
}

func (c *Client) FinishAuthorization() error {
	if c.pendingToken == "" {
		return errors.New("start Last.fm authorization first")
	}
	if err := c.client.TokenLogin(c.pendingToken); err != nil {
		return fmt.Errorf("finish Last.fm authorization: %w", err)
	}
	c.pendingToken = ""
	if err := writeSessionKey(c.client.SessionKey); err != nil {
		return fmt.Errorf("save Last.fm session key: %w", err)
	}
	return nil
}

func (c *Client) Profile() (Profile, error) {
	if !c.Connected() {
		return Profile{}, errors.New("Last.fm is not connected")
	}
	info, err := c.client.User.SelfInfo()
	if err != nil {
		return Profile{}, err
	}
	return Profile{
		Username:  info.Name,
		RealName:  info.RealName,
		URL:       info.URL,
		Country:   info.Country,
		Playcount: info.Playcount,
	}, nil
}

func (c *Client) Disconnect() error {
	if os.Getenv(sessionKeyEnv) != "" {
		return errors.New("unset LASTFM_SESSION_KEY before disconnecting Last.fm")
	}
	c.client.SetSessionKey("")
	c.pendingToken = ""
	path, err := sessionKeyPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove Last.fm session key: %w", err)
	}
	return nil
}

func Authorize(input io.Reader, output io.Writer) error {
	apiKey := os.Getenv(apiKeyEnv)
	secret := os.Getenv(apiSecretEnv)
	if apiKey == "" || secret == "" {
		return errors.New("set LASTFM_API_KEY and LASTFM_API_SECRET before running `ytmx lastfm-auth`")
	}

	client, err := New(apiKey, secret, "")
	if err != nil {
		return err
	}
	url, err := client.BeginAuthorization()
	if err != nil {
		return err
	}
	fmt.Fprintf(output, "Authorize ytmx at:\n%s\n\nPress Enter after authorization: ", url)
	if _, err := bufio.NewReader(input).ReadString('\n'); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("wait for authorization: %w", err)
	}
	if err := client.FinishAuthorization(); err != nil {
		return err
	}
	fmt.Fprintln(output, "Last.fm authorization saved.")
	return nil
}

func sessionKeyPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(configDir, "ytmx", "lastfm-session-key"), nil
}

func readSessionKey() (string, error) {
	path, err := sessionKeyPath()
	if err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	return strings.TrimSpace(string(data)), err
}

func writeSessionKey(key string) error {
	path, err := sessionKeyPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.Chmod(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(strings.TrimSpace(key)+"\n"), 0o600); err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}
