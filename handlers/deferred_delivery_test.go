package handlers

import (
	"testing"

	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

const deferredPattern = `^([^\s:]{3,}): (.+)$`

type laterRow struct {
	Nick    string
	Target  string
	Message string
	Sent    bool
}

func laters(t *testing.T) []laterRow {
	t.Helper()
	var rows []laterRow
	if err := db.DB.Select(&rows, `select nick, target, message, sent from laters`); err != nil {
		t.Fatal(err)
	}
	return rows
}

func resetDeferred(t *testing.T) {
	t.Helper()
	respondertest.ResetTables(t, db.DB, "channel_nicks", "laters")
	seedChannelNick(t, "#chan", "alice", false, "2026-01-01 00:00:00")
	seedChannelNick(t, "#chan", "carol", true, "2026-01-01 00:00:00")
	seedChannelNick(t, "#chan", "annie", false, "2026-01-01 00:00:00")
}

func TestDeferredDeliveryPrivately(t *testing.T) {
	resetDeferred(t)
	r := respondertest.Run(t, DeferredDelivery, "bob", "bob", "ali: hi", deferredPattern)
	r.AssertTexts(t, "not your personal secretary")
	if got := laters(t); len(got) != 0 {
		t.Errorf("laters = %+v, want none", got)
	}
}

func TestDeferredDeliveryToPresentNick(t *testing.T) {
	resetDeferred(t)
	r := respondertest.Run(t, DeferredDelivery, "bob", "#chan", "car: hi", deferredPattern)
	r.AssertNothingSent(t)
	if got := laters(t); len(got) != 0 {
		t.Errorf("laters = %+v, want none", got)
	}
}

func TestDeferredDeliveryToAnnie(t *testing.T) {
	resetDeferred(t)
	r := respondertest.Run(t, DeferredDelivery, "bob", "#chan", "annie: hi", deferredPattern)
	r.AssertNothingSent(t)
	if got := laters(t); len(got) != 0 {
		t.Errorf("laters = %+v, want none", got)
	}
}

func TestDeferredDeliveryToAbsentNick(t *testing.T) {
	resetDeferred(t)
	r := respondertest.Run(t, DeferredDelivery, "bob", "#chan", "ali: see you", deferredPattern)
	r.AssertTexts(t, "bob: will send to ali* later")
	got := laters(t)
	want := laterRow{Nick: "bob", Target: "ali", Message: "see you", Sent: false}
	if len(got) != 1 || got[0] != want {
		t.Errorf("laters = %+v, want [%+v]", got, want)
	}
}

func TestDeferredDeliveryToUnknownNick(t *testing.T) {
	resetDeferred(t)
	r := respondertest.Run(t, DeferredDelivery, "bob", "#chan", "zed: hi", deferredPattern)
	r.AssertNothingSent(t)
	if got := laters(t); len(got) != 0 {
		t.Errorf("laters = %+v, want none", got)
	}
}
