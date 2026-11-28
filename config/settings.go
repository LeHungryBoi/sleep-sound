package config

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Store struct {
	mu      sync.RWMutex
	current Config
	changed chan struct{}
}

func NewStore(initial Config) *Store {
	return &Store{current: initial, changed: make(chan struct{})}
}

func (s *Store) Snapshot() (Config, <-chan struct{}) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.current, s.changed
}

func (s *Store) Update(next Config) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current = next
	close(s.changed)
	s.changed = make(chan struct{})
}

func LoadUserSettings(defaults Config) (Config, error) {
	path, err := userSettingsPath()
	if err != nil {
		return Config{}, err
	}
	return loadSettings(path, defaults)
}

func SaveUserSettings(settings Config) error {
	if err := settings.Validate(); err != nil {
		return err
	}
	path, err := userSettingsPath()
	if err != nil {
		return err
	}
	return saveSettings(path, settings)
}

func saveSettings(path string, settings Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("create settings directory: %w", err)
	}
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		return fmt.Errorf("save settings: %w", err)
	}
	return nil
}

func (c Config) Validate() error {
	if err := validateClock(c.TimeBegin); err != nil {
		return fmt.Errorf("start time: %w", err)
	}
	if err := validateClock(c.TimeOver); err != nil {
		return fmt.Errorf("end time: %w", err)
	}
	if c.Possibility < 0 || c.Possibility > 100 {
		return fmt.Errorf("sound probability must be between 0 and 100")
	}
	if c.SilentIntervalMin < 0 || c.SilentIntervalMax < c.SilentIntervalMin {
		return fmt.Errorf("silent interval must have a non-negative minimum no greater than its maximum")
	}
	maxInt := int(^uint(0) >> 1)
	if c.SilentIntervalMax >= maxInt || int64(c.SilentIntervalMax) > math.MaxInt64/int64(time.Second) {
		return fmt.Errorf("silent interval is too large")
	}
	if math.IsNaN(c.RythmicPauseMin) || math.IsInf(c.RythmicPauseMin, 0) ||
		math.IsNaN(c.RythmicPauseMax) || math.IsInf(c.RythmicPauseMax, 0) ||
		c.RythmicPauseMin < 0 || c.RythmicPauseMax < c.RythmicPauseMin {
		return fmt.Errorf("rhythmic pause must have a finite, non-negative minimum no greater than its maximum")
	}
	if c.RythmicPauseMax*1000 >= float64(math.MaxInt64) {
		return fmt.Errorf("rhythmic pause is too large")
	}
	return nil
}

func validateClock(value string) error {
	if len(value) != 4 {
		return fmt.Errorf("use 24-hour HHMM format")
	}
	for _, digit := range value {
		if digit < '0' || digit > '9' {
			return fmt.Errorf("use 24-hour HHMM format")
		}
	}
	hour, err := strconv.Atoi(value[:2])
	if err != nil {
		return fmt.Errorf("use 24-hour HHMM format")
	}
	minute, err := strconv.Atoi(value[2:])
	if err != nil || hour > 23 || minute > 59 {
		return fmt.Errorf("use a valid 24-hour time")
	}
	return nil
}

func userSettingsPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("get user config directory: %w", err)
	}
	return filepath.Join(configDir, "SleepSound", "settings.json"), nil
}

func loadSettings(path string, defaults Config) (Config, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return defaults, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read settings: %w", err)
	}
	trimmed := strings.TrimSpace(string(data))
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return Config{}, fmt.Errorf("parse settings: expected a JSON object")
	}
	settings := defaults
	if err := json.Unmarshal(data, &settings); err != nil {
		return Config{}, fmt.Errorf("parse settings: %w", err)
	}
	settings.MusicDir = defaults.MusicDir
	if err := settings.Validate(); err != nil {
		return Config{}, fmt.Errorf("invalid saved settings: %w", err)
	}
	return settings, nil
}
