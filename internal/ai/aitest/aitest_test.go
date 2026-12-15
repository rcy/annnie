package aitest

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"goirc/internal/ai"
)

func TestInstallReturnsInOrder(t *testing.T) {
	boom := errors.New("boom")
	f := Install(t, Reply("one"), Fail(boom), Reply("three"))

	got, err := ai.Complete(context.Background(), ai.Params{UserPrompt: "a"})
	if got != "one" || err != nil {
		t.Errorf("call 1 = %q, %v", got, err)
	}
	_, err = ai.Complete(context.Background(), ai.Params{SystemPrompt: "s", UserPrompt: "b", UseTools: true})
	if !errors.Is(err, boom) {
		t.Errorf("call 2 err = %v, want boom", err)
	}
	got, err = ai.Complete(context.Background(), ai.Params{UserPrompt: "c"})
	if got != "three" || err != nil {
		t.Errorf("call 3 = %q, %v", got, err)
	}

	f.AssertCalls(t, 3)
	calls := f.Calls()
	if calls[0].UserPrompt != "a" || calls[2].UserPrompt != "c" {
		t.Errorf("calls = %+v", calls)
	}
	if c := calls[1]; c.SystemPrompt != "s" || c.UserPrompt != "b" || !c.UseTools {
		t.Errorf("call 2 params = %+v", c)
	}
}

// errorTB records Errorf instead of failing the test.
type errorTB struct {
	testing.TB
	errs []string
}

func (e *errorTB) Helper() {}
func (e *errorTB) Errorf(format string, a ...any) {
	e.errs = append(e.errs, fmt.Sprintf(format, a...))
}

func TestUnexpectedCall(t *testing.T) {
	e := &errorTB{TB: t}
	f := Install(e, Reply("only"))
	_, _ = ai.Complete(context.Background(), ai.Params{})
	if len(e.errs) != 0 {
		t.Fatalf("errors after expected call: %q", e.errs)
	}
	_, err := ai.Complete(context.Background(), ai.Params{UserPrompt: "extra"})
	if !errors.Is(err, ErrUnexpectedCall) {
		t.Errorf("err = %v, want ErrUnexpectedCall", err)
	}
	if len(e.errs) != 1 {
		t.Errorf("errors = %q, want one", e.errs)
	}

	f.AssertCalls(e, 1)
	if len(e.errs) != 2 {
		t.Errorf("AssertCalls with wrong count did not report: %q", e.errs)
	}
}

func TestRestoresComplete(t *testing.T) {
	orig := reflect.ValueOf(ai.Complete).Pointer()
	t.Run("sub", func(t *testing.T) {
		Install(t)
		if reflect.ValueOf(ai.Complete).Pointer() == orig {
			t.Error("ai.Complete not replaced")
		}
	})
	if reflect.ValueOf(ai.Complete).Pointer() != orig {
		t.Error("ai.Complete not restored")
	}
}
