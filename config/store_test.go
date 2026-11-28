package config

import (
	"testing"
)

func TestStoreUpdateNotifiesAndCopiesSettings(t *testing.T) {
	initial := DefaultConfig()
	store := NewStore(*initial)
	first, changed := store.Snapshot()
	first.Force = true
	current, _ := store.Snapshot()
	if current.Force {
		t.Fatal("snapshot mutation changed the stored settings")
	}

	next := *initial
	next.Force = true
	store.Update(next)
	select {
	case <-changed:
	default:
		t.Fatal("settings update did not notify waiters")
	}
	current, _ = store.Snapshot()
	if !current.Force {
		t.Fatal("updated settings were not published")
	}
}
