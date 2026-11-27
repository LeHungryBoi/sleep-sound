package eventlog

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	maxAge   = 7 * 24 * time.Hour
	maxItems = 1000
)

type Event struct {
	At    time.Time `json:"at"`
	Sound string    `json:"sound"`
}

type Log struct {
	mu     sync.RWMutex
	path   string
	events []Event
}

func Open() (*Log, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("get user config directory: %w", err)
	}
	dir := filepath.Join(configDir, "SleepSound")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create timeline directory: %w", err)
	}

	return openFromPath(filepath.Join(dir, "events.json"))
}

func openFromPath(path string) (*Log, error) {
	log := &Log{path: path}
	data, err := os.ReadFile(log.path)
	if err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("read timeline: %w", err)
	}
	if err == nil {
		if err := json.Unmarshal(data, &log.events); err != nil {
			return nil, fmt.Errorf("parse timeline: %w", err)
		}
	}
	log.prune(time.Now())
	return log, nil
}

func (l *Log) Add(at time.Time, soundPath string) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.events = append(l.events, Event{
		At:    at,
		Sound: strings.TrimSuffix(filepath.Base(soundPath), filepath.Ext(soundPath)),
	})
	l.prune(at)

	data, err := json.Marshal(l.events)
	if err != nil {
		return fmt.Errorf("encode timeline: %w", err)
	}
	if err := os.WriteFile(l.path, data, 0600); err != nil {
		return fmt.Errorf("save timeline: %w", err)
	}
	return nil
}

func (l *Log) Recent(since time.Time) []Event {
	l.mu.RLock()
	defer l.mu.RUnlock()

	events := make([]Event, 0, len(l.events))
	for _, event := range l.events {
		if !event.At.Before(since) {
			events = append(events, event)
		}
	}
	return events
}

func (l *Log) prune(now time.Time) {
	cutoff := now.Add(-maxAge)
	kept := l.events[:0]
	for _, event := range l.events {
		if !event.At.Before(cutoff) {
			kept = append(kept, event)
		}
	}
	if len(kept) > maxItems {
		kept = kept[len(kept)-maxItems:]
	}
	l.events = kept
}
