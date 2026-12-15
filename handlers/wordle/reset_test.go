package wordle

import "testing"

func TestKeyboardResetsBetweenGames(t *testing.T) {
	requireWord(t, "crane")
	requireWord(t, "fable")
	target := newTarget(t)
	play := func(answer, g string) string {
		start(t, target, "!wordle")
		mu.Lock()
		games[target].answer = answer
		mu.Unlock()
		return guess(t, target, g).Texts()[0]
	}
	play("crane", "crane") // wins, game deleted
	out := play("moist", "fable")
	t.Logf("%q", out)
	if games[target].keys.marks['c'] != 0 {
		t.Errorf("c carried over from previous game")
	}
}
