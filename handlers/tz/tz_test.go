package tz

import (
	"testing"

	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

func TestHandleUnknown(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "nick_timezones")
	t.Setenv("ROOT_URL", "https://example.test")

	r := respondertest.Run(t, Handle, "bob", "#chan", "tz", `^tz`)
	r.AssertTexts(t, "bob: I don't know your timezone. Visit https://example.test to set it")
}

func TestHandleKnown(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "nick_timezones")
	t.Setenv("ROOT_URL", "https://example.test")
	if _, err := db.DB.Exec(`insert into nick_timezones(nick, tz) values('bob', 'Europe/Berlin')`); err != nil {
		t.Fatal(err)
	}

	r := respondertest.Run(t, Handle, "bob", "#chan", "tz", `^tz`)
	r.AssertTexts(t, "bob: your timezone is Europe/Berlin")
}
