package handlers

import (
	"os"
	"path/filepath"
	"testing"

	"goirc/internal/responder/respondertest"
)

const pomPattern = `^!pom`

// fakePom points pomCommand at a shell script with the given body until the
// test ends.
func fakePom(t *testing.T, body string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pom")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	old := pomCommand
	pomCommand = path
	t.Cleanup(func() { pomCommand = old })
}

func TestPOMNice(t *testing.T) {
	fakePom(t, `echo "The Moon is Waxing Gibbous (69% of Full)"`)

	r := respondertest.Run(t, POM, "rcy", "#test", "!pom", pomPattern)
	r.AssertTexts(t, "The Moon is Waxing Gibbous (69% of Full) (nice)")
}

func TestPOMPlain(t *testing.T) {
	fakePom(t, `echo "  The Moon is Full  "`)

	r := respondertest.Run(t, POM, "rcy", "#test", "!pom", pomPattern)
	r.AssertTexts(t, "The Moon is Full")
}

func TestPOMCommandFails(t *testing.T) {
	fakePom(t, `exit 1`)

	r := respondertest.New(t, "rcy", "#test", "!pom", pomPattern)
	if err := POM(r); err == nil {
		t.Error("POM returned nil error, want the command's exit error")
	}
	r.AssertNothingSent(t)
}
