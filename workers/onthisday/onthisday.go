// Package onthisday posts a random note from this day in a past year.
//
// Each run is recorded in the on_this_day table, keyed by date. A retry
// resumes from the first step that hasn't finished, so it uses the same note.
// Runs used to pay or charge the note's author; the amount and
// stock_transaction_id columns hold those past payments.
package onthisday

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"goirc/db/model"
	db "goirc/model"

	"github.com/riverqueue/river"
)

type JobArgs struct {
	// Date is the day being run (YYYY-MM-DD), fixed when the job is scheduled
	// so that retries pick from, and record against, the same day.
	Date string `json:"date"`
}

func (JobArgs) Kind() string { return "on_this_day" }

// InsertOpts allows 5 attempts. River waits about n^4 seconds after the nth
// failure, so retries span about 6 minutes.
func (JobArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 5,
		UniqueOpts:  river.UniqueOpts{ByArgs: true},
	}
}

type Privmsgf func(target, format string, args ...any)

type JobWorker struct {
	river.WorkerDefaults[JobArgs]
	Privmsgf Privmsgf
	Channel  string
}

func (w *JobWorker) Work(ctx context.Context, job *river.Job[JobArgs]) error {
	date := job.Args.Date
	day, err := time.Parse("2006-01-02", date)
	if err != nil {
		return river.JobCancel(fmt.Errorf("on this day: bad date %q: %w", date, err))
	}
	q := model.New(db.DB)

	// Step 1: pick the note, once.
	run, err := pickNote(ctx, q, day)
	if err != nil {
		return err
	}
	if !run.NoteID.Valid {
		return nil // no notes on this day in any past year
	}
	note, err := q.NoteByID(ctx, run.NoteID.Int64)
	if err != nil {
		return fmt.Errorf("on this day: load note %d: %w", run.NoteID.Int64, err)
	}

	// Step 2: post. IRC sends can't join a transaction, so a crash between
	// sending and marking could post twice.
	if !run.PostedAt.Valid {
		w.Privmsgf(w.Channel, "on this day in %d, %s posted: %s", note.CreatedAt.Year(), note.Nick.String, note.Text.String)
		if err := q.MarkOnThisDayPosted(ctx, date); err != nil {
			return fmt.Errorf("on this day: mark posted: %w", err)
		}
	}

	return nil
}

// pickNote returns the run for day, choosing and recording its note first if
// this is the first attempt. A day with no notes records a null note.
func pickNote(ctx context.Context, q *model.Queries, day time.Time) (model.OnThisDay, error) {
	date := day.Format("2006-01-02")
	run, err := q.OnThisDayRun(ctx, date)
	if err == nil {
		return run, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return run, fmt.Errorf("on this day: load run: %w", err)
	}

	var noteID sql.NullInt64
	note, err := q.RandomHistoricalNote(ctx, model.RandomHistoricalNoteParams{
		MonthDay: day.Format("01-02"),
		Year:     day.Format("2006"),
	})
	switch {
	case err == nil:
		noteID = sql.NullInt64{Int64: note.ID, Valid: true}
	case !errors.Is(err, sql.ErrNoRows):
		return run, fmt.Errorf("on this day: pick note: %w", err)
	}

	if err := q.InsertOnThisDayRun(ctx, model.InsertOnThisDayRunParams{Date: date, NoteID: noteID}); err != nil {
		return run, fmt.Errorf("on this day: record run: %w", err)
	}
	// Reload rather than trust our pick: the insert does nothing if a row
	// already exists.
	run, err = q.OnThisDayRun(ctx, date)
	if err != nil {
		return run, fmt.Errorf("on this day: reload run: %w", err)
	}
	return run, nil
}

// PeriodicJob runs on the given schedule, dated in loc.
func PeriodicJob(schedule river.PeriodicSchedule, loc *time.Location) *river.PeriodicJob {
	return river.NewPeriodicJob(
		schedule,
		func() (river.JobArgs, *river.InsertOpts) {
			return JobArgs{Date: time.Now().In(loc).Format("2006-01-02")}, nil
		},
		&river.PeriodicJobOpts{ID: "on_this_day"},
	)
}
