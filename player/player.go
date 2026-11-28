package player

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// SoundPlayer handles audio playback
type SoundPlayer struct {
	useAudioplayer bool
}

// NewSoundPlayer creates a new SoundPlayer instance
func NewSoundPlayer(useAudioplayer bool) *SoundPlayer {
	return &SoundPlayer{
		useAudioplayer: useAudioplayer,
	}
}

// GetRandomAudioFile returns a random audio file path from the music directory
func GetRandomAudioFile(musicDir string, useAudioplayer bool) (string, error) {
	files, err := os.ReadDir(musicDir)
	if err != nil {
		return "", fmt.Errorf("failed to read music directory: %w", err)
	}

	var audioFiles []string
	for _, file := range files {
		if !file.IsDir() && isSupportedAudioFile(file.Name(), useAudioplayer) {
			audioFiles = append(audioFiles, file.Name())
		}
	}

	if len(audioFiles) == 0 {
		return "", fmt.Errorf("no audio files found in %s", musicDir)
	}

	randomIndex := rand.Intn(len(audioFiles))
	selectedFile := audioFiles[randomIndex]
	fmt.Println("Selected", selectedFile)

	fullPath := filepath.Join(musicDir, selectedFile)
	return fullPath, nil
}

func isSupportedAudioFile(name string, useAudioplayer bool) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".wav":
		return true
	case ".mp3":
		return runtime.GOOS == "windows" && useAudioplayer
	default:
		return false
	}
}

// SetVolume generates a random volume level
func SetVolume(min, max float64) float64 {
	return min + rand.Float64()*(max-min)
}

// PlaySound plays an audio file using platform-specific methods
func (sp *SoundPlayer) PlaySound(audioFile string) error {
	platform := runtime.GOOS
	switch platform {
	case "linux":
		if sp.useAudioplayer {
			return fmt.Errorf("audioplayer backend is only available on Windows")
		}
		cmd := exec.Command("aplay", "-D", "plughw:CARD=D1,DEV=0", audioFile)
		err := cmd.Run()
		if err != nil {
			return fmt.Errorf("failed to play sound on Linux: %w", err)
		}
	case "windows":
		if sp.useAudioplayer {
			if err := playWithAudioplayer(audioFile); err != nil {
				return fmt.Errorf("failed to play sound on Windows: %w", err)
			}
		} else {
			cmd := exec.Command("powershell", "-c",
				fmt.Sprintf(`(New-Object Media.SoundPlayer "%s").PlaySync()`, audioFile))
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("failed to play sound on Windows: %w", err)
			}
		}
	default:
		return fmt.Errorf("unsupported platform: %s", platform)
	}

	fmt.Println("BOOM")
	return nil
}
