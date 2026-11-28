//go:build windows

package player

import (
	"encoding/binary"
	"fmt"
	"math"
	"runtime"
	"time"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/moutend/go-wca/pkg/wca"
)

const (
	waveFormatPCM       = 1
	waveFormatIEEEFloat = 3
)

type wasapiStream struct {
	client      *wca.IAudioClient
	render      *wca.IAudioRenderClient
	format      wca.WAVEFORMATEX
	bufferFrame uint32
	period      time.Duration
}

func playWithAudioplayer(audioFile string) error {
	audio, err := decodeAudioFile(audioFile)
	if err != nil {
		return err
	}
	return playExclusiveAudio(audio)
}

func playExclusiveAudio(audio decodedAudio) (result error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		return fmt.Errorf("initialize Windows audio COM: %w", err)
	}
	defer ole.CoUninitialize()

	var enumerator *wca.IMMDeviceEnumerator
	if err := wca.CoCreateInstance(wca.CLSID_MMDeviceEnumerator, 0, wca.CLSCTX_ALL, wca.IID_IMMDeviceEnumerator, &enumerator); err != nil {
		return fmt.Errorf("create Windows audio device enumerator: %w", err)
	}
	defer enumerator.Release()

	var device *wca.IMMDevice
	if err := enumerator.GetDefaultAudioEndpoint(wca.ERender, wca.EConsole, &device); err != nil {
		return fmt.Errorf("find default audio output device: %w", err)
	}
	defer device.Release()

	stream, err := openExclusiveStream(device, audio)
	if err != nil {
		return err
	}
	defer func() {
		if err := stream.close(); err != nil && result == nil {
			result = err
		}
	}()

	samples, err := convertAudioSamples(audio, int(stream.format.NSamplesPerSec), int(stream.format.NChannels))
	if err != nil {
		return err
	}
	data, err := encodeAudioSamples(samples, stream.format)
	if err != nil {
		return err
	}
	if err := stream.play(data); err != nil {
		return fmt.Errorf("play WASAPI exclusive audio: %w", err)
	}
	return nil
}

func openExclusiveStream(device *wca.IMMDevice, source decodedAudio) (*wasapiStream, error) {
	var probe *wca.IAudioClient
	if err := device.Activate(wca.IID_IAudioClient, wca.CLSCTX_ALL, nil, &probe); err != nil {
		return nil, fmt.Errorf("activate Windows audio client: %w", err)
	}
	defer probe.Release()

	var mixFormat *wca.WAVEFORMATEX
	if err := probe.GetMixFormat(&mixFormat); err != nil {
		return nil, fmt.Errorf("read Windows audio mix format: %w", err)
	}
	if mixFormat == nil {
		return nil, fmt.Errorf("Windows audio device returned an empty mix format")
	}
	defer ole.CoTaskMemFree(uintptr(unsafe.Pointer(mixFormat)))

	var defaultPeriod, minimumPeriod wca.REFERENCE_TIME
	if err := probe.GetDevicePeriod(&defaultPeriod, &minimumPeriod); err != nil {
		return nil, fmt.Errorf("read Windows audio device period: %w", err)
	}
	periods := uniqueReferenceTimes(minimumPeriod, defaultPeriod)
	if len(periods) == 0 {
		return nil, fmt.Errorf("Windows audio device returned an invalid period")
	}

	formats := exclusiveOutputFormats(source, mixFormat)
	var supportErr, initializeErr error
	for _, format := range formats {
		formatSupported := false
		for _, period := range periods {
			var client *wca.IAudioClient
			if err := device.Activate(wca.IID_IAudioClient, wca.CLSCTX_ALL, nil, &client); err != nil {
				return nil, fmt.Errorf("activate Windows audio client: %w", err)
			}

			if err := client.IsFormatSupported(wca.AUDCLNT_SHAREMODE_EXCLUSIVE, &format, nil); err != nil {
				supportErr = err
				client.Release()
				break
			}
			formatSupported = true

			if err := client.Initialize(wca.AUDCLNT_SHAREMODE_EXCLUSIVE, 0, period, 0, &format, nil); err != nil {
				client.Release()
				initializeErr = fmt.Errorf("%d Hz, %d channel(s), %d bit, %d period: %w",
					format.NSamplesPerSec, format.NChannels, format.WBitsPerSample, period, err)
				continue
			}

			var bufferFrames uint32
			if err := client.GetBufferSize(&bufferFrames); err != nil {
				client.Release()
				return nil, fmt.Errorf("get WASAPI buffer size: %w", err)
			}
			if bufferFrames == 0 {
				client.Release()
				return nil, fmt.Errorf("WASAPI returned an empty buffer")
			}

			var render *wca.IAudioRenderClient
			if err := client.GetService(wca.IID_IAudioRenderClient, &render); err != nil {
				client.Release()
				return nil, fmt.Errorf("get WASAPI render client: %w", err)
			}
			if render == nil {
				client.Release()
				return nil, fmt.Errorf("WASAPI returned an empty render client")
			}

			periodDuration := time.Duration(period) * 100
			if periodDuration <= 0 {
				periodDuration = time.Millisecond
			}
			return &wasapiStream{
				client:      client,
				render:      render,
				format:      format,
				bufferFrame: bufferFrames,
				period:      periodDuration,
			}, nil
		}
		if !formatSupported {
			continue
		}
	}

	if initializeErr != nil {
		return nil, fmt.Errorf("could not initialize a supported WASAPI exclusive format: %w", initializeErr)
	}
	if supportErr != nil {
		return nil, fmt.Errorf("audio device supports no tested WASAPI exclusive format: %w", supportErr)
	}
	return nil, fmt.Errorf("audio device supports no tested WASAPI exclusive format")
}

