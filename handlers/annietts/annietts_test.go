package annietts

import (
	"errors"
	"testing"

	"goirc/internal/ai"
	"goirc/internal/ai/aitest"
	"goirc/internal/responder"
	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

const pattern = `^Annnie:?(.+)$`

type spoken struct {
	text   string
	params responder.Responder
}

// fakeSpeak replaces speak with a recorder that returns err.
func fakeSpeak(t *testing.T, err error) *[]spoken {
	t.Helper()
	var got []spoken
	old := speak
	speak = func(text string, params responder.Responder) error {
		got = append(got, spoken{text, params})
		return err
	}
	t.Cleanup(func() { speak = old })
	return &got
}

func TestHandle(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes", "configs")
	f := aitest.Install(t, aitest.Reply("pleasantry"), aitest.Reply("meh"))
	speakErr := errors.New("speak failed")
	got := fakeSpeak(t, speakErr)

	r := respondertest.New(t, "alice", "#chan", "Annnie: hello", pattern)
	if err := Handle(r); !errors.Is(err, speakErr) {
		t.Errorf("err = %v, want speak's error", err)
	}
	f.AssertCalls(t, 2)
	if len(*got) != 1 || (*got)[0].text != "meh" || (*got)[0].params != r {
		t.Errorf("spoken = %+v", *got)
	}
	r.AssertNothingSent(t)
}

func TestBilling(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes", "configs")
	aitest.Install(t, aitest.Fail(ai.ErrBilling))
	got := fakeSpeak(t, nil)

	r := respondertest.New(t, "alice", "#chan", "Annnie: hello", pattern)
	if err := Handle(r); !errors.Is(err, ai.ErrBilling) {
		t.Errorf("err = %v, want ErrBilling", err)
	}
	if len(*got) != 0 {
		t.Errorf("speak called: %+v", *got)
	}
}
