package river

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riversqlite"
	"github.com/riverqueue/river/rivermigrate"
	_ "modernc.org/sqlite"
	"riverqueue.com/riverui"
)

type Client struct {
	client *river.Client[*sql.Tx]
	db     *sql.DB
	ui     *riverui.Handler
}

// open opens river.db in dataDir and applies River's migrations.
func open(dataDir string) (*sql.DB, *riversqlite.Driver, error) {
	dbPath := filepath.Join(dataDir, "river.db")
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(wal)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, nil, fmt.Errorf("river: open db: %w", err)
	}
	db.SetMaxOpenConns(1)

	driver := riversqlite.New(db)

	migrator, err := rivermigrate.New(driver, nil)
	if err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("river: new migrator: %w", err)
	}

	_, err = migrator.Migrate(context.Background(), rivermigrate.DirectionUp, nil)
	if err != nil {
		db.Close()
		return nil, nil, fmt.Errorf("river: migrate: %w", err)
	}

	return db, driver, nil
}

func New(dataDir string, workers *river.Workers, periodicJobs ...*river.PeriodicJob) (*Client, error) {
	db, driver, err := open(dataDir)
	if err != nil {
		return nil, err
	}

	riverClient, err := river.NewClient(driver, &river.Config{
		Queues: map[string]river.QueueConfig{
			river.QueueDefault: {MaxWorkers: 2},
		},
		Workers:      workers,
		PeriodicJobs: periodicJobs,
	})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("river: new client: %w", err)
	}

	endpoints := riverui.NewEndpoints(riverClient, nil)
	uiHandler, err := riverui.NewHandler(&riverui.HandlerOpts{
		Endpoints: endpoints,
		Logger:    slog.Default(),
		Prefix:    "/river",
	})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("river: new ui handler: %w", err)
	}

	return &Client{
		client: riverClient,
		db:     db,
		ui:     uiHandler,
	}, nil
}

func (c *Client) Insert(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) error {
	_, err := c.client.Insert(ctx, args, opts)
	return err
}

func (c *Client) UIHandler() http.Handler {
	return c.ui
}

func (c *Client) Start(ctx context.Context) error {
	if err := c.ui.Start(ctx); err != nil {
		return fmt.Errorf("river ui start: %w", err)
	}
	if err := c.client.Start(ctx); err != nil {
		return fmt.Errorf("river client start: %w", err)
	}
	return nil
}

func (c *Client) Stop(ctx context.Context) error {
	err := c.client.Stop(ctx)
	c.db.Close()
	return err
}

// Inserter is an insert-only River client: it queues jobs into river.db but
// never runs them. It's for one-off commands run alongside the bot, whose own
// client picks the jobs up.
type Inserter struct {
	client *river.Client[*sql.Tx]
	db     *sql.DB
}

func NewInserter(dataDir string) (*Inserter, error) {
	db, driver, err := open(dataDir)
	if err != nil {
		return nil, err
	}
	client, err := river.NewClient(driver, &river.Config{})
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("river: new insert-only client: %w", err)
	}
	return &Inserter{client: client, db: db}, nil
}

// InsertMany inserts all jobs in one transaction and reports how many were
// skipped because an identical unique job already exists.
func (i *Inserter) InsertMany(ctx context.Context, params []river.InsertManyParams) (skipped int, err error) {
	results, err := i.client.InsertMany(ctx, params)
	if err != nil {
		return 0, err
	}
	for _, r := range results {
		if r.UniqueSkippedAsDuplicate {
			skipped++
		}
	}
	return skipped, nil
}

func (i *Inserter) Close() {
	i.db.Close()
}