func uniqueReferenceTimes(values ...wca.REFERENCE_TIME) []wca.REFERENCE_TIME {
	var unique []wca.REFERENCE_TIME
	for _, value := range values {
		if value <= 0 {
			continue
		}
		found := false
		for _, existing := range unique {
			if value == existing {
				found = true
				break
			}
		}
		if !found {
			unique = append(unique, value)
		}
	}
	return unique
}

func exclusiveOutputFormats(source decodedAudio, mix *wca.WAVEFORMATEX) []wca.WAVEFORMATEX {
	rates := uniquePositiveInts(
		int(mix.NSamplesPerSec),
		source.sampleRate,
		48000,
		44100,
		96000,
		192000,
	)
	channels := uniquePositiveInts(int(mix.NChannels), source.channels, 2, 1)
	type sampleFormat struct {
		tag  uint16
		bits int
	}
	sampleFormats := []sampleFormat{
		{tag: waveFormatIEEEFloat, bits: 32},
		{tag: waveFormatPCM, bits: 16},
		{tag: waveFormatPCM, bits: 24},
		{tag: waveFormatPCM, bits: 32},
	}

	var formats []wca.WAVEFORMATEX
	for _, rate := range rates {
		if rate > 384000 {
			continue
		}
		for _, channelCount := range channels {
			if channelCount > 2 {
				continue
			}
			for _, sampleFormat := range sampleFormats {
				blockAlign := channelCount * sampleFormat.bits / 8
				formats = append(formats, wca.WAVEFORMATEX{
					WFormatTag:      sampleFormat.tag,
					NChannels:       uint16(channelCount),
					NSamplesPerSec:  uint32(rate),
					NAvgBytesPerSec: uint32(rate * blockAlign),
					NBlockAlign:     uint16(blockAlign),
					WBitsPerSample:  uint16(sampleFormat.bits),
				})
			}
		}
	}
	return formats
}

func uniquePositiveInts(values ...int) []int {
	var unique []int
	for _, value := range values {
		if value <= 0 {
			continue
		}
		found := false
		for _, existing := range unique {
			if value == existing {
				found = true
				break
			}
		}
		if !found {
			unique = append(unique, value)
		}
	}
	return unique
}

func encodeAudioSamples(samples []float32, format wca.WAVEFORMATEX) ([]byte, error) {
	channels := int(format.NChannels)
	bits := int(format.WBitsPerSample)
	bytesPerSample := bits / 8
	if channels < 1 || channels > 2 || bytesPerSample == 0 || len(samples)%channels != 0 {
		return nil, fmt.Errorf("invalid WASAPI sample format")
	}
	if format.WFormatTag == waveFormatIEEEFloat && bits != 32 {
		return nil, fmt.Errorf("unsupported WASAPI IEEE-float bit depth %d", bits)
	}
	if format.WFormatTag != waveFormatIEEEFloat && format.WFormatTag != waveFormatPCM {
		return nil, fmt.Errorf("unsupported WASAPI format tag %d", format.WFormatTag)
	}

	data := make([]byte, len(samples)*bytesPerSample)
	for i, sample := range samples {
		value := float64(sample)
		if value < -1 {
			value = -1
		} else if value > 1 {
			value = 1
		}
		offset := i * bytesPerSample
		if format.WFormatTag == waveFormatIEEEFloat {
			binary.LittleEndian.PutUint32(data[offset:offset+4], math.Float32bits(float32(value)))
			continue
		}
		switch bits {
		case 16:
			var pcm int16
			if value <= -1 {
				pcm = -1 << 15
			} else if value >= 1 {
				pcm = 1<<15 - 1
			} else {
				pcm = int16(math.Round(value * 32768))
			}
			binary.LittleEndian.PutUint16(data[offset:offset+2], uint16(pcm))
		case 24:
			var pcm int32
			if value <= -1 {
				pcm = -1 << 23
			} else if value >= 1 {
				pcm = 1<<23 - 1
			} else {
				pcm = int32(math.Round(value * (1 << 23)))
			}
			data[offset] = byte(pcm)
			data[offset+1] = byte(pcm >> 8)
			data[offset+2] = byte(pcm >> 16)
		case 32:
			var pcm int32
			if value <= -1 {
				pcm = -1 << 31
			} else if value >= 1 {
				pcm = 1<<31 - 1
			} else {
				pcm = int32(math.Round(value * (1 << 31)))
			}
			binary.LittleEndian.PutUint32(data[offset:offset+4], uint32(pcm))
		default:
			return nil, fmt.Errorf("unsupported WASAPI PCM bit depth %d", bits)
		}
	}
	return data, nil
}

