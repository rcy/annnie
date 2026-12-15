package handlers

import (
	"testing"

	"goirc/internal/responder/respondertest"
	db "goirc/model"
)

const quotePattern = `^("[^"]+)$`

func TestQuoteInChannel(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes")

	r := respondertest.Run(t, Quote, "bob", "#chan", `"hello`, quotePattern)
	r.AssertNothingSent(t)

	got := notes(t)
	if len(got) != 1 {
		t.Fatalf("got %d notes, want 1", len(got))
	}
	// the leading quote is part of the match, so it is stored too
	want := noteRow{ID: got[0].ID, Nick: "bob", Text: `"hello`, Kind: "quote", Target: "#chan", Anon: false}
	if got[0] != want {
		t.Errorf("note = %+v, want %+v", got[0], want)
	}
}

func TestQuotePrivately(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes")

	r := respondertest.Run(t, Quote, "bob", "bob", `"hello`, quotePattern)
	r.AssertTexts(t, "thanks for the quote")

	got := notes(t)
	if len(got) != 1 {
		t.Fatalf("got %d notes, want 1", len(got))
	}
	want := noteRow{ID: got[0].ID, Nick: "bob", Text: `"hello`, Kind: "quote", Target: "bob", Anon: true}
	if got[0] != want {
		t.Errorf("note = %+v, want %+v", got[0], want)
	}
}
