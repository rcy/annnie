package wordle

import "testing"

func TestScore(t *testing.T) {
	for _, tc := range []struct{ guess, answer, want string }{
		{"crane", "crane", "ggggg"},
		{"crane", "moist", "-----"},
		{"nacre", "crane", "yyyyg"},
		// only one E in answer: the green E takes it, the other is gray
		{"geese", "those", "---gg"},
		// two Ls guessed, one L in answer, not in position: first gets yellow
		{"llama", "lapse", "g-y--"},
		{"allot", "llama", "ygy--"},
	} {
		if got := Score(tc.guess, tc.answer); got != tc.want {
			t.Errorf("Score(%q, %q) = %s, want %s", tc.guess, tc.answer, got, tc.want)
		}
	}
}

func TestRender(t *testing.T) {
	for _, tc := range []struct{ guess, score, want string }{
		{"swift", "gy--g", "\x0300,03S\x03\x0301,08W\x03\x0300,14I\x03\x0300,14F\x03\x0300,03T\x03"},
		{"brief", "-gggg", "\x0300,14B\x03\x0300,03R\x03\x0300,03I\x03\x0300,03E\x03\x0300,03F\x03"},
	} {
		if got := Render(tc.guess, tc.score); got != tc.want {
			t.Errorf("Render(%q, %q) = %q, want %q", tc.guess, tc.score, got, tc.want)
		}
	}
}
