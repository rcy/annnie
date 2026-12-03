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
		{"swift", "gy--g", "\x0300,03S\x03\x0301,08W\x03\x0301,14I\x03\x0301,14F\x03\x0300,03T\x03"},
		{"brief", "-gggg", "\x0301,14B\x03\x0300,03R\x03\x0300,03I\x03\x0300,03E\x03\x0300,03F\x03"},
	} {
		if got := Render(tc.guess, tc.score); got != tc.want {
			t.Errorf("Render(%q, %q) = %q, want %q", tc.guess, tc.score, got, tc.want)
		}
	}
}

func TestKeyboard(t *testing.T) {
	g, y, x := "\x0300,03", "\x0301,08", "\x0301,14"
	keys := map[byte]byte{}

	// answer "grief": f and e yellow, a b l gray
	UpdateKeys(keys, "fable", Score("fable", "grief"))
	want := x + "a\x03" + x + "b\x03" + "cd" + y + "e\x03" + y + "f\x03" + "ghijk" + x + "l\x03" + "mnopqrstuvwxyz"
	if got := Keyboard(keys); got != want {
		t.Errorf("after fable: Keyboard = %q, want %q", got, want)
	}

	// r i e f green (e and f upgrade from yellow)
	UpdateKeys(keys, "brief", Score("brief", "grief"))
	// r yellow here must not downgrade the green r; v t gray
	UpdateKeys(keys, "rivet", Score("rivet", "grief"))
	want = x + "a\x03" + x + "b\x03" + "cd" + g + "e\x03" + g + "f\x03" + "gh" + g + "i\x03" + "jk" + x + "l\x03" + "mnopq" + g + "r\x03" + "s" + x + "t\x03" + "u" + x + "v\x03" + "wxyz"
	if got := Keyboard(keys); got != want {
		t.Errorf("after brief, rivet: Keyboard = %q, want %q", got, want)
	}
}
