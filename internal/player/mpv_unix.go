//go:build unix && cgo

package player

import (
	"errors"
	"fmt"
	"sync"
	"time"

	mpv "github.com/supersonic-app/go-mpv"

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

type MPV struct {
	mu        sync.Mutex
	client    *mpv.Mpv
	eventDone chan struct{}
	state     State
	playing   bool
	closed    bool
}

func NewMPV() (*MPV, error) {
	client := mpv.Create()
	if client == nil {
		return nil, errors.New("create libmpv client")
	}

	options := map[string]string{
		"audio-client-name":      "ytmx",
		"force-window":           "no",
		"idle":                   "yes",
		"input-default-bindings": "no",
		"input-vo-keyboard":      "no",
		"osc":                    "no",
		"terminal":               "no",
		"video":                  "no",
	}
	for name, value := range options {
		if err := client.SetOptionString(name, value); err != nil {
			client.TerminateDestroy()
			return nil, fmt.Errorf("set libmpv option %q: %w", name, err)
		}
	}
	if err := client.Initialize(); err != nil {
		client.TerminateDestroy()
		return nil, fmt.Errorf("initialize libmpv: %w", err)
	}

	p := &MPV{
		client:    client,
		eventDone: make(chan struct{}),
		state:     State{Volume: 100, Idle: true},
	}
	go p.eventLoop(client)
	return p, nil
}

func (p *MPV) Play(track youtube.Track) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.readyLocked(); err != nil {
		return err
	}

	if err := p.client.Command([]string{"loadfile", track.URL, "replace"}); err != nil {
		return fmt.Errorf("play track: %w", err)
	}
	p.playing = true
	p.state.Position = 0
	p.state.Duration = 0
	p.state.AudioBitrate = 0
	p.state.Paused = false
	p.state.Idle = false
	return nil
}

func (p *MPV) TogglePause() (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.playingLocked(); err != nil {
		return false, err
	}

	paused := !p.state.Paused
	if err := p.client.SetProperty("pause", mpv.FORMAT_FLAG, paused); err != nil {
		return false, p.normalizeErrorLocked(err)
	}
	p.state.Paused = paused
	return paused, nil
}

func (p *MPV) Stop() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.readyLocked(); err != nil {
		return err
	}
	if !p.playing {
		return nil
	}

	if err := p.client.Command([]string{"stop"}); err != nil {
		return p.normalizeErrorLocked(err)
	}
	p.clearStateLocked()
	return nil
}

func (p *MPV) Seek(delta time.Duration) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.playingLocked(); err != nil {
		return err
	}
	if err := p.client.Command([]string{"seek", fmt.Sprintf("%.3f", delta.Seconds()), "relative"}); err != nil {
		return p.normalizeErrorLocked(err)
	}
	return nil
}

func (p *MPV) AdjustVolume(delta int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.playingLocked(); err != nil {
		return err
	}
	if err := p.client.Command([]string{"add", "volume", fmt.Sprintf("%d", delta)}); err != nil {
		return p.normalizeErrorLocked(err)
	}
	return nil
}

func (p *MPV) State() (State, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := p.playingLocked(); err != nil {
		return State{}, err
	}

	if value, err := p.client.GetProperty("time-pos", mpv.FORMAT_DOUBLE); err == nil {
		p.state.Position = secondsToDuration(value)
	} else if !propertyUnavailable(err) {
		return State{}, p.normalizeErrorLocked(err)
	}
	if value, err := p.client.GetProperty("duration", mpv.FORMAT_DOUBLE); err == nil {
		p.state.Duration = secondsToDuration(value)
	} else if !propertyUnavailable(err) {
		return State{}, p.normalizeErrorLocked(err)
	}
	if value, err := p.client.GetProperty("audio-bitrate", mpv.FORMAT_DOUBLE); err == nil {
		p.state.AudioBitrate = int(value.(float64))
	} else if propertyUnavailable(err) {
		p.state.AudioBitrate = 0
	} else {
		return State{}, p.normalizeErrorLocked(err)
	}
	if value, err := p.client.GetProperty("volume", mpv.FORMAT_DOUBLE); err == nil {
		p.state.Volume = int(value.(float64))
	} else if !propertyUnavailable(err) {
		return State{}, p.normalizeErrorLocked(err)
	}
	if value, err := p.client.GetProperty("pause", mpv.FORMAT_FLAG); err == nil {
		p.state.Paused = value.(bool)
	} else if !propertyUnavailable(err) {
		return State{}, p.normalizeErrorLocked(err)
	}
	return p.state, nil
}

func (p *MPV) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	p.playing = false
	client := p.client
	eventDone := p.eventDone
	p.mu.Unlock()

	client.Wakeup()
	<-eventDone
	client.TerminateDestroy()
	return nil
}

func (p *MPV) eventLoop(client *mpv.Mpv) {
	defer close(p.eventDone)
	for {
		event := client.WaitEvent(0.25)

		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return
		}
		switch event.Event_Id {
		case mpv.EVENT_END_FILE:
			if finalEndFile(event.Data) && p.idleLocked() {
				p.clearStateLocked()
			}
		case mpv.EVENT_SHUTDOWN:
			p.clearStateLocked()
			p.mu.Unlock()
			return
		}
		p.mu.Unlock()
	}
}

func (p *MPV) readyLocked() error {
	if p.closed || p.client == nil {
		return errors.New("libmpv player is closed")
	}
	return nil
}

func (p *MPV) playingLocked() error {
	if err := p.readyLocked(); err != nil {
		return err
	}
	if !p.playing {
		return ErrNotPlaying
	}
	return nil
}

func (p *MPV) normalizeErrorLocked(err error) error {
	if propertyUnavailable(err) || errors.Is(err, mpv.ERROR_NOTHING_TO_PLAY) {
		p.clearStateLocked()
		return ErrNotPlaying
	}
	return err
}

func (p *MPV) idleLocked() bool {
	value, err := p.client.GetProperty("idle-active", mpv.FORMAT_FLAG)
	if err != nil {
		return true
	}
	idle, ok := value.(bool)
	return !ok || idle
}

func (p *MPV) clearStateLocked() {
	volume := p.state.Volume
	p.state = State{Volume: volume, Idle: true}
	p.playing = false
}

func propertyUnavailable(err error) bool {
	return errors.Is(err, mpv.ERROR_PROPERTY_UNAVAILABLE)
}

func secondsToDuration(value any) time.Duration {
	return time.Duration(value.(float64) * float64(time.Second))
}
