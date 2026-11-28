package handlers

import (
	"context"
	"database/sql"
	"fmt"
	"goirc/db/model"
	"goirc/internal/responder"
	db "goirc/model"
	"goirc/workers/linkog"

	"github.com/riverqueue/river"
)

type JobInserter interface {
	Insert(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) error
}

// Link saves a shared link right away, then queues a job to fetch its Open
// Graph data so a slow or failing site doesn't hold up or lose the link.
func Link(jobs JobInserter) func(responder.Responder) error {
	return func(params responder.Responder) error {
		ctx := params.Context()
		q := model.New(db.DB)

		note, err := q.InsertNote(ctx, model.InsertNoteParams{
			Target: params.Target(),
			Nick:   sql.NullString{String: params.Nick(), Valid: true},
			Kind:   "link",
			Text:   sql.NullString{String: params.Match(1), Valid: true},
			// posted in a private message?
			Anon: params.Target() == params.Nick(),
		})
		if err != nil {
			return err
		}

		if err := jobs.Insert(ctx, linkog.JobArgs{NoteID: note.ID}, nil); err != nil {
			return fmt.Errorf("queue link og for note %d: %w", note.ID, err)
		}
		return nil
	}
}
