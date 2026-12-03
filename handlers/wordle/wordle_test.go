package wordle

import "testing"

func TestScore(t *testing.T) {
	for _, tc := range []struct{ guess, answer, want string }{
		{"crane", "crane", "🟩🟩🟩🟩🟩"},
		{"crane", "moist", "⬛⬛⬛⬛⬛"},
		{"nacre", "crane", "🟨🟨🟨🟨🟩"},
		// only one E in answer: the green E takes it, the other is gray
		{"geese", "those", "⬛⬛⬛🟩🟩"},
		// two Ls guessed, one L in answer, not in position: first gets yellow
		{"llama", "lapse", "🟩⬛🟨⬛⬛"},
		{"allot", "llama", "🟨🟩🟨⬛⬛"},
	} {
		if got := Score(tc.guess, tc.answer); got != tc.want {
			t.Errorf("Score(%q, %q) = %s, want %s", tc.guess, tc.answer, got, tc.want)
		}
	}
}
