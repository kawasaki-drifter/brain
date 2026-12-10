package video

import (
	"testing"
	"time"
)

func TestTSourceForPTS_ZeroStartLeavesNilUnset(t *testing.T) {
	d := New(Config{StreamID: "s1"})
	if got := d.tSourceForPTS(1234); got != nil {
		t.Errorf("tSourceForPTS with unset StreamStartTime = %v, want nil (phase-4 behaviour unchanged)", *got)
	}
}

func TestTSourceForPTS_AnchorsRelativePTS(t *testing.T) {
	start := time.Date(2026, 12, 10, 6, 0, 0, 0, time.UTC)
	d := New(Config{StreamID: "s1", StreamStartTime: start})
	got := d.tSourceForPTS(2500)
	if got == nil {
		t.Fatal("tSourceForPTS returned nil with StreamStartTime set")
	}
	want := start.Add(2500 * time.Millisecond)
	if !got.Equal(want) {
		t.Errorf("tSourceForPTS(2500) = %v, want %v", got, want)
	}
}
