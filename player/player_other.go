//go:build !windows

package player

import "fmt"

func playWithAudioplayer(string) error {
	return fmt.Errorf("audioplayer backend is only available on Windows")
}
