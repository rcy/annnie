# Moving background jobs to River

River runs in-process with its own SQLite file (`river.db`, see `river/river.go`).
The UI is mounted at `/river`. Candidates below are in priority order.

## 1. Portfolio snapshot (weekdays 13:15 Vancouver)

- **Was:** `robfig/cron` entry in `handlers.go` calling `stock.SnapshotPortfolios()`.
- **Now:** River periodic job `portfolio_snapshot` (`workers/portfoliosnapshot`).
- **Why first:** sends no IRC messages, and `UpsertPortfolioSnapshot` is keyed on
  `(date, nick)`, so retries are safe.
- **Notes:** the date is fixed when the schedule fires and carried in the job
  args, so a retry still writes to the right day. The job is all or nothing:
  it fetches every price first (each symbol once, in parallel), fails and
  retries if any fetch fails, and only then writes every snapshot in one
  transaction. It allows 12 attempts (about 11 hours of retries), which ends
  before the next market open, so a retry still gets the closing price.
- **Status:** done.

## 2. Link enrichment (Open Graph data for shared links)

- **Was:** `handlers.Link` fetched OG tags inline (up to 5s) before saving the
  note. If the fetch failed for any reason other than "no tags", the link was
  never saved and the error was posted to the channel.
- **Now:** `handlers.Link` saves the note immediately and queues a `link_og` job
  (`workers/linkog`). The worker fetches the tags, stores them with
  `UpdateNoteOG`, and sends the anonymous "thanks for the link" reply for links
  sent by private message.
- **Notes:** uses River's default of 25 attempts (retries spread over about
  20 days). A page with no tags finishes without retrying. If every attempt
  fails, the note keeps empty OG fields; the existing `POST /backfill-og` still
  picks those up. An anonymous sender's "thanks" reply waits until a fetch
  succeeds, which may be much later, or never comes if every attempt fails.
- **Status:** done.

## 3. "On this day" (daily 15:14:16 Vancouver)

- **Was:** `robfig/cron` entry in `handlers.go`. Picked a random note from this
  day in a past year, credited the author with `stock.Credit`, posted to the channel.
- **Now:** River periodic job `on_this_day` (`workers/onthisday`). If the note
  is a link, the worker GETs it first (15s timeout); a non-2xx response or a
  failed request records a `DEBIT` instead of a `CREDIT`.
- **Notes:** each day's run is recorded in the `on_this_day` table (keyed by the
  date in the job args), one column per step: note picked, amount decided,
  paid (`stock_transaction_id`, the ledger row), posted. A retry skips finished
  steps, so it reuses the same note and amount. Inserting the ledger row and
  linking it share a transaction, so it can't pay twice. The IRC post can't join that transaction: a crash
  between sending and marking it could post twice. An unreachable link fails
  the attempt (5 attempts, about 6 minutes) and counts as dead on the last
  one. `robfig/cron` is still used, but only by `river.Cron` to parse schedules.
- **Status:** done.

## 4. Reminders

- **Is:** `RemindMe` writes a row to `reminders`; `b.Repeat(10s, DoRemind)`
  polls for due rows and posts them.
- **Plan:** `RemindMe` inserts a River job with `ScheduledAt: at`; the worker posts.
- **Watch out:** `river.db` is a separate file, so the reminder row and its job
  can't share a transaction. Either keep both and accept they may disagree, or
  drop the table and use River's job list. Check whether anything lists or
  cancels reminders.

## 5. Low value, probably skip

- `handlers/nice.go`: 10s-delayed "nice" reply in a goroutine, lost on restart.
- Join handlers in `bot/irc.go` (`SendLaters`, `SendMissed`, `greetNewUser`):
  immediate reactions to a join; retries add little. Separately, `SendMissed`
  errors `panic` and take the bot down; worth fixing regardless.

## Not candidates

- Outgoing message rate limiter (`bot/irc.go`): in-memory, tied to the connection.
- Idle repeaters such as `POM` (`bot/idle`): depend on in-memory channel activity.
- Piss watcher: long-lived stream subscription, not a unit of work.
- Parallel stock quote fetches: concurrency within one request.
- `Catchup` sleeps: message pacing inside a reply.
