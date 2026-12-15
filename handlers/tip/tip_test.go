package tip

import (
	"testing"

	"goirc/internal/responder/respondertest"
)

func TestHandle(t *testing.T) {
	r := respondertest.Run(t, Handle, "bob", "#chan", "tip", `^tip$`)
	r.AssertTexts(t, "bob: https://rcy.sh/tip")
}
