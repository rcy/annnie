package lua

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"goirc/handlers/gitx"
	"goirc/internal/responder/respondertest"
)

// Patterns as registered in handlers.go.
const (
	luaPattern      = `^!lua (.+)$`
	dispatchPattern = `^!([a-zA-Z0-9_]+)(?:[ \t]+(.*))?$`
)

// These tests mutate package globals (gitx.GitRepo, state,
// registeredCommands), so they must not run in parallel.

// resetGlobals closes and clears the Lua state and command registry.
// The caller must not hold mu.
func resetGlobals() {
	mu.Lock()
	defer mu.Unlock()
	if state != nil {
		state.Close()
	}
	state = nil
	registeredCommands = map[string]*luaCommand{}
}

// withRepo points gitx.GitRepo at a fresh temp dir and resets the Lua
// globals, so the next Eval/Invoke loads script.lua from that dir. If
// writeScript is true, script is written to dir/script.lua. Everything is
// restored on cleanup. It returns the dir.
func withRepo(t *testing.T, script string, writeScript bool) string {
	t.Helper()
	dir := t.TempDir()
	if writeScript {
		writeScriptFile(t, dir, script)
	}

	oldRepo := gitx.GitRepo
	gitx.GitRepo = dir
	resetGlobals()

	t.Cleanup(func() {
		resetGlobals()
		gitx.GitRepo = oldRepo
	})
	return dir
}

func withScript(t *testing.T, script string) string {
	t.Helper()
	return withRepo(t, script, true)
}

func withNoScript(t *testing.T) string {
	t.Helper()
	return withRepo(t, "", false)
}

func writeScriptFile(t *testing.T, dir, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "script.lua"), []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runLua(t *testing.T, msg string) *respondertest.Responder {
	t.Helper()
	return respondertest.Run(t, Handle, "nick", "#chan", msg, luaPattern)
}

func runDispatch(t *testing.T, msg string) *respondertest.Responder {
	t.Helper()
	return respondertest.Run(t, Dispatch, "nick", "#chan", msg, dispatchPattern)
}

func TestHandleExpression(t *testing.T) {
	withScript(t, "")

	r := runLua(t, "!lua 1 + 2")
	r.AssertSent(t, respondertest.Message{Target: "#chan", Text: "3"})

	runLua(t, `!lua 1, "a"`).AssertTexts(t, "1\ta")
}

func TestHandlePrint(t *testing.T) {
	withScript(t, "")

	runLua(t, `!lua print("hi")`).AssertTexts(t, "hi")
	// A statement can't be returned, so it falls back to DoString and
	// produces no output.
	runLua(t, "!lua x = 1").AssertTexts(t, "nil")
	runLua(t, "!lua x").AssertTexts(t, "1")
}

func TestHandleTruncatesLines(t *testing.T) {
	withScript(t, "")

	runLua(t, `!lua print("a\nb\nc")`).AssertTexts(t, "a [2 more lines...]")
}

func TestHandleTruncatesLongLine(t *testing.T) {
	withScript(t, "")

	runLua(t, `!lua string.rep("x", 500)`).
		AssertTexts(t, strings.Repeat("x", 420)+" [80 more chars]")

	runLua(t, `!lua string.rep("x", 430) .. "\nmore"`).
		AssertTexts(t, strings.Repeat("x", 420)+" [10 more chars] [1 more lines...]")
}

func TestHandleEvalError(t *testing.T) {
	withScript(t, "")

	tests := []struct {
		name, msg, want string
	}{
		{"runtime", `!lua error("boom")`, "boom"},
		{"syntax", `!lua )(`, "lua error2"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := respondertest.New(t, "nick", "#chan", tt.msg, luaPattern)
			err := Handle(r)
			if err == nil {
				t.Fatal("expected error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not contain %q", err, tt.want)
			}
			r.AssertNothingSent(t)
		})
	}
}

func TestHandleReset(t *testing.T) {
	dir := withScript(t, `
		greeting = "from script"
		register_command("hello", function() return "hi" end)
	`)

	runLua(t, "!lua mine = 42")
	runLua(t, "!lua mine").AssertTexts(t, "42")
	runDispatch(t, "!hello").AssertTexts(t, "hi")

	runLua(t, "!lua reset").AssertSent(t, respondertest.Message{Target: "#chan", Text: "lua state reset"})

	runLua(t, "!lua mine").AssertTexts(t, "nil")
	runLua(t, "!lua greeting").AssertTexts(t, "from script")
	runDispatch(t, "!hello").AssertTexts(t, "hi")

	// Reset reloads from disk: a rewritten script replaces the old one.
	writeScriptFile(t, dir, `
		greeting = "updated"
		register_command("bye", function() return "later" end)
	`)
	runLua(t, "!lua reset").AssertTexts(t, "lua state reset")
	runLua(t, "!lua greeting").AssertTexts(t, "updated")
	runDispatch(t, "!hello").AssertNothingSent(t)
	runDispatch(t, "!bye").AssertTexts(t, "later")
}

func TestHandleResetMissingScript(t *testing.T) {
	withNoScript(t)

	r := respondertest.New(t, "nick", "#chan", "!lua reset", luaPattern)
	err := Handle(r)
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{"Reset", "script.lua"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
	r.AssertNothingSent(t)

	mu.Lock()
	nilState := state == nil
	mu.Unlock()
	if !nilState {
		t.Error("state should stay nil after a failed reset")
	}

	r = respondertest.New(t, "nick", "#chan", "!lua 1", luaPattern)
	if err := Handle(r); err == nil {
		t.Error("expected later eval to fail without script.lua")
	}
	r.AssertNothingSent(t)
}

const dispatchScript = `
	register_command("echo", function(a) return "got:" .. a end, "echo")
	register_command("noargs", function(a) print("empty=" .. tostring(a == "")) end)
	register_command("boom", function() error("kaboom") end)
`

func TestDispatchWithArgs(t *testing.T) {
	withScript(t, dispatchScript)

	runDispatch(t, "!echo hello world").
		AssertSent(t, respondertest.Message{Target: "#chan", Text: "got:hello world"})
}

func TestDispatchNoArgs(t *testing.T) {
	withScript(t, dispatchScript)

	runDispatch(t, "!noargs").AssertTexts(t, "empty=true")
}

func TestDispatchUnknown(t *testing.T) {
	withScript(t, dispatchScript)

	runDispatch(t, "!nosuch foo").AssertNothingSent(t)
}

func TestDispatchRuntimeError(t *testing.T) {
	withScript(t, dispatchScript)

	r := respondertest.New(t, "nick", "#chan", "!boom", dispatchPattern)
	err := Dispatch(r)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "kaboom") {
		t.Errorf("error %q does not contain %q", err, "kaboom")
	}
	r.AssertNothingSent(t)
}
