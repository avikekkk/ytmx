//go:build !unix

package player

import (
	"errors"
	"time"

	"ytmx/internal/youtube"
)

type State struct {
	Position time.Duration
	Duration time.Duration
	Volume   int
	Paused   bool
	Idle     bool
}

type Player interface {
	Play(youtube.Track) error
	TogglePause() (bool, error)
	Seek(time.Duration) error
	AdjustVolume(int) error
	State() (State, error)
	Close() error
}

type MPV struct{}

func NewMPV() *MPV                        { return &MPV{} }
func (p *MPV) Play(youtube.Track) error   { return unsupported() }
func (p *MPV) TogglePause() (bool, error) { return false, unsupported() }
func (p *MPV) Seek(time.Duration) error   { return unsupported() }
func (p *MPV) AdjustVolume(int) error     { return unsupported() }
func (p *MPV) State() (State, error)      { return State{}, unsupported() }
func (p *MPV) Close() error               { return nil }

func unsupported() error {
	return errors.New("playback is currently supported on Unix only")
}
