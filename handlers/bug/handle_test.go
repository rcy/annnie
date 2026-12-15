package bug

import (
	"testing"

	"goirc/internal/responder/respondertest"
)

func TestHandle(t *testing.T) {
	const prefix = "bob: https://github.com/rcy/annnie/issues/new?labels=bug&title="
	for _, tc := range []struct{ msg, pattern, want string }{
		{"!bug crash on start", `^!bug (.+)$`, prefix + "crash+on+start"},
		{"!bug", `^!bug$`, prefix},
		{"!bug this & that", `^!bug (.+)$`, prefix + "this+%26+that"},
	} {
		t.Run(tc.msg, func(t *testing.T) {
			r := respondertest.Run(t, Handle, "bob", "#chan", tc.msg, tc.pattern)
			r.AssertTexts(t, tc.want)
		})
	}
}
