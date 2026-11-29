package og

import "testing"

func TestYoutubeVideoID(t *testing.T) {
	tests := []struct {
		url  string
		want string
	}{
		{"https://www.youtube.com/watch?v=9tocssf3w80", "9tocssf3w80"},
		{"https://youtube.com/watch?v=9tocssf3w80&t=42s", "9tocssf3w80"},
		{"https://m.youtube.com/watch?v=9tocssf3w80", "9tocssf3w80"},
		{"https://music.youtube.com/watch?v=9tocssf3w80&si=abc", "9tocssf3w80"},
		{"https://youtu.be/9tocssf3w80", "9tocssf3w80"},
		{"https://youtu.be/9tocssf3w80?si=xyz&t=10", "9tocssf3w80"},
		{"https://www.youtube.com/shorts/9tocssf3w80", "9tocssf3w80"},
		{"https://www.youtube.com/live/9tocssf3w80?feature=share", "9tocssf3w80"},
		{"https://www.youtube.com/embed/9tocssf3w80", "9tocssf3w80"},
		{"https://WWW.YouTube.com/watch?v=-jNOevQIboY", "-jNOevQIboY"},

		// Not videos: fall back to the normal page fetch.
		{"https://www.youtube.com/@proftimothysnyder", ""},
		{"https://www.youtube.com/playlist?list=PL1234567890", ""},
		{"https://www.youtube.com/watch?v=short", ""},
		{"https://www.youtube.com/", ""},
		{"https://youtu.be/", ""},
		{"https://example.com/watch?v=9tocssf3w80", ""},
		{"https://notyoutube.com/watch?v=9tocssf3w80", ""},
	}
	for _, tt := range tests {
		if got := youtubeVideoID(tt.url); got != tt.want {
			t.Errorf("youtubeVideoID(%q) = %q, want %q", tt.url, got, tt.want)
		}
	}
}
