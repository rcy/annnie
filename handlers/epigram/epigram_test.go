package epigram

import (
	"slices"
	"testing"

	"goirc/internal/responder/respondertest"
)

func TestHandle(t *testing.T) {
	r := respondertest.Run(t, Handle, "bob", "#chan", "!epi", `^!epi`)
	sent := r.Sent()
	if len(sent) != 1 {
		t.Fatalf("sent %q, want one message", sent)
	}
	if sent[0].Target != "#chan" {
		t.Errorf("target = %q, want #chan", sent[0].Target)
	}
	if !slices.Contains(epigrams, sent[0].Text) {
		t.Errorf("%q is not an epigram", sent[0].Text)
	}
}
