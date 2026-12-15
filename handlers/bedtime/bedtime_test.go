package bedtime

import (
	"testing"

	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

func TestHandle(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "bedtimes")

	r := respondertest.Run(t, Handle, "bob", "#chan", "good night all", `night`)
	r.AssertNothingSent(t)

	type row struct{ Nick, Message string }
	var rows []row
	if err := db.DB.Select(&rows, `select nick, message from bedtimes`); err != nil {
		t.Fatal(err)
	}
	want := row{Nick: "bob", Message: "good night all"}
	if len(rows) != 1 || rows[0] != want {
		t.Errorf("bedtimes = %+v, want [%+v]", rows, want)
	}
}
