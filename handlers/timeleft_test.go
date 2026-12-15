package handlers

import (
	"testing"
	"time"

	"goirc/internal/responder/respondertest"
)

func TestTimeLeft(t *testing.T) {
	setClock(t, time.Unix(2<<30, 0).Add(-24*time.Hour))

	r := respondertest.Run(t, TimeLeft, "bob", "#chan", "!left", `^!left`)
	r.AssertTexts(t, "0 years / 0 months / 0 weeks / 1 days / 24 hours / 1,440 minutes / 86,400 seconds\n")
}
