package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveMusicDirPrefersExecutableDirectory(t *testing.T) {
	root := t.TempDir()
	executableDir := filepath.Join(root, "app")
	workingDir := filepath.Join(root, "working")
	for _, directory := range []string{
		filepath.Join(executableDir, "music"),
		filepath.Join(workingDir, "music"),
	} {
		if err := os.MkdirAll(directory, 0700); err != nil {
			t.Fatal(err)
		}
	}

	got, err := resolveMusicDir(filepath.Join(executableDir, "sleep-sound.exe"), workingDir)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(executableDir, "music"); got != want {
		t.Fatalf("music directory = %q, want %q", got, want)
	}
}

func TestResolveMusicDirFallsBackToWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	executableDir := filepath.Join(root, "app")
	workingDir := filepath.Join(root, "working")
	workingMusicDir := filepath.Join(workingDir, "music")
	if err := os.MkdirAll(workingMusicDir, 0700); err != nil {
		t.Fatal(err)
	}

	got, err := resolveMusicDir(filepath.Join(executableDir, "sleep-sound.exe"), workingDir)
	if err != nil {
		t.Fatal(err)
	}
	if got != workingMusicDir {
		t.Fatalf("music directory = %q, want %q", got, workingMusicDir)
	}
}
