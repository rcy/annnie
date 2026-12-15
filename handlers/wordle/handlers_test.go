package wordle

import (
	"slices"
	"strings"
	"testing"

	"goirc/internal/responder/respondertest"
)

const (
	startPattern = `^!wordle(?:\s+(\S+))?\s*$`
	guessPattern = `^\s*([A-Za-z]+)\s*$`
)

// newTarget returns a target unique to t and removes its game afterwards.
func newTarget(t *testing.T) string {
	t.Helper()
	target := "#" + strings.ReplaceAll(t.Name(), "/", "_")
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		delete(games, target)
	})
	return target
}

// stubAnswer makes Start pick answer, skipping the test if it is not a
// dictionary word.
func stubAnswer(t *testing.T, answer string) {
	t.Helper()
	i := slices.Index(words[len(answer)], answer)
	if i < 0 {
		t.Skipf("%q not in %s", answer, dictPath)
	}
	old := randIntN
	randIntN = func(int) int { return i }
	t.Cleanup(func() { randIntN = old })
}

func requireWord(t *testing.T, w string) {
	t.Helper()
	if !validSet[len(w)][w] {
		t.Skipf("%q not in %s", w, dictPath)
	}
}

func start(t *testing.T, target, msg string) *respondertest.Responder {
	t.Helper()
	return respondertest.Run(t, Start, "bob", target, msg, startPattern)
}

func guess(t *testing.T, target, msg string) *respondertest.Responder {
	t.Helper()
	return respondertest.Run(t, Guess, "bob", target, msg, guessPattern)
}

func TestStart(t *testing.T) {
	stubAnswer(t, "crane")
	target := newTarget(t)
	other := target + "-other"

	start(t, target, "!wordle").AssertTexts(t, "wordle started! guess a 5 letter word")
	if !Active(target) {
		t.Error("Active(target) = false after start")
	}
	if Active(other) {
		t.Error("Active(other) = true, want false")
	}
	if got := games[target].answer; got != "crane" {
		t.Errorf("answer = %q, want crane", got)
	}

	start(t, target, "!wordle").AssertTexts(t, "wordle already running (0 guesses so far), guess a 5 letter word!")
}

func TestStartLength(t *testing.T) {
	target := newTarget(t)
	r := start(t, target, "!wordle 6")
	r.AssertTexts(t, "wordle started! guess a 6 letter word")
	if got := len(games[target].answer); got != 6 {
		t.Errorf("answer length = %d, want 6", got)
	}
}

func TestStartBadLength(t *testing.T) {
	for _, msg := range []string{"!wordle 11", "!wordle abc", "!wordle -1"} {
		t.Run(msg, func(t *testing.T) {
			target := newTarget(t)
			start(t, target, msg).AssertTexts(t, "word length must be between 1 and 10")
			if Active(target) {
				t.Error("game started on bad length")
			}
		})
	}
}

func TestQuit(t *testing.T) {
	stubAnswer(t, "crane")
	target := newTarget(t)

	start(t, target, "!wordle 0").AssertTexts(t, "no wordle running")

	start(t, target, "!wordle")
	start(t, target, "!wordle 0").AssertTexts(t, "wordle quit after 0 guesses, the word was CRANE")
	if Active(target) {
		t.Error("Active = true after quit")
	}
}

func TestGuessSilent(t *testing.T) {
	stubAnswer(t, "crane")
	requireWord(t, "moist")
	target := newTarget(t)

	// no game running
	guess(t, target, "moist").AssertNothingSent(t)

	start(t, target, "!wordle")
	// wrong length
	guess(t, target, "cranes").AssertNothingSent(t)
	// not in the dictionary
	guess(t, target, "xqzvk").AssertNothingSent(t)

	if got := games[target].guesses; got != 0 {
		t.Errorf("guesses = %d, want 0", got)
	}
}

func TestGuess(t *testing.T) {
	stubAnswer(t, "crane")
	requireWord(t, "moist")
	target := newTarget(t)
	start(t, target, "!wordle")

	keys := NewKeys()
	line := func(g string) string {
		score := Score(g, "crane")
		UpdateKeys(keys, g, score)
		return Render(g, score) + " (" + Keyboard(keys) + ")"
	}

	guess(t, target, "moist").AssertTexts(t, line("moist"))
	if !Active(target) {
		t.Fatal("game ended after a wrong guess")
	}

	guess(t, target, "  CRANE ").AssertTexts(t,
		line("crane"),
		"bob wins! the word was CRANE (2 guesses)",
	)
	if Active(target) {
		t.Error("Active = true after a win")
	}
}
