package music

import (
	"testing"

	"github.com/disgoorg/disgolink/v3/lavalink"
)

func TestIdentifierFor(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"never gonna give you up", "ytsearch:never gonna give you up"},
		{"https://www.youtube.com/watch?v=dQw4w9WgXcQ", "https://www.youtube.com/watch?v=dQw4w9WgXcQ"},
		{"https://youtu.be/dQw4w9WgXcQ", "https://youtu.be/dQw4w9WgXcQ"},
		{"https://soundcloud.com/a/b", "https://soundcloud.com/a/b"},
		{"ytsearch:lagu", "ytsearch:lagu"},
		{"scsearch:lagu", "scsearch:lagu"},
		{"https://contoh.com/lagu", "ytsearch:https://contoh.com/lagu"},
	}

	for _, tt := range tests {
		if got := identifierFor(tt.input); got != tt.want {
			t.Errorf("identifierFor(%q) = %q; mau %q", tt.input, got, tt.want)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		in   lavalink.Duration
		want string
	}{
		{0, "0:00"},
		{65 * lavalink.Second, "1:05"},
		{3661 * lavalink.Second, "1:01:01"},
		{-5 * lavalink.Second, "0:00"},
	}

	for _, tt := range tests {
		if got := formatDuration(tt.in); got != tt.want {
			t.Errorf("formatDuration(%d) = %q; mau %q", tt.in, got, tt.want)
		}
	}
}

func TestTruncateMessage(t *testing.T) {
	if got := truncateMessage("pendek"); got != "pendek" {
		t.Fatalf("pesan pendek berubah: %q", got)
	}
	long := make([]rune, 2500)
	for i := range long {
		long[i] = 'a'
	}
	got := []rune(truncateMessage(string(long)))
	if len(got) != 1900 {
		t.Fatalf("panjang pesan = %d; mau 1900", len(got))
	}
}
