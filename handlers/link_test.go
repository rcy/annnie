package handlers

import (
	"context"
	"errors"
	"testing"

	"goirc/internal/responder/respondertest"
	db "goirc/model"
	"goirc/workers/linkog"

	"github.com/riverqueue/river"
)

const linkPattern = `(https?://\S+)`

// fakeJobs records inserted jobs and returns err.
type fakeJobs struct {
	jobs []river.JobArgs
	err  error
}

func (f *fakeJobs) Insert(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) error {
	f.jobs = append(f.jobs, args)
	return f.err
}

func TestLinkInChannel(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes")
	jobs := &fakeJobs{}

	r := respondertest.Run(t, Link(jobs), "bob", "#chan", "look https://example.com/x", linkPattern)
	r.AssertNothingSent(t)

	got := notes(t)
	if len(got) != 1 {
		t.Fatalf("got %d notes, want 1", len(got))
	}
	want := noteRow{ID: got[0].ID, Nick: "bob", Text: "https://example.com/x", Kind: "link", Target: "#chan", Anon: false}
	if got[0] != want {
		t.Errorf("note = %+v, want %+v", got[0], want)
	}
	if len(jobs.jobs) != 1 || jobs.jobs[0] != (linkog.JobArgs{NoteID: got[0].ID}) {
		t.Errorf("jobs = %+v, want one linkog job for note %d", jobs.jobs, got[0].ID)
	}
}

func TestLinkPrivately(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes")
	jobs := &fakeJobs{}

	respondertest.Run(t, Link(jobs), "bob", "bob", "https://example.com/x", linkPattern).AssertNothingSent(t)

	got := notes(t)
	if len(got) != 1 || !got[0].Anon || got[0].Target != "bob" {
		t.Errorf("notes = %+v, want one anon link", got)
	}
}

func TestLinkInsertError(t *testing.T) {
	respondertest.ResetTables(t, db.DB, "notes")
	boom := errors.New("boom")
	jobs := &fakeJobs{err: boom}

	r := respondertest.New(t, "bob", "#chan", "https://example.com/x", linkPattern)
	if err := Link(jobs)(r); !errors.Is(err, boom) {
		t.Errorf("err = %v, want it to wrap %v", err, boom)
	}
	if got := notes(t); len(got) != 1 {
		t.Errorf("got %d notes, want the link saved anyway", len(got))
	}
}
