package handlers

import (
	"testing"
	"time"

	"goirc/internal/responder/respondertest"
)

func TestNice(t *testing.T) {
	old := niceDelay
	niceDelay = 0
	t.Cleanup(func() { niceDelay = old })

	r := respondertest.Run(t, Nice, "bob", "#chan", "69", `\b69[^0-9]*\b`)
	got := r.WaitForSent(t, 1, time.Second)
	if len(got) != 1 || got[0] != (respondertest.Message{Target: "#chan", Text: "bob: nice"}) {
		t.Errorf("sent %q, want one 'bob: nice' to #chan", got)
	}
}
