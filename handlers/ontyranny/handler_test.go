package ontyranny

import (
	"fmt"
	"testing"

	"goirc/internal/responder/respondertest"
)

func TestHandle(t *testing.T) {
	r := respondertest.Run(t, Handle, "rcy", "#test", "!ontyranny", `^!ontyranny`)

	texts := r.Texts()
	if len(texts) != 1 {
		t.Fatalf("sent %q, want exactly one message", texts)
	}
	for _, l := range lessons {
		if texts[0] == fmt.Sprintf("Lesson %d: %s %s", l.Number, l.Text, l.Youtube) {
			return
		}
	}
	t.Errorf("message %q is not one of the lessons", texts[0])
}
