package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"goirc/db/model"
	"goirc/internal/og"
	db "goirc/model"
	appriver "goirc/river"
	"goirc/workers/linkog"

	"github.com/riverqueue/river"
)

// backfillYouTubeOG queues link_og jobs to re-fetch YouTube links whose saved
// data didn't come from YouTube (the bot-check page, an error, or nothing).
// Jobs are spaced out by -interval so YouTube sees a slow, steady trickle.
// It only queues jobs; the running bot does the fetching.
//
// Run on production with:
//
//	fly ssh console -C "/work/app backfill-youtube-og"        # dry run
//	fly ssh console -C "/work/app backfill-youtube-og -run"   # queue jobs
func backfillYouTubeOG(args []string) error {
	fs := flag.NewFlagSet("backfill-youtube-og", flag.ContinueOnError)
	run := fs.Bool("run", false, "queue the jobs (without it, only report what would be queued)")
	interval := fs.Duration("interval", 10*time.Second, "time between scheduled jobs")
	limit := fs.Int("limit", 0, "queue at most this many (0 = all)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *interval <= 0 {
		return fmt.Errorf("-interval must be positive")
	}

	ctx := context.Background()
	q := model.New(db.DB)

	rows, err := q.ListYouTubeLinkNotes(ctx)
	if err != nil {
		return fmt.Errorf("list youtube links: %w", err)
	}

	var broken []model.ListYouTubeLinkNotesRow
	var notVideo, ok int
	brokenTitles := map[string]int{}
	for _, row := range rows {
		switch {
		case !og.IsYouTubeVideo(row.Text.String):
			notVideo++
		case strings.HasPrefix(row.OgImage.String, "https://i.ytimg.com/"):
			ok++
		default:
			broken = append(broken, row)
			title := row.OgTitle.String
			if !row.OgTitle.Valid {
				title = "(none)"
			}
			brokenTitles[title]++
		}
	}

	fmt.Printf("youtube link notes: %d\n", len(rows))
	fmt.Printf("  already have a youtube thumbnail: %d\n", ok)
	fmt.Printf("  not video links (channels, playlists...), skipped: %d\n", notVideo)
	fmt.Printf("  broken: %d\n", len(broken))
	printTop("  broken, by saved title:", brokenTitles, 10)

	if *limit > 0 && len(broken) > *limit {
		broken = broken[:*limit]
	}
	if len(broken) == 0 {
		fmt.Println("nothing to queue")
		return nil
	}

	span := time.Duration(len(broken)-1) * *interval
	fmt.Printf("would queue %d jobs, one every %s, spread over %s\n", len(broken), *interval, span.Round(time.Second))
	if !*run {
		fmt.Println("dry run; pass -run to queue them")
		return nil
	}

	inserter, err := appriver.NewInserter(filepath.Dir(os.Getenv("EVOKE_DB")))
	if err != nil {
		return err
	}
	defer inserter.Close()

	start := time.Now()
	params := make([]river.InsertManyParams, len(broken))
	for i, row := range broken {
		params[i] = river.InsertManyParams{
			Args: linkog.JobArgs{NoteID: row.ID, Backfill: true},
			InsertOpts: &river.InsertOpts{
				ScheduledAt: start.Add(time.Duration(i) * *interval),
				// Running the command again won't queue a note twice.
				UniqueOpts: river.UniqueOpts{ByArgs: true},
			},
		}
	}

	skipped, err := inserter.InsertMany(ctx, params)
	if err != nil {
		return fmt.Errorf("queue jobs: %w", err)
	}
	fmt.Printf("queued %d jobs (%d already queued, skipped); last one runs around %s\n",
		len(params)-skipped, skipped, start.Add(span).Format(time.RFC3339))
	return nil
}

func printTop(heading string, counts map[string]int, n int) {
	type kv struct {
		k string
		v int
	}
	var list []kv
	for k, v := range counts {
		list = append(list, kv{k, v})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].v > list[j].v })
	if len(list) == 0 {
		return
	}
	fmt.Println(heading)
	for i, e := range list {
		if i == n {
			fmt.Printf("    ... and %d more titles\n", len(list)-n)
			break
		}
		fmt.Printf("    %4d  %q\n", e.v, e.k)
	}
}
