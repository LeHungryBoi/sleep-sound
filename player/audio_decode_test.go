package player

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDecodeWAVIEEEFloat(t *testing.T) {
	samples := make([]byte, 8)
	binary.LittleEndian.PutUint32(samples[0:4], math.Float32bits(-0.75))
	binary.LittleEndian.PutUint32(samples[4:8], math.Float32bits(0.5))

	audio, err := decodeWAVData(wavFixture(3, 32, 2, 48000, samples))
	if err != nil {
		t.Fatal(err)
	}
	if audio.sampleRate != 48000 || audio.channels != 2 {
		t.Fatalf("decoded format = %d Hz, %d channels", audio.sampleRate, audio.channels)
	}
	if audio.samples[0] != -0.75 || audio.samples[1] != 0.5 {
		t.Fatalf("decoded samples = %v", audio.samples)
	}
}

func TestDecodeWAVPCM24(t *testing.T) {
	audio, err := decodeWAVData(wavFixture(1, 24, 1, 44100, []byte{0x00, 0x00, 0x40}))
	if err != nil {
		t.Fatal(err)
	}
	if len(audio.samples) != 1 || math.Abs(float64(audio.samples[0])-0.5) > 0.00001 {
		t.Fatalf("decoded samples = %v, want [0.5]", audio.samples)
	}
}

func TestConvertAudioSamplesResamplesAndDuplicatesMono(t *testing.T) {
	input := decodedAudio{samples: []float32{-0.5, 0.5}, sampleRate: 2, channels: 1}
	got, err := convertAudioSamples(input, 4, 2)
	if err != nil {
		t.Fatal(err)
	}
	want := []float32{-0.5, -0.5, -0.5, -0.5, 0.5, 0.5, 0.5, 0.5}
	if len(got) != len(want) {
		t.Fatalf("got %d samples, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("sample %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestDecodeBundledAudioFiles(t *testing.T) {
	musicDir := filepath.Join("..", "music")
	entries, err := os.ReadDir(musicDir)
	if os.IsNotExist(err) {
		t.Skip("bundled music directory is not present")
	}
	if err != nil {
		t.Fatal(err)
	}

	decodedCount := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		extension := strings.ToLower(filepath.Ext(entry.Name()))
		if extension != ".wav" && extension != ".mp3" {
			continue
		}
		audio, err := decodeAudioFile(filepath.Join(musicDir, entry.Name()))
		if err != nil {
			t.Errorf("decode bundled file %q: %v", entry.Name(), err)
			continue
		}
		if len(audio.samples) == 0 {
			t.Errorf("decoded bundled file %q has no samples", entry.Name())
			continue
		}
		if _, err := convertAudioSamples(audio, 48000, 2); err != nil {
			t.Errorf("convert bundled file %q to 48 kHz stereo: %v", entry.Name(), err)
			continue
		}
		decodedCount++
	}
	if decodedCount == 0 {
		t.Skip("bundled music directory contains no supported audio")
	}
}

func wavFixture(formatTag, bitsPerSample, channels, sampleRate int, audioData []byte) []byte {
	format := make([]byte, 16)
	binary.LittleEndian.PutUint16(format[0:2], uint16(formatTag))
	binary.LittleEndian.PutUint16(format[2:4], uint16(channels))
	binary.LittleEndian.PutUint32(format[4:8], uint32(sampleRate))
	blockAlign := channels * bitsPerSample / 8
	binary.LittleEndian.PutUint32(format[8:12], uint32(sampleRate*blockAlign))
	binary.LittleEndian.PutUint16(format[12:14], uint16(blockAlign))
	binary.LittleEndian.PutUint16(format[14:16], uint16(bitsPerSample))

	size := 4 + 8 + len(format) + 8 + len(audioData) + len(audioData)%2
	file := make([]byte, 12, 8+size)
	copy(file[0:4], "RIFF")
	binary.LittleEndian.PutUint32(file[4:8], uint32(size))
	copy(file[8:12], "WAVE")
	file = append(file, []byte("fmt ")...)
	file = binary.LittleEndian.AppendUint32(file, uint32(len(format)))
	file = append(file, format...)
	file = append(file, []byte("data")...)
	file = binary.LittleEndian.AppendUint32(file, uint32(len(audioData)))
	file = append(file, audioData...)
	if len(audioData)%2 != 0 {
		file = append(file, 0)
	}
	return file
}
