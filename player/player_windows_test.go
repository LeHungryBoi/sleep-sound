//go:build windows

package player

import "testing"

func TestMediaTypeForAudio(t *testing.T) {
	tests := []struct {
		name      string
		want      string
		wantError bool
	}{
		{name: "sound.wav", want: "waveaudio"},
		{name: "sound.MP3", want: "mpegvideo"},
		{name: "sound.ogg", wantError: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := mediaTypeForAudio(test.name)
			if (err != nil) != test.wantError {
				t.Fatalf("mediaTypeForAudio(%q) error = %v, wantError %v", test.name, err, test.wantError)
			}
			if got != test.want {
				t.Errorf("mediaTypeForAudio(%q) = %q, want %q", test.name, got, test.want)
			}
		})
	}
}
