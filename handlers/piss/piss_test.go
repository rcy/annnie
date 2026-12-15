package piss

import (
	"errors"
	"strings"
	"testing"

	"goirc/internal/responder/respondertest"
)

const pattern = `^!piss$`

// stubTankLevel replaces getTankLevel until the test ends.
func stubTankLevel(t *testing.T, level float64, err error) {
	t.Helper()
	old := getTankLevel
	getTankLevel = func() (float64, error) { return level, err }
	t.Cleanup(func() { getTankLevel = old })
}

func TestHandle(t *testing.T) {
	stubTankLevel(t, 42.4, nil)

	r := respondertest.Run(t, Handle, "rcy", "#test", "!piss", pattern)
	r.AssertTexts(t, "rcy: the iss urine tank level is at 42%")
}

func TestHandleError(t *testing.T) {
	errTelemetry := errors.New("telemetry down")
	stubTankLevel(t, 0, errTelemetry)

	r := respondertest.New(t, "rcy", "#test", "!piss", pattern)
	err := Handle(r)
	if !errors.Is(err, errTelemetry) {
		t.Errorf("Handle error = %v, want it to wrap %v", err, errTelemetry)
	}
	if err != nil && !strings.Contains(err.Error(), "couldn't get piss tank level") {
		t.Errorf("Handle error = %q, want it to say couldn't get piss tank level", err)
	}
	r.AssertNothingSent(t)
}
