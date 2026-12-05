package wordle

import (
	"context"
	"fmt"
	"testing"
)

type fakeResp struct {
	match string
	out   []string
}

func (f *fakeResp) Context() context.Context { return context.Background() }
func (f *fakeResp) Privmsgf(_ string, format string, a ...interface{}) {
	f.out = append(f.out, fmt.Sprintf(format, a...))
}
func (f *fakeResp) Target() string       { return "#test" }
func (f *fakeResp) Nick() string         { return "nick" }
func (f *fakeResp) Match(n int) string   { return f.match }
func (f *fakeResp) Matches() []string    { return []string{"", f.match} }
func (f *fakeResp) Msg() string          { return f.match }

func TestKeyboardResetsBetweenGames(t *testing.T) {
	defer delete(games, "#test")
	play := func(answer, guess string) string {
		_ = Start(&fakeResp{})
		games["#test"].answer = answer
		r := &fakeResp{match: guess}
		_ = Guess(r)
		return r.out[0]
	}
	play("crane", "crane") // wins, game deleted
	out := play("moist", "fable")
	t.Logf("%q", out)
	if games["#test"].keys.marks['c'] != 0 {
		t.Errorf("c carried over from previous game")
	}
}
