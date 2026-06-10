//go:build unix

package player

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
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

type MPV struct {
	mu        sync.Mutex
	cmd       *exec.Cmd
	socket    string
	logFile   *os.File
	lastError string
}

func NewMPV() *MPV {
	return &MPV{}
}

func (p *MPV) Play(track youtube.Track) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	_ = p.stopLocked()
	p.lastError = ""
	p.socket = filepath.Join(os.TempDir(), fmt.Sprintf("ytmx-mpv-%d.sock", time.Now().UnixNano()))

	logFile, err := os.CreateTemp("", "ytmx-mpv-*.log")
	if err != nil {
		return fmt.Errorf("create mpv log: %w", err)
	}
	p.logFile = logFile

	cmd := exec.Command("mpv",
		"--no-video",
		"--force-window=no",
		"--audio-client-name=ytmx",
		"--input-ipc-server="+p.socket,
		"--",
		track.URL,
	)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		p.cleanupLocked()
		return fmt.Errorf("start mpv: %w", err)
	}

	p.cmd = cmd
	exited := make(chan struct{})
	go p.wait(cmd, exited)

	socketReady := false
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if !socketReady {
			if _, err := os.Stat(p.socket); err == nil {
				socketReady = true
			}
		}
		if socketReady {
			var idle bool
			if err := p.getPropertyLocked("core-idle", &idle); err == nil && !idle {
				return nil
			}
		}
		select {
		case <-exited:
			return p.processErrorLocked("mpv exited before playback started")
		default:
		}
		time.Sleep(25 * time.Millisecond)
	}
	err = p.processErrorLocked("mpv did not start playback")
	_ = p.stopLocked()
	return err
}

func (p *MPV) TogglePause() (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var paused bool
	if err := p.getPropertyLocked("pause", &paused); err != nil {
		return false, err
	}
	paused = !paused
	return paused, p.commandLocked([]any{"set_property", "pause", paused}, nil)
}

func (p *MPV) Seek(delta time.Duration) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.commandLocked([]any{"seek", delta.Seconds(), "relative"}, nil)
}

func (p *MPV) AdjustVolume(delta int) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.commandLocked([]any{"add", "volume", delta}, nil)
}

func (p *MPV) State() (State, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	var state State
	if err := p.getPropertyLocked("time-pos", &state.Position); err != nil {
		return State{}, err
	}
	if err := p.getPropertyLocked("duration", &state.Duration); err != nil {
		return State{}, err
	}
	if err := p.getPropertyLocked("volume", &state.Volume); err != nil {
		return State{}, err
	}
	if err := p.getPropertyLocked("pause", &state.Paused); err != nil {
		return State{}, err
	}
	_ = p.getPropertyLocked("idle-active", &state.Idle)
	return state, nil
}

func (p *MPV) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stopLocked()
}

func (p *MPV) wait(cmd *exec.Cmd, exited chan<- struct{}) {
	err := cmd.Wait()
	close(exited)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cmd != cmd {
		return
	}
	if err != nil {
		p.lastError = p.readLogLocked()
	}
	p.cmd = nil
}

func (p *MPV) getPropertyLocked(name string, target any) error {
	var raw json.RawMessage
	if err := p.commandLocked([]any{"get_property", name}, &raw); err != nil {
		return err
	}

	switch value := target.(type) {
	case *time.Duration:
		var seconds float64
		if bytes.Equal(raw, []byte("null")) {
			*value = 0
			return nil
		}
		if err := json.Unmarshal(raw, &seconds); err != nil {
			return err
		}
		*value = time.Duration(seconds * float64(time.Second))
	case *int:
		var number float64
		if err := json.Unmarshal(raw, &number); err != nil {
			return err
		}
		*value = int(number)
	default:
		if err := json.Unmarshal(raw, target); err != nil {
			return err
		}
	}
	return nil
}

func (p *MPV) commandLocked(command []any, target any) error {
	if p.cmd == nil {
		if p.lastError != "" {
			return errors.New(p.lastError)
		}
		return errors.New("nothing is playing")
	}

	conn, err := net.DialTimeout("unix", p.socket, time.Second)
	if err != nil {
		return p.processErrorLocked("connect to mpv")
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))

	request := struct {
		Command []any `json:"command"`
	}{Command: command}
	if err := json.NewEncoder(conn).Encode(request); err != nil {
		return fmt.Errorf("send mpv command: %w", err)
	}

	var response struct {
		Error string          `json:"error"`
		Data  json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&response); err != nil {
		return fmt.Errorf("read mpv response: %w", err)
	}
	if response.Error != "success" {
		return fmt.Errorf("mpv: %s", response.Error)
	}
	if target != nil {
		raw, ok := target.(*json.RawMessage)
		if !ok {
			return errors.New("invalid mpv response target")
		}
		*raw = response.Data
	}
	return nil
}

func (p *MPV) stopLocked() error {
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
		p.cmd = nil
	}
	p.cleanupLocked()
	return nil
}

func (p *MPV) cleanupLocked() {
	if p.socket != "" {
		_ = os.Remove(p.socket)
		p.socket = ""
	}
	if p.logFile != nil {
		name := p.logFile.Name()
		_ = p.logFile.Close()
		_ = os.Remove(name)
		p.logFile = nil
	}
}

func (p *MPV) processErrorLocked(prefix string) error {
	details := p.readLogLocked()
	if details == "" {
		details = p.lastError
	}
	if details == "" {
		return errors.New(prefix)
	}
	return fmt.Errorf("%s: %s", prefix, details)
}

func (p *MPV) readLogLocked() string {
	if p.logFile == nil {
		return ""
	}
	_ = p.logFile.Sync()
	data, err := os.ReadFile(p.logFile.Name())
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) > 4 {
		lines = lines[len(lines)-4:]
	}
	return strings.Join(lines, " ")
}
