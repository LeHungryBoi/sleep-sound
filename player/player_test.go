package player

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGetRandomAudioFileSelectsOnlySupportedAudio(t *testing.T) {
	musicDir := t.TempDir()
	for _, name := range []string{"readme.txt", ".gitkeep", "track.WAV", "sound.mp3"} {
		if err := os.WriteFile(filepath.Join(musicDir, name), []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(musicDir, "folder.wav"), 0700); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 10; i++ {
		path, err := GetRandomAudioFile(musicDir, true)
		if err != nil {
			t.Fatal(err)
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".wav" && ext != ".mp3" {
			t.Fatalf("selected unsupported file %q", path)
		}
	}
}

func TestGetRandomAudioFileReportsNoSupportedFiles(t *testing.T) {
	musicDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(musicDir, "readme.txt"), []byte("not audio"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := GetRandomAudioFile(musicDir, true); err == nil {
		t.Fatal("expected an error when the directory has no supported audio")
	}
}

func TestGetRandomAudioFileExcludesMP3FromSharedBackend(t *testing.T) {
	musicDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(musicDir, "sound.mp3"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := GetRandomAudioFile(musicDir, false); err == nil {
		t.Fatal("expected an error when the shared backend has no supported audio")
	}
}