func (stream *wasapiStream) close() error {
	if stream.render != nil {
		stream.render.Release()
		stream.render = nil
	}
	if stream.client != nil {
		stream.client.Release()
		stream.client = nil
	}
	return nil
}

func (stream *wasapiStream) play(data []byte) (result error) {
	frameSize := int(stream.format.NBlockAlign)
	if frameSize <= 0 || len(data)%frameSize != 0 {
		return fmt.Errorf("invalid WASAPI audio buffer")
	}
	totalFrames := len(data) / frameSize
	if totalFrames == 0 {
		return fmt.Errorf("WASAPI audio buffer is empty")
	}
	duration := time.Duration(totalFrames) * time.Second / time.Duration(stream.format.NSamplesPerSec)
	deadline := time.Now().Add(duration + 5*time.Second)

	if err := stream.client.Start(); err != nil {
		return fmt.Errorf("start WASAPI stream: %w", err)
	}
	started := true
	defer func() {
		if started {
			if err := stream.client.Stop(); err != nil && result == nil {
				result = fmt.Errorf("stop WASAPI stream: %w", err)
			}
		}
	}()

	offsetFrames := 0
	for offsetFrames < totalFrames {
		var padding uint32
		if err := stream.client.GetCurrentPadding(&padding); err != nil {
			return fmt.Errorf("read WASAPI buffer padding: %w", err)
		}
		if padding > stream.bufferFrame {
			return fmt.Errorf("WASAPI buffer padding exceeds its capacity")
		}
		availableFrames := int(stream.bufferFrame - padding)
		if availableFrames == 0 {
			if err := stream.waitForNextBuffer(deadline); err != nil {
				return err
			}
			continue
		}
		framesToWrite := minInt(availableFrames, totalFrames-offsetFrames)
		var renderData *byte
		if err := stream.render.GetBuffer(uint32(availableFrames), &renderData); err != nil {
			return fmt.Errorf("get WASAPI render buffer: %w", err)
		}
		bufferBytes := availableFrames * frameSize
		if renderData == nil {
			if err := stream.render.ReleaseBuffer(uint32(availableFrames), wca.AUDCLNT_BUFFERFLAGS_SILENT); err != nil {
				return fmt.Errorf("release empty WASAPI render buffer: %w", err)
			}
			return fmt.Errorf("WASAPI returned an empty render buffer")
		}
		renderBuffer := unsafe.Slice(renderData, bufferBytes)
		writtenBytes := framesToWrite * frameSize
		copy(renderBuffer[:writtenBytes], data[offsetFrames*frameSize:offsetFrames*frameSize+writtenBytes])
		clear(renderBuffer[writtenBytes:])
		if err := stream.render.ReleaseBuffer(uint32(availableFrames), 0); err != nil {
			return fmt.Errorf("release WASAPI render buffer: %w", err)
		}
		offsetFrames += framesToWrite
		if err := stream.waitForNextBuffer(deadline); err != nil {
			return err
		}
	}

	for {
		var padding uint32
		if err := stream.client.GetCurrentPadding(&padding); err != nil {
			return fmt.Errorf("read WASAPI buffer padding: %w", err)
		}
		if padding == 0 {
			break
		}
		if err := stream.waitForNextBuffer(deadline); err != nil {
			return err
		}
	}

	if err := stream.client.Stop(); err != nil {
		return fmt.Errorf("stop WASAPI stream: %w", err)
	}
	started = false
	return nil
}

func (stream *wasapiStream) waitForNextBuffer(deadline time.Time) error {
	if time.Until(deadline) <= 0 {
		return fmt.Errorf("timed out waiting for WASAPI playback")
	}
	time.Sleep(stream.period / 2)
	return nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
