package ddate

import (
	"testing"
	"time"

	"goirc/internal/responder/respondertest"
	db "goirc/model"

	"github.com/rcy/disco"
)

// fixed is a time when Vancouver and Tokyo are on different days.
var fixed = time.Date(2026, 1, 2, 3, 0, 0, 0, time.UTC)

func setup(t *testing.T) {
	t.Helper()
	respondertest.ResetTables(t, db.DB, "nick_timezones")
	old := clock
	clock = func() time.Time { return fixed }
	t.Cleanup(func() { clock = old })
}

func discordian(t *testing.T, zone string) string {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	return disco.FromTime(fixed.In(loc)).Format(true)
}

func TestHandleDefaultTimezone(t *testing.T) {
	setup(t)
	r := respondertest.Run(t, Handle, "bob", "#chan", "date", `^date$`)
	r.AssertTexts(t, discordian(t, "America/Vancouver"))
}

func TestHandleNickTimezone(t *testing.T) {
	setup(t)
	if _, err := db.DB.Exec(`insert into nick_timezones(nick, tz) values('bob', 'Asia/Tokyo')`); err != nil {
		t.Fatal(err)
	}
	tokyo := discordian(t, "Asia/Tokyo")
	if tokyo == discordian(t, "America/Vancouver") {
		t.Fatal("test needs a time when Tokyo and Vancouver differ")
	}

	r := respondertest.Run(t, Handle, "bob", "#chan", "date", `^date$`)
	r.AssertTexts(t, tokyo)
}

func TestHandleBadTimezone(t *testing.T) {
	setup(t)
	if _, err := db.DB.Exec(`insert into nick_timezones(nick, tz) values('bob', 'Not/AZone')`); err != nil {
		t.Fatal(err)
	}
	r := respondertest.New(t, "bob", "#chan", "date", `^date$`)
	if err := Handle(r); err == nil {
		t.Error("Handle returned nil error, want one")
	}
	r.AssertNothingSent(t)
}
