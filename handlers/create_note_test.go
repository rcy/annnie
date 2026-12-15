package handlers

import (
	"testing"

	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

const createNotePattern = `^,(.+)$`

func TestCreateNoteInChannel(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes")

	r := respondertest.Run(t, CreateNote, "bob", "#chan", ",remember the milk", createNotePattern)
	r.AssertTexts(t, "recorded note")

	got := notes(t)
	if len(got) != 1 {
		t.Fatalf("got %d notes, want 1", len(got))
	}
	want := noteRow{ID: got[0].ID, Nick: "bob", Text: "remember the milk", Kind: "note", Target: "#chan"}
	if got[0] != want {
		t.Errorf("note = %+v, want %+v", got[0], want)
	}
}

func TestCreateNotePrivately(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes")

	r := respondertest.Run(t, CreateNote, "bob", "bob", ",secret", createNotePattern)
	r.AssertTexts(t, "recorded note to share later, maybe")

	got := notes(t)
	if len(got) != 1 || got[0].Target != "bob" || got[0].Text != "secret" || got[0].Kind != "note" {
		t.Errorf("notes = %+v, want one note to bob", got)
	}
}
