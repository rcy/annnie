package main

import (
	"context"
	"fmt"
	"goirc/bot"
	"goirc/events"
	"goirc/handlers/lua"
	"goirc/handlers/mcp"
	"goirc/internal/ai"
	internalmcp "goirc/internal/mcp"
	db "goirc/model"
	appriver "goirc/river"
	"goirc/util"
	"goirc/web"
	"goirc/workers/linkog"
	"goirc/workers/noop"
	"goirc/workers/onthisday"
	"goirc/workers/portfoliosnapshot"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/rcy/evoke"
	"github.com/riverqueue/river"
)

//go:generate go tool github.com/sqlc-dev/sqlc/cmd/sqlc generate --file db/sqlc.yaml

func main() {
	if len(os.Args) > 1 && os.Args[1] == "backfill-youtube-og" {
		if err := backfillYouTubeOG(os.Args[2:]); err != nil {
			log.Fatal(err)
		}
		return
	}

	vancouver, err := time.LoadLocation("America/Vancouver")
	if err != nil {
		log.Fatal(err)
	}
	log.Println("*** TIME IN VANCOUVER IS %s", time.Now().In(vancouver).Format(time.RFC1123))

	evokeFile, ok := os.LookupEnv("EVOKE_DB")
	if !ok {
		log.Fatal("EVOKE_DB not defined")
	}
	es, err := evoke.NewStore(evoke.Config{DBFile: evokeFile})
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = es.Close() }()

	err = lua.CloneOrPull()
	if err != nil {
		log.Fatal(err)
	}

	b, err := bot.Connect(
		es,
		util.Getenv("IRC_NICK"),
		util.Getenv("IRC_CHANNEL"),
		util.Getenv("IRC_SERVER"),
		util.Getenv("SASL_LOGIN"),
		util.Getenv("SASL_PASSWORD"))
	if err != nil {
		log.Fatal(err)
	}

	// Initialize MCP client
	mcpClient, err := internalmcp.FromEnv(context.Background())
	if err != nil {
		log.Printf("MCP: %v", err)
	}
	if mcpClient != nil {
		mcp.SetClient(mcpClient)
		ai.SetMCPClient(mcpClient)
		log.Printf("MCP: connected to %d tool(s)", len(mcpClient.ListTools()))
	}

	// River job queue
	dataDir := filepath.Dir(evokeFile)
	workers := river.NewWorkers()
	river.AddWorker(workers, &noop.JobWorker{})
	river.AddWorker(workers, &portfoliosnapshot.JobWorker{})
	river.AddWorker(workers, &linkog.JobWorker{Privmsgf: b.MakePrivmsgf()})
	river.AddWorker(workers, &onthisday.JobWorker{Privmsgf: b.MakePrivmsgf(), Channel: b.Channel})

	snapshotSchedule, err := appriver.Cron("0 30 15 * * *", vancouver)
	if err != nil {
		log.Fatal(err)
	}

	onThisDaySchedule, err := appriver.Cron("16 14 15 * * 0,1,2,3,4,5,6", vancouver)
	if err != nil {
		log.Fatal(err)
	}

	riverClient, err := appriver.New(dataDir, workers,
		portfoliosnapshot.PeriodicJob(snapshotSchedule, vancouver),
		onthisday.PeriodicJob(onThisDaySchedule, vancouver),
	)
	if err != nil {
		log.Fatal(err)
	}

	addHandlers(b, riverClient)

	ctx, stop := signal.NotifyContext(context.Background(),
		syscall.SIGINT,
		syscall.SIGTERM,
	)
	defer stop()

	if err := riverClient.Start(ctx); err != nil {
		log.Fatal(err)
	}

	go b.Loop()
	go web.Serve(db.DB, b, es, riverClient)

	<-ctx.Done()
	es.MustInsert(b.Channel, events.BotQuit{Nick: b.Conn.GetNick()})
	_ = riverClient.Stop(context.Background())

	fmt.Println("Clean shutdown.")
}
