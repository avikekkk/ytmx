//go:build !unix || !cgo

package player

import (
	"errors"
	"time"

	"ytmx/internal/youtube"
)

type State struct {
	Position     time.Duration
	Duration     time.Duration
	AudioBitrate int
	Volume       int
	Paused       bool
	Idle         bool
}

type Player interface {
	Play(youtube.Track) error
	TogglePause() (bool, error)
	Stop() error
	Seek(time.Duration) error
	AdjustVolume(int) error
	State() (State, error)
	Close() error
}

var ErrNotPlaying = errors.New("nothing is playing")

type MPV struct{}

func NewMPV() (*MPV, error)               { return nil, unsupported() }
func (p *MPV) Play(youtube.Track) error   { return unsupported() }
func (p *MPV) TogglePause() (bool, error) { return false, unsupported() }
func (p *MPV) Stop() error                { return unsupported() }
func (p *MPV) Seek(time.Duration) error   { return unsupported() }
func (p *MPV) AdjustVolume(int) error     { return unsupported() }
func (p *MPV) State() (State, error)      { return State{}, unsupported() }
func (p *MPV) Close() error               { return nil }

func unsupported() error {
	return errors.New("playback requires Unix, CGO, and libmpv")
}
