package config

import (
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSettingsRoundTripPreservesCurrentMusicDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	defaults := Config{
		MusicDir:          `C:\new-install\music`,
		SilentIntervalMin: 900,
		SilentIntervalMax: 1800,
		TimeBegin:         "2138",
		TimeOver:          "0832",
		Possibility:       60,
		SkipInitialSound:  true,
		RythmicPauseMin:   0.2,
		RythmicPauseMax:   0.4,
	}
	settings := defaults
	settings.Force = true
	settings.TimeBegin = "2200"
	if err := saveSettings(path, settings); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadSettings(path, defaults)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Force || loaded.TimeBegin != "2200" {
		t.Fatalf("settings did not round-trip: %+v", loaded)
	}
	if loaded.MusicDir != defaults.MusicDir {
		t.Fatalf("music directory = %q, want current install path %q", loaded.MusicDir, defaults.MusicDir)
	}
}

func TestValidateRejectsInvalidSettings(t *testing.T) {
	cfg := Config{
		TimeBegin:         "2560",
		TimeOver:          "0832",
		Possibility:       60,
		SilentIntervalMin: 20,
		SilentIntervalMax: 10,
		RythmicPauseMin:   0.2,
		RythmicPauseMax:   0.4,
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate accepted an invalid time and reversed interval")
	}
}

func TestDefaultSettingsMatchLegacyLaunchFlags(t *testing.T) {
	cfg := DefaultConfig()
	if !cfg.SkipInitialSound {
		t.Fatal("default settings should skip the initial sound")
	}
	if runtime.GOOS == "windows" && !cfg.UseAudioplayer {
		t.Fatal("Windows defaults should enable audioplayer")
	}
}

func TestLoadSettingsRejectsNonObjectJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("null"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadSettings(path, Config{}); err == nil {
		t.Fatal("loadSettings accepted null instead of a settings object")
	}
}

func TestValidateRejectsRhythmicPauseOverflow(t *testing.T) {
	cfg := Config{
		TimeBegin:         "2138",
		TimeOver:          "0832",
		Possibility:       60,
		SilentIntervalMin: 900,
		SilentIntervalMax: 1800,
		RythmicPauseMin:   0,
		RythmicPauseMax:   float64(math.MaxInt64) / 1000,
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate accepted a rhythmic pause that overflows time.Duration")
	}
}
