package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Config holds all configuration for the sleep sound application
type Config struct {
	MusicDir          string  `json:"-"`
	SilentIntervalMin int     `json:"silent_interval_min"`
	SilentIntervalMax int     `json:"silent_interval_max"`
	TimeBegin         string  `json:"time_begin"`
	TimeOver          string  `json:"time_over"`
	Possibility       int     `json:"possibility"`
	Force             bool    `json:"force"`
	SkipInitialSound  bool    `json:"skip_initial_sound"`
	Verbose           bool    `json:"verbose"`
	UseAudioplayer    bool    `json:"use_audioplayer"`
	RythmicPauseMin   float64 `json:"rythmic_pause_min"`
	RythmicPauseMax   float64 `json:"rythmic_pause_max"`
	DebugInterval     bool    `json:"debug_interval"`
	AlwaysPlay        bool    `json:"always_play"`
}

// DefaultConfig returns a Config with default values
func DefaultConfig() *Config {
	runningDir, _ := os.Getwd()
	musicDir := filepath.Join(runningDir, "music")

	return &Config{
		MusicDir:          musicDir,
		SilentIntervalMin: 900,
		SilentIntervalMax: 1800,
		TimeBegin:         "2138",
		TimeOver:          "0832",
		Possibility:       60,
		Force:             false,
		SkipInitialSound:  true,
		Verbose:           false,
		UseAudioplayer:    runtime.GOOS == "windows",
		RythmicPauseMin:   0.2,
		RythmicPauseMax:   0.4,
		DebugInterval:     false,
	}
}

// ApplyDebugSettings applies debug settings when debug interval mode is enabled
func (c *Config) ApplyDebugSettings() {
	if c.DebugInterval {
		c.SilentIntervalMin = 1
		c.SilentIntervalMax = 2
		c.RythmicPauseMin = 0.2
		c.RythmicPauseMax = 0.4
		fmt.Println("short silent interval")
	}
}
