package main

import (
	"testing"

	"goirc/handlers/lua"
	"goirc/handlers/wordle"
	"goirc/internal/responder/respondertest"
)

const helpURL = "bob: https://github.com/rcy/annnie/blob/main/handlers.go"

func TestWriteHelp(t *testing.T) {
	r := respondertest.New(t, "bob", "#chan", "!help", `^!help`)
	if err := writeHelp(r, []lua.Command{{Name: "a", Desc: "does a"}, {Name: "b"}}); err != nil {
		t.Fatal(err)
	}
	r.AssertTexts(t, helpURL, "!a — does a", "!b")
}

func TestHelp(t *testing.T) {
	// The rest depends on the lua commands loaded from LUA_GIT_REPO.
	r := respondertest.Run(t, help, "bob", "#chan", "!help", `^!help`)
	sent := r.Sent()
	if len(sent) == 0 || sent[0] != (respondertest.Message{Target: "#chan", Text: helpURL}) {
		t.Errorf("sent %q, want %q first", sent, helpURL)
	}
}

func TestLoneWord(t *testing.T) {
	const pattern = `^\s*([A-Za-z]+)\s*$`
	const target = "#lonewordtest"

	// no game, no "night": nothing
	respondertest.Run(t, loneWord, "bob", target, "crane", pattern).AssertNothingSent(t)

	start := respondertest.Run(t, wordle.Start, "bob", target, "!wordle", `^!wordle(?:\s+(\S+))?\s*$`)
	if !wordle.Active(target) {
		t.Skipf("no wordle game started: %q", start.Texts())
	}
	t.Cleanup(func() {
		respondertest.Run(t, wordle.Start, "bob", target, "!wordle 0", `^!wordle(?:\s+(\S+))?\s*$`)
	})

	// a dictionary word of the wrong length is ignored
	respondertest.Run(t, loneWord, "bob", target, "cranes", pattern).AssertNothingSent(t)

	// a 5 letter dictionary word is a guess; it might be the answer, which
	// also sends the win line
	r := respondertest.Run(t, loneWord, "bob", target, "crane", pattern)
	if n := len(r.Sent()); n != 1 && n != 2 {
		t.Errorf("sent %q, want a guess", r.Texts())
	}
}
