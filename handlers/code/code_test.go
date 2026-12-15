package code

import (
	"errors"
	"strings"
	"testing"

	"goirc/internal/ai"
	"goirc/internal/ai/aitest"
	"goirc/internal/responder/respondertest"
)

const pattern = `^!code (.+)$`

func TestHandle(t *testing.T) {
	f := aitest.Install(t, aitest.Reply("done"))

	r := respondertest.Run(t, Handle, "alice", "#chan", "!code write fib", pattern)
	r.AssertTexts(t, "alice: done")

	f.AssertCalls(t, 1)
	c := f.Calls()[0]
	if c.UserPrompt != "<alice> write fib" || !c.UseTools || len(c.Tools) != len(Tools) || !strings.Contains(c.SystemPrompt, "code assistant") {
		t.Errorf("params = %+v", c)
	}
}

func TestBilling(t *testing.T) {
	aitest.Install(t, aitest.Fail(ai.ErrBilling))

	r := respondertest.New(t, "alice", "#chan", "!code write fib", pattern)
	if err := Handle(r); !errors.Is(err, ai.ErrBilling) {
		t.Errorf("err = %v, want ErrBilling", err)
	}
	r.AssertNothingSent(t)
}
