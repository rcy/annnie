package handlers

import (
	"context"
	"goirc/db/model"
	"goirc/internal/responder"
	db "goirc/model"
	"goirc/util"
	"time"
)

func Catchup(params responder.Responder) error {
	ctx := context.TODO()
	q := model.New(db.DB)

	notes, err := q.LastDaysNotes(ctx)
	if err != nil {
		return err
	}
	if len(notes) >= 1 {
		for _, note := range notes {
			params.Privmsgf(params.Nick(), "%s (from %s %s ago)", note.Text, note.Nick, util.Ago(clock().Sub(note.CreatedAt).Round(time.Second)))
			time.Sleep(catchupDelay)
		}
	}
	params.Privmsgf(params.Nick(), "--- %d total from last 24 hours", len(notes))
	return nil
}
