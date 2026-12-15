package handlers

import (
	"fmt"
	"testing"
	"time"

	"goirc/internal/responder/respondertest"
	db "goirc/model"
	"goirc/model/reminders"
	"goirc/util"
)

const remindPattern = `^!?remind ?(?:me)? (.+)$`

func resetReminders(t *testing.T) {
	t.Helper()
	respondertest.ResetTables(t, db.DB, "reminders", "nick_timezones", "channel_nicks")
}

func allReminders(t *testing.T) []reminders.Reminder {
	t.Helper()
	rows, err := reminders.All()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func checkRemindMe(t *testing.T, zone string) {
	t.Helper()
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	setClock(t, now)

	r := respondertest.Run(t, RemindMe, "bob", "#chan", "remind me in 1 hour feed cat", remindPattern)

	rows := allReminders(t)
	if len(rows) != 1 {
		t.Fatalf("got %d reminders, want 1", len(rows))
	}
	at := now.Add(time.Hour)
	row := rows[0]
	if row.Nick != "bob" || row.What != "feed cat" || !row.RemindAt.Equal(at) {
		t.Errorf("reminder = %+v, want bob, %q at %v", row, "feed cat", at)
	}

	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	r.AssertTexts(t, fmt.Sprintf("bob: 'feed cat' reminder set for %s [%d]\n", at.In(loc).Format(time.RFC1123), row.ID))
}

func TestRemindMeDefaultTimezone(t *testing.T) {
	resetReminders(t)
	checkRemindMe(t, "America/Vancouver")
}

func TestRemindMeNickTimezone(t *testing.T) {
	resetReminders(t)
	mustExec(t,`insert into nick_timezones(nick, tz) values('bob', 'Europe/Berlin')`)
	checkRemindMe(t, "Europe/Berlin")
}

func TestRemindMeUnparseable(t *testing.T) {
	resetReminders(t)
	r := respondertest.New(t, "bob", "#chan", "remind me feed cat", remindPattern)
	if err := RemindMe(r); err == nil {
		t.Error("RemindMe returned nil error, want one")
	}
	r.AssertNothingSent(t)
	if rows := allReminders(t); len(rows) != 0 {
		t.Errorf("reminders = %+v, want none", rows)
	}
}

func seedReminder(t *testing.T, nick, remindAt, what string) {
	t.Helper()
	mustExec(t,`insert into reminders(created_at, nick, remind_at, what) values('2026-01-01 00:00:00', ?, ?, ?)`, nick, remindAt, what)
}

func runDoRemind(t *testing.T) *respondertest.Responder {
	t.Helper()
	return respondertest.Run(t, DoRemind, "", "#chan", "", `^$`)
}

func TestDoRemindDue(t *testing.T) {
	resetReminders(t)
	seedChannelNick(t, "#chan", "bob", true, "2026-01-01 00:00:00")
	seedReminder(t, "bob", "2000-01-01 00:00:00", "x")
	setClock(t, time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC))

	r := runDoRemind(t)
	r.AssertTexts(t, fmt.Sprintf(`bob: reminder (set %s ago) "x"`, util.Ago(2*time.Hour)))
	if rows := allReminders(t); len(rows) != 0 {
		t.Errorf("reminders = %+v, want none", rows)
	}
}

func TestDoRemindNotDue(t *testing.T) {
	resetReminders(t)
	seedChannelNick(t, "#chan", "bob", true, "2026-01-01 00:00:00")
	seedReminder(t, "bob", "2999-01-01 00:00:00", "x")

	runDoRemind(t).AssertNothingSent(t)
	if rows := allReminders(t); len(rows) != 1 {
		t.Errorf("got %d reminders, want 1", len(rows))
	}
}

func TestDoRemindNickNotPresent(t *testing.T) {
	resetReminders(t)
	seedChannelNick(t, "#chan", "bob", false, "2026-01-01 00:00:00")
	seedReminder(t, "bob", "2000-01-01 00:00:00", "x")

	runDoRemind(t).AssertNothingSent(t)
	if rows := allReminders(t); len(rows) != 1 {
		t.Errorf("got %d reminders, want 1", len(rows))
	}
}

func TestDoRemindNone(t *testing.T) {
	resetReminders(t)
	runDoRemind(t).AssertNothingSent(t)
}
