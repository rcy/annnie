// Package onthisday posts a random note from this day in a past year and pays
// its author, or charges them if the note is a link that no longer works.
//
// Each run is recorded in the on_this_day table, keyed by date, one column per
// step. A retry resumes from the first step that hasn't finished, so it uses
// the same note and amount and never pays or posts twice.
package onthisday

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"time"

	"goirc/db/model"
	"goirc/handlers/stock"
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

	// Step 2: decide the amount, once. A dead link is charged instead of paid.
	if !run.Amount.Valid {
		amount, err := decideAmount(ctx, note, day, job.Attempt >= job.MaxAttempts)
		if err != nil {
			return err
		}
		if err := q.SetOnThisDayAmount(ctx, model.SetOnThisDayAmountParams{
			Amount: sql.NullFloat64{Float64: amount, Valid: true},
			Date:   date,
		}); err != nil {
			return fmt.Errorf("on this day: set amount: %w", err)
		}
		run, err = q.OnThisDayRun(ctx, date)
		if err != nil {
			return fmt.Errorf("on this day: reload run: %w", err)
		}
	}
	amount := run.Amount.Float64

	// Step 3: pay, once. The ledger row and the link to it share a
	// transaction, so either both happen or neither does.
	if !run.StockTransactionID.Valid && note.Nick.String != "" {
		if err := credit(ctx, q, date, note.Nick.String, amount); err != nil {
			return err
		}
	}

	// Step 4: post. IRC sends can't join the transaction, so a crash between
	// sending and marking could post twice; it can't pay twice.
	if !run.PostedAt.Valid {
		var reward string
		if note.Nick.String != "" {
			sign := "+"
			if amount < 0 {
				sign = "-"
			}
			reward = fmt.Sprintf(" (%s$%.0f)", sign, math.Abs(amount))
		}
		w.Privmsgf(w.Channel, "on this day in %d, %s posted: %s%s", note.CreatedAt.Year(), note.Nick.String, note.Text.String, reward)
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

// decideAmount returns $10 per year since the note was posted, negated if the
// note is a link that doesn't answer with a 2xx. A failed request is retried;
// on the last attempt it counts as dead.
func decideAmount(ctx context.Context, note model.Note, day time.Time, lastAttempt bool) (float64, error) {
	amount := float64(10 * (day.Year() - note.CreatedAt.Year()))
	if note.Kind != "link" {
		return amount, nil
	}
	alive, err := linkAlive(ctx, note.Text.String)
	if err != nil {
		if !lastAttempt {
			return 0, fmt.Errorf("on this day: check link %s: %w", note.Text.String, err)
		}
		log.Printf("on this day: check link %s: %v (last attempt, counting as dead)", note.Text.String, err)
	}
	if !alive {
		amount = -amount
	}
	return amount, nil
}

func credit(ctx context.Context, q *model.Queries, date, nick string, amount float64) error {
	tx, err := db.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("on this day: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	qtx := q.WithTx(tx)

	var txnID int64
	if amount < 0 {
		txnID, err = stock.Debit(ctx, qtx, nick, -amount)
	} else {
		txnID, err = stock.Credit(ctx, qtx, nick, amount)
	}
	if err != nil {
		return fmt.Errorf("on this day: pay %s: %w", nick, err)
	}
	n, err := qtx.SetOnThisDayTransaction(ctx, model.SetOnThisDayTransactionParams{
		StockTransactionID: sql.NullInt64{Int64: txnID, Valid: true},
		Date:               date,
	})
	if err != nil {
		return fmt.Errorf("on this day: link transaction: %w", err)
	}
	if n == 0 {
		return nil // an earlier attempt already paid; the deferred rollback drops this payment
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("on this day: commit: %w", err)
	}
	return nil
}

var linkCheckClient = &http.Client{Timeout: 15 * time.Second}

// linkAlive reports whether a GET of url answers with a 2xx. The error is set
// only when no response came back at all.
func linkAlive(ctx context.Context, url string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, nil // not a usable URL; retrying won't help
	}
	resp, err := linkCheckClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		log.Printf("on this day: link check %s: status %d", url, resp.StatusCode)
		return false, nil
	}
	return true, nil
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
