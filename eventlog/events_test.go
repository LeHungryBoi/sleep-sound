package eventlog

import (
	"path/filepath"
	"testing"
	"time"
)

func TestAddPersistsNamedSoundAndRecentFilters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.json")
	log := &Log{path: path}
	now := time.Now().Truncate(time.Second)
	if err := log.Add(now.Add(-25*time.Hour), filepath.Join("music", "old.wav")); err != nil {
		t.Fatal(err)
	}
	if err := log.Add(now, filepath.Join("music", "Thuk_01.wav")); err != nil {
		t.Fatal(err)
	}

	reopened, err := openFromPath(path)
	if err != nil {
		t.Fatal(err)
	}
	events := reopened.Recent(now.Add(-24 * time.Hour))
	if len(events) != 1 {
		t.Fatalf("Recent returned %d events, want 1", len(events))
	}
	if events[0].Sound != "Thuk_01" {
		t.Fatalf("sound name = %q, want %q", events[0].Sound, "Thuk_01")
	}
	if !events[0].At.Equal(now) {
		t.Fatalf("event time = %v, want %v", events[0].At, now)
	}
}
