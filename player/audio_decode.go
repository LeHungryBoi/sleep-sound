package player

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/hajimehoshi/go-mp3"
)

type decodedAudio struct {
	samples    []float32
	sampleRate int
	channels   int
}

func decodeAudioFile(path string) (decodedAudio, error) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".wav":
		data, err := os.ReadFile(path)
		if err != nil {
			return decodedAudio{}, fmt.Errorf("read WAV file %q: %w", path, err)
		}
		audio, err := decodeWAVData(data)
		if err != nil {
			return decodedAudio{}, fmt.Errorf("decode WAV file %q: %w", path, err)
		}
		return audio, nil
	case ".mp3":
		file, err := os.Open(path)
		if err != nil {
			return decodedAudio{}, fmt.Errorf("open MP3 file %q: %w", path, err)
		}
		defer file.Close()

		decoder, err := mp3.NewDecoder(file)
		if err != nil {
			return decodedAudio{}, fmt.Errorf("decode MP3 file %q: %w", path, err)
		}
		data, err := io.ReadAll(decoder)
		if err != nil {
			return decodedAudio{}, fmt.Errorf("read decoded MP3 samples from %q: %w", path, err)
		}
		if len(data) == 0 || len(data)%4 != 0 || decoder.SampleRate() <= 0 {
			return decodedAudio{}, fmt.Errorf("MP3 decoder returned invalid audio data")
		}

		samples := make([]float32, len(data)/2)
		for i := range samples {
			samples[i] = float32(int16(binary.LittleEndian.Uint16(data[i*2:]))) / 32768
		}
		return decodedAudio{samples: samples, sampleRate: decoder.SampleRate(), channels: 2}, nil
	default:
		return decodedAudio{}, fmt.Errorf("unsupported audio file extension %q", filepath.Ext(path))
	}
}

func decodeWAVData(file []byte) (decodedAudio, error) {
	if len(file) < 12 || string(file[:4]) != "RIFF" || string(file[8:12]) != "WAVE" {
		return decodedAudio{}, fmt.Errorf("invalid RIFF/WAVE file")
	}

	var formatChunk, audioData []byte
	for offset := 12; offset+8 <= len(file); {
		chunkSize := uint64(binary.LittleEndian.Uint32(file[offset+4 : offset+8]))
		chunkStart := uint64(offset + 8)
		chunkEnd := chunkStart + chunkSize
		if chunkEnd > uint64(len(file)) {
			return decodedAudio{}, fmt.Errorf("truncated WAV chunk")
		}

		switch string(file[offset : offset+4]) {
		case "fmt ":
			if formatChunk == nil {
				formatChunk = file[chunkStart:chunkEnd]
			}
		case "data":
			if audioData == nil {
				audioData = file[chunkStart:chunkEnd]
			}
		}

		next := chunkEnd + (chunkSize & 1)
		if next > uint64(len(file)) {
			return decodedAudio{}, fmt.Errorf("truncated WAV chunk padding")
		}
		offset = int(next)
	}
	if len(formatChunk) < 16 || len(audioData) == 0 {
		return decodedAudio{}, fmt.Errorf("WAV file is missing its format or audio data")
	}

	formatTag := binary.LittleEndian.Uint16(formatChunk[0:2])
	channels := int(binary.LittleEndian.Uint16(formatChunk[2:4]))
	sampleRate := int(binary.LittleEndian.Uint32(formatChunk[4:8]))
	blockAlign := int(binary.LittleEndian.Uint16(formatChunk[12:14]))
	bitsPerSample := int(binary.LittleEndian.Uint16(formatChunk[14:16]))
	validBits := bitsPerSample

	if formatTag == 0xfffe {
		if len(formatChunk) < 40 || binary.LittleEndian.Uint16(formatChunk[16:18]) < 22 {
			return decodedAudio{}, fmt.Errorf("invalid extensible WAV format")
		}
		validBits = int(binary.LittleEndian.Uint16(formatChunk[18:20]))
		if validBits == 0 {
			validBits = bitsPerSample
		}
		guidTail := []byte{0, 0, 0x10, 0, 0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71}
		if !bytes.Equal(formatChunk[28:40], guidTail) {
			return decodedAudio{}, fmt.Errorf("unsupported extensible WAV subformat")
		}
		subformat := binary.LittleEndian.Uint32(formatChunk[24:28])
		if subformat != 1 && subformat != 3 {
			return decodedAudio{}, fmt.Errorf("unsupported extensible WAV format tag %d", subformat)
		}
		formatTag = uint16(subformat)
	}

	if channels < 1 || channels > 2 || sampleRate < 8000 || sampleRate > 384000 {
		return decodedAudio{}, fmt.Errorf("unsupported WAV channel count or sample rate")
	}
	if blockAlign <= 0 || blockAlign < channels*((bitsPerSample+7)/8) || len(audioData)%blockAlign != 0 {
		return decodedAudio{}, fmt.Errorf("invalid WAV block alignment")
	}
	if validBits <= 0 || validBits > bitsPerSample {
		return decodedAudio{}, fmt.Errorf("invalid WAV valid-bits field")
	}
	if formatTag == 3 {
		if (bitsPerSample != 32 && bitsPerSample != 64) || validBits != bitsPerSample {
			return decodedAudio{}, fmt.Errorf("unsupported IEEE-float WAV bit depth")
		}
	} else if formatTag == 1 {
		if bitsPerSample != 8 && bitsPerSample != 16 && bitsPerSample != 24 && bitsPerSample != 32 {
			return decodedAudio{}, fmt.Errorf("unsupported PCM WAV bit depth")
		}
	} else {
		return decodedAudio{}, fmt.Errorf("unsupported WAV format tag %d", formatTag)
	}

	bytesPerSample := (bitsPerSample + 7) / 8
	frames := len(audioData) / blockAlign
	samples := make([]float32, frames*channels)
	for frame := 0; frame < frames; frame++ {
		for channel := 0; channel < channels; channel++ {
			offset := frame*blockAlign + channel*bytesPerSample
			sample, err := decodeWAVSample(audioData[offset:offset+bytesPerSample], formatTag, bitsPerSample, validBits)
			if err != nil {
				return decodedAudio{}, err
			}
			samples[frame*channels+channel] = sample
		}
	}
	return decodedAudio{samples: samples, sampleRate: sampleRate, channels: channels}, nil
}

