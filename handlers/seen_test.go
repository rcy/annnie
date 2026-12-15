package handlers

import (
	"testing"
	"time"

	"goirc/internal/responder/respondertest"
	db "goirc/model"
	"goirc/util"
)

const seenPattern = `^\?(\S+)`

func TestSeen(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "channel_nicks")
	seedChannelNick(t, "#chan", "alice", true, "2026-01-01 00:00:00")
	seedChannelNick(t, "#chan", "carol", false, "2026-01-01 00:00:00")
	seedChannelNick(t, "#other", "dave", true, "2026-01-01 00:00:00")
	setClock(t, time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC))
	ago := util.Ago(2 * time.Hour)

	r := respondertest.Run(t, Seen, "bob", "#chan", "?alice", seenPattern)
	r.AssertTexts(t, "alice joined "+ago+" ago")

	r = respondertest.Run(t, Seen, "bob", "#chan", "?carol", seenPattern)
	r.AssertTexts(t, "carol left "+ago+" ago")

	r = respondertest.Run(t, Seen, "bob", "#chan", "?nobody", seenPattern)
	r.AssertNothingSent(t)

	// dave was only seen in another channel
	r = respondertest.Run(t, Seen, "bob", "#chan", "?dave", seenPattern)
	r.AssertNothingSent(t)
}
