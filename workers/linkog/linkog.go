// Package linkog fetches Open Graph data for a shared link and stores it on
// the link's note.
package linkog

import (
	"context"
	"errors"
	"fmt"

	"goirc/db/model"
	"goirc/internal/og"
	db "goirc/model"

	"github.com/riverqueue/river"
)

type JobArgs struct {
	NoteID int64 `json:"note_id"`

	// Backfill marks a re-fetch of an old link. It skips the anonymous
	// "thanks for the link" reply, which was already sent when it was shared.
	Backfill bool `json:"backfill,omitempty"`
}

func (JobArgs) Kind() string { return "link_og" }

type Privmsgf func(target, format string, args ...any)

type JobWorker struct {
	river.WorkerDefaults[JobArgs]
	Privmsgf Privmsgf
}

func (w *JobWorker) Work(ctx context.Context, job *river.Job[JobArgs]) error {
	q := model.New(db.DB)

	note, err := q.Link(ctx, job.Args.NoteID)
	if err != nil {
		return fmt.Errorf("link og: load note %d: %w", job.Args.NoteID, err)
	}

	tags, err := og.Fetch(ctx, note.Text.String)
	if err != nil {
		if !errors.Is(err, og.ErrNoTags) {
			return fmt.Errorf("link og: fetch %s: %w", note.Text.String, err)
		}
		// The page has no tags; there's nothing to store, and retrying won't help.
	} else {
		err = q.UpdateNoteOG(ctx, model.UpdateNoteOGParams{
			ID:            note.ID,
			OgTitle:       tags.Title,
			OgDescription: tags.Description,
			OgImage:       tags.Image,
		})
		if err != nil {
			return fmt.Errorf("link og: update note %d: %w", note.ID, err)
		}
	}

	// Posted in a private message: acknowledge it there.
	if note.Anon && note.Nick.String == note.Target && !job.Args.Backfill {
		w.Privmsgf(note.Target, `thanks for the link: title="%s" description="%s"`, tags.Title.String, tags.Description.String)
	}

	return nil
}