func decodeWAVSample(data []byte, formatTag uint16, bitsPerSample, validBits int) (float32, error) {
	var sample float64
	if formatTag == 3 {
		if bitsPerSample == 32 {
			sample = float64(math.Float32frombits(binary.LittleEndian.Uint32(data)))
		} else {
			sample = math.Float64frombits(binary.LittleEndian.Uint64(data))
		}
		if math.IsNaN(sample) || math.IsInf(sample, 0) {
			return 0, fmt.Errorf("WAV contains a non-finite audio sample")
		}
	} else {
		switch bitsPerSample {
		case 8:
			value := int(data[0]) - 128
			if validBits < bitsPerSample {
				value >>= bitsPerSample - validBits
			}
			sample = float64(value) / math.Ldexp(1, validBits-1)
		case 16:
			sample = float64(int16(binary.LittleEndian.Uint16(data))) / 32768
		case 24:
			value := int32(data[0]) | int32(data[1])<<8 | int32(data[2])<<16
			if value&0x800000 != 0 {
				value |= ^0xffffff
			}
			sample = float64(value) / 8388608
		case 32:
			value := int32(binary.LittleEndian.Uint32(data))
			if validBits < bitsPerSample {
				value >>= bitsPerSample - validBits
			}
			sample = float64(value) / math.Ldexp(1, validBits-1)
		}
		if bitsPerSample == 16 && validBits < bitsPerSample {
			value := int16(binary.LittleEndian.Uint16(data)) >> (bitsPerSample - validBits)
			sample = float64(value) / math.Ldexp(1, validBits-1)
		}
		if bitsPerSample == 24 && validBits < bitsPerSample {
			value := int32(data[0]) | int32(data[1])<<8 | int32(data[2])<<16
			if value&0x800000 != 0 {
				value |= ^0xffffff
			}
			value >>= bitsPerSample - validBits
			sample = float64(value) / math.Ldexp(1, validBits-1)
		}
	}
	if sample < -1 {
		sample = -1
	} else if sample > 1 {
		sample = 1
	}
	return float32(sample), nil
}

func convertAudioSamples(input decodedAudio, targetRate, targetChannels int) ([]float32, error) {
	if input.sampleRate <= 0 || input.channels < 1 || input.channels > 2 ||
		len(input.samples) == 0 || len(input.samples)%input.channels != 0 {
		return nil, fmt.Errorf("invalid decoded audio")
	}
	if targetRate <= 0 || (targetChannels != 1 && targetChannels != 2) {
		return nil, fmt.Errorf("invalid WASAPI output format")
	}

	sourceFrames := len(input.samples) / input.channels
	outputFrames := int(math.Round(float64(sourceFrames) * float64(targetRate) / float64(input.sampleRate)))
	if outputFrames < 1 {
		outputFrames = 1
	}
	output := make([]float32, outputFrames*targetChannels)
	ratio := float64(input.sampleRate) / float64(targetRate)

	for frame := 0; frame < outputFrames; frame++ {
		start := float64(frame) * ratio
		end := math.Min(float64(frame+1)*ratio, float64(sourceFrames))
		if end <= start {
			start = math.Max(0, float64(sourceFrames)-1)
			end = float64(sourceFrames)
		}
		firstSourceFrame := int(math.Floor(start))
		lastSourceFrame := int(math.Ceil(end))
		for channel := 0; channel < targetChannels; channel++ {
			var total float64
			for sourceFrame := firstSourceFrame; sourceFrame < lastSourceFrame; sourceFrame++ {
				if sourceFrame < 0 || sourceFrame >= sourceFrames {
					continue
				}
				overlap := math.Min(end, float64(sourceFrame+1)) - math.Max(start, float64(sourceFrame))
				if overlap <= 0 {
					continue
				}
				total += float64(mappedAudioSample(input, sourceFrame, channel, targetChannels)) * overlap
			}
			output[frame*targetChannels+channel] = float32(total / (end - start))
		}
	}
	return output, nil
}

func mappedAudioSample(input decodedAudio, frame, outputChannel, outputChannels int) float32 {
	if outputChannels == 1 && input.channels == 2 {
		left := input.samples[frame*2]
		right := input.samples[frame*2+1]
		return (left + right) / 2
	}
	if input.channels == 1 {
		return input.samples[frame]
	}
	return input.samples[frame*input.channels+outputChannel]
}
