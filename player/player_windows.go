//go:build windows

package player

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	winmm                 = windows.NewLazySystemDLL("winmm.dll")
	mciSendStringProc     = winmm.NewProc("mciSendStringW")
	mciGetErrorStringProc = winmm.NewProc("mciGetErrorStringW")
	mciAliasCounter       uint64
)

func playWithAudioplayer(audioFile string) (result error) {
	mediaType, err := mediaTypeForAudio(audioFile)
	if err != nil {
		return err
	}

	alias := fmt.Sprintf("sleep_sound_%d", atomic.AddUint64(&mciAliasCounter, 1))
	if err := sendMCI(fmt.Sprintf(`open "%s" type %s alias %s`, audioFile, mediaType, alias)); err != nil {
		return fmt.Errorf("open audio file: %w", err)
	}
	defer func() {
		if err := sendMCI("close " + alias); err != nil && result == nil {
			result = fmt.Errorf("close audio file: %w", err)
		}
	}()

	if err := sendMCI("play " + alias + " wait"); err != nil {
		return fmt.Errorf("play audio file: %w", err)
	}
	return nil
}

func mediaTypeForAudio(audioFile string) (string, error) {
	switch strings.ToLower(filepath.Ext(audioFile)) {
	case ".wav":
		return "waveaudio", nil
	case ".mp3":
		return "mpegvideo", nil
	default:
		return "", fmt.Errorf("audioplayer supports WAV and MP3 files, not %q", filepath.Ext(audioFile))
	}
}

func sendMCI(command string) error {
	commandPointer, err := windows.UTF16PtrFromString(command)
	if err != nil {
		return fmt.Errorf("encode MCI command: %w", err)
	}
	result, _, _ := mciSendStringProc.Call(uintptr(unsafe.Pointer(commandPointer)), 0, 0, 0)
	if result == 0 {
		return nil
	}

	var message [256]uint16
	ok, _, _ := mciGetErrorStringProc.Call(result, uintptr(unsafe.Pointer(&message[0])), uintptr(len(message)))
	if ok == 0 {
		return fmt.Errorf("MCI error %d", result)
	}
	return fmt.Errorf("%s (MCI error %d)", windows.UTF16ToString(message[:]), result)
}
