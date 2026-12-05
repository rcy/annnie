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
		// other lengths
		{"a", "a", "g"},
		{"b", "a", "-"},
		{"cat", "act", "yyg"},
		{"abbreviate", "abbreviate", "gggggggggg"},
	} {
		if got := Score(tc.guess, tc.answer); got != tc.want {
			t.Errorf("Score(%q, %q) = %s, want %s", tc.guess, tc.answer, got, tc.want)
		}
	}
}

func TestWordLists(t *testing.T) {
	for n := minLength; n <= maxLength; n++ {
		for _, w := range words[n] {
			if len(w) != n {
				t.Fatalf("words[%d] contains %q", n, w)
			}
		}
	}
	for n := minLength; n <= maxLength; n++ {
		if len(words[n]) == 0 {
			t.Errorf("no %d letter words", n)
		}
	}
	if len(words[maxLength+1]) != 0 {
		t.Errorf("words longer than %d letters were loaded", maxLength)
	}
}

func TestRender(t *testing.T) {
	for _, tc := range []struct{ guess, score, want string }{
		{"swift", "gy--g", "\x0300,03S\x03\x0301,08W\x03IF\x0300,03T\x03"},
		{"brief", "-gggg", "B\x0300,03R\x03\x0300,03I\x03\x0300,03E\x03\x0300,03F\x03"},
	} {
		if got := Render(tc.guess, tc.score); got != tc.want {
			t.Errorf("Render(%q, %q) = %q, want %q", tc.guess, tc.score, got, tc.want)
		}
	}
}

func TestKeyboardGuessOrder(t *testing.T) {
	keys := NewKeys()
	// answer "zzzzz" so every letter is gray and uncolored
	UpdateKeys(keys, "canoe", Score("canoe", "zzzzz"))
	if got, want := Keyboard(keys), "bdfghijklmpqrstuvwxyz | canoe"; got != want {
		t.Errorf("after canoe: Keyboard = %q, want %q", got, want)
	}
	UpdateKeys(keys, "cajol", Score("cajol", "zzzzz"))
	if got, want := Keyboard(keys), "bdfghikmpqrstuvwxyz | canoejl"; got != want {
		t.Errorf("after cajol: Keyboard = %q, want %q", got, want)
	}
}

func TestKeyboard(t *testing.T) {
	g, y := "\x0300,03", "\x0301,08"
	keys := NewKeys()

	if got, want := Keyboard(keys), "abcdefghijklmnopqrstuvwxyz | "; got != want {
		t.Errorf("new game: Keyboard = %q, want %q", got, want)
	}

	// answer "grief": f and e yellow, a b l gray
	UpdateKeys(keys, "fable", Score("fable", "grief"))
	want := "cdghijkmnopqrstuvwxyz | " + y + "f\x03" + "abl" + y + "e\x03"
	if got := Keyboard(keys); got != want {
		t.Errorf("after fable: Keyboard = %q, want %q", got, want)
	}

	// r i e f green (e and f upgrade from yellow)
	UpdateKeys(keys, "brief", Score("brief", "grief"))
	// r yellow here must not downgrade the green r; v t gray
	UpdateKeys(keys, "rivet", Score("rivet", "grief"))
	// guess order: fable, then r i from brief, then v t from rivet
	want = "cdghjkmnopqsuwxyz | " + g + "f\x03" + "abl" + g + "e\x03" + g + "r\x03" + g + "i\x03" + "vt"
	if got := Keyboard(keys); got != want {
		t.Errorf("after brief, rivet: Keyboard = %q, want %q", got, want)
	}
}
