package youtube

import (
	"testing"
	"time"
)

func TestParseDuration(t *testing.T) {
	tests := []struct {
		name  string
		value interface{}
		want  time.Duration
	}{
		{name: "number", value: float64(125), want: 2*time.Minute + 5*time.Second},
		{name: "string", value: "90.5", want: 90*time.Second + 500*time.Millisecond},
		{name: "invalid", value: "unknown", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseDuration(tt.value); got != tt.want {
				t.Fatalf("parseDuration(%v) = %s, want %s", tt.value, got, tt.want)
			}
		})
	}
}

func TestDurationText(t *testing.T) {
	track := Track{Duration: 4*time.Minute + 9*time.Second}
	if got := track.DurationText(); got != "4:09" {
		t.Fatalf("DurationText() = %q, want %q", got, "4:09")
	}
}
