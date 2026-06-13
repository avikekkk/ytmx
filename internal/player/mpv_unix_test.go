//go:build unix && cgo

package player

import (
	"errors"
	"testing"
	"time"
)

func TestStateWithNoActiveTrackReturnsErrNotPlaying(t *testing.T) {
	p, err := NewMPV()
	if err != nil {
		t.Fatalf("NewMPV() error = %v", err)
	}
	t.Cleanup(func() {
		if err := p.Close(); err != nil {
			t.Errorf("Close() error = %v", err)
		}
	})

	_, err = p.State()
	if !errors.Is(err, ErrNotPlaying) {
		t.Fatalf("State() error = %v, want ErrNotPlaying", err)
	}
}

func TestClearStatePreservesVolume(t *testing.T) {
	p := &MPV{
		playing: true,
		state: State{
			Position:     time.Minute,
			Duration:     3 * time.Minute,
			AudioBitrate: 128000,
			Volume:       75,
			Paused:       true,
		},
	}

	p.clearStateLocked()

	if p.playing {
		t.Fatal("clearStateLocked() should clear playing")
	}
	if p.state.Volume != 75 {
		t.Fatalf("volume = %d, want 75", p.state.Volume)
	}
	if !p.state.Idle || p.state.Position != 0 || p.state.Duration != 0 || p.state.AudioBitrate != 0 || p.state.Paused {
		t.Fatalf("unexpected cleared state: %+v", p.state)
	}
}

func TestSecondsToDuration(t *testing.T) {
	got := secondsToDuration(float64(90.5))
	want := 90*time.Second + 500*time.Millisecond
	if got != want {
		t.Fatalf("secondsToDuration() = %s, want %s", got, want)
	}
}
