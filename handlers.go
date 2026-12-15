package main

import (
	"context"
	"fmt"
	"goirc/bot"
	"goirc/db/model"
	"goirc/handlers"
	"goirc/handlers/annie"
	"goirc/handlers/annietts"
	"goirc/handlers/bedtime"
	"goirc/handlers/bsky"
	"goirc/handlers/bug"
	"goirc/handlers/code"
	"goirc/handlers/day"
	"goirc/handlers/ddate"
	"goirc/handlers/epigram"
	"goirc/handlers/gitx"
	"goirc/handlers/gold"
	"goirc/handlers/hn"
	"goirc/handlers/lua"
	"goirc/handlers/mcp"
	"goirc/handlers/mlb"
	"goirc/handlers/movie"
	"goirc/handlers/news"
	"goirc/handlers/ontyranny"
	"goirc/handlers/piss"
	"goirc/handlers/stock"
	"goirc/handlers/summarize"
	"goirc/handlers/tip"
	"goirc/handlers/topic"
	"goirc/handlers/track"
	"goirc/handlers/tts"
	"goirc/handlers/tz"
	"goirc/handlers/weather"
	"goirc/handlers/wordle"
	"goirc/handlers/xkcd"
	"goirc/internal/responder"
	db "goirc/model"
	"goirc/pubsub"
	"goirc/web"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func addHandlers(b *bot.Bot, jobs handlers.JobInserter) {
	registerHandlers(b, jobs)

	b.Repeat(10*time.Second, handlers.DoRemind)
	b.IdleRepeatAfterReset(8*time.Hour, handlers.POM)

	q := model.New(db.DB.DB)

	var lastPissAnnounce time.Time

	params := bot.NewHandlerParams(context.Background(), b.Channel, b.MakePrivmsgf())

	pubsub.Subscribe("piss", func(payload any) {
		level, ok := payload.(int)
		if !ok {
			return
		}
		log.Printf("piss tank level: %d%%", level)

		triggers := map[int]bool{69: true}
		cfg, err := q.GetConfig(context.Background(), "ppp")
		if err == nil {
			for _, s := range strings.Split(cfg.Value, ",") {
				s = strings.TrimSpace(s)
				if n, err := strconv.Atoi(s); err == nil {
					triggers[n] = true
				}
			}
		}

		if triggers[level] && time.Since(lastPissAnnounce) > 15*time.Minute {
			lastPissAnnounce = time.Now()

			note, err := handlers.AnonNote(params.Target())
			if err != nil {
				params.Privmsgf(params.Target(), "%d%%: %s", level, err)
				return
			}
			params.Privmsgf(params.Target(), "%s", note.Text.String)
		}
	})

	go func() {
		for {
			piss.StartWatcher(context.Background())
			time.Sleep(time.Minute)
			b.Diagf("piss watcher died")
		}
	}()
}

// registerHandlers registers every message handler, in match order. Only the
// first matching handler runs.
func registerHandlers(b *bot.Bot, jobs handlers.JobInserter) {
	nick :=regexp.QuoteMeta(b.Conn.GetNick())

	b.Handle(fmt.Sprintf(`^%s:?(.+)$`, nick), annie.Handle)
	b.Handle(fmt.Sprintf(`^(.+),? %s.?$`, nick), annie.Handle)
	b.Handle(fmt.Sprintf(`^%s:?(.+)$`, regexp.QuoteMeta("Annnie")), annietts.Handle)
	b.Handle(fmt.Sprintf(`^(.+),? %s.?$`, regexp.QuoteMeta("Annnie")), annietts.Handle)
	b.Handle(fmt.Sprintf(`^%s:?(.+)$`, regexp.QuoteMeta("Annie")), annietts.Handle)
	b.Handle(fmt.Sprintf(`^(.+),? %s.?$`, regexp.QuoteMeta("Annie")), annietts.Handle)
	b.Handle(`^!code (.+)$`, code.Handle)
	b.Handle(`^!catchup`, handlers.Catchup)
	b.Handle(`^!feedme`, handlers.AnonLink)
	b.Handle(`^!pipehealth\b`, handlers.AnonStatus)
	b.Handle(`^!lua (.+)$`, lua.Handle)
	b.Handle(`^!day\b`, day.NationalDay)
	b.Handle(`^!img (.+)$`, day.Image)
	b.Handle(`^!odds`, mlb.PlayoffOdds)
	b.Handle(`^!godds`, mlb.GameOdds)
	b.Handle(`^!pom`, handlers.POM)
	b.Handle(`^!?remind ?(?:me)? (.+)$`, handlers.RemindMe)
	b.Handle(`^!left`, handlers.TimeLeft)
	b.Handle(`^!epi`, epigram.Handle)
	b.Handle(`^!weather (.*)$`, weather.Handle)
	b.Handle(`^!weather$`, weather.Handle)
	b.Handle(`^!w (.*)$`, weather.Handle)
	b.Handle(`^!w$`, weather.Handle)
	b.Handle(`^!f (.*)$`, weather.HandleForecast)
	b.Handle(`^!f$`, weather.HandleForecast)
	b.Handle(`^!wf (.*)$`, weather.HandleWeatherForecast)
	b.Handle(`^!wf$`, weather.HandleWeatherForecast)
	b.Handle(`^!xweather (.+)$`, weather.XHandle)
	b.Handle(`^!gold`, gold.Handle)
	b.Handle(`^!hn`, hn.Handle)
	b.Handle(`^!movie (.+)$`, movie.Handle)
	b.Handle(`^!auth$`, web.HandleAuth)
	b.Handle(`^!deauth$`, web.HandleDeauth)
	b.Handle(`^tip$`, tip.Handle)
	b.Handle(`^date$`, ddate.Handle)
	b.Handle(`^!cnn\b(.+)?`, news.Handle)
	b.Handle(`^!bsky$`, bsky.Handle)
	b.Handle(`^!get (\S+)$`, handlers.GetConfig)
	b.Handle(`^!set (\S+) (.+)$`, handlers.SetConfig)
	b.Handle(`^!bug (.+)$`, bug.Handle)
	b.Handle(`^!bug$`, bug.Handle)
	b.Handle(`^!tts (.+)$`, tts.Handle)
	b.Handle(`^!git (.+)$`, gitx.Handle)
	b.Handle(`^!ontyranny`, ontyranny.Handle)
	b.Handle(`^!xkcd\b`, xkcd.Handle)
	b.Handle(`^!track (.+)$`, track.Handle)
	b.Handle(`^!piss$`, piss.Handle)
	b.Handle(`^!balance$`, handlers.Balance)
	b.Handle(`^!delete (\S+)$`, handlers.DeleteUpload)
	b.Handle(`^!summarize\s*$`, summarize.Handle)
	b.Handle(`^!wordle(?:\s+(\S+))?\s*$`, wordle.Start)
	b.Handle(`^!topic (.+)$`, topic.Handle(b))

	b.Handle(`^!buy (\S+) (\d+)$`, stock.HandleBuy)
	b.Handle(`^!sell (\S+)(?: (\d+))?$`, stock.HandleSell)
	b.Handle(`^!portfolio$`, stock.HandlePortfolio)

	b.Handle(`^\$([a-zA-Z0-9.]+)$`, stock.Handle)

	b.Handle(`^,(.+)$`, handlers.CreateNote)
	b.Handle(`^([^\s:]{3,}): (.+)$`, handlers.DeferredDelivery)
	b.Handle(`^\?(\S+)`, handlers.Seen)
	b.Handle(`^("[^"]+)$`, handlers.Quote)
	b.Handle(`^tz`, tz.Handle)
	b.Handle(`(https?://\S+)`, handlers.Link(jobs))
	b.Handle(`\b69[^0-9]*\b`, handlers.Nice)
	b.Handle(`\bsixty.?nine\b`, handlers.Nice)
	// lone words are wordle guesses while a game is running; otherwise
	// let a lone "night" fall through to bedtime
	b.Handle(`^\s*([A-Za-z]+)\s*$`, loneWord)
	b.Handle(`night`, bedtime.Handle)

	b.Handle(`^!mcp\b`, mcp.Handle)
	b.Handle(`^!help`, help)
	b.Handle(`^!([a-zA-Z0-9_]+)(?:[ \t]+(.*))?$`, lua.Dispatch)
}

// loneWord handles a lone word. Lone words are wordle guesses while a game is
// running; otherwise a lone "night" falls through to bedtime.
func loneWord(params responder.Responder) error {
	if wordle.Active(params.Target()) {
		return wordle.Guess(params)
	}
	if strings.Contains(params.Msg(), "night") {
		return bedtime.Handle(params)
	}
	return nil
}

// help handles !help.
func help(params responder.Responder) error {
	return writeHelp(params, lua.ListCommands())
}

// writeHelp sends the link to this file, then one line per lua command.
func writeHelp(params responder.Responder, cmds []lua.Command) error {
	params.Privmsgf(params.Target(), "%s: %s", params.Nick(), "https://github.com/rcy/annnie/blob/main/handlers.go")
	for _, c := range cmds {
		if c.Desc != "" {
			params.Privmsgf(params.Target(), "!%s — %s", c.Name, c.Desc)
		} else {
			params.Privmsgf(params.Target(), "!%s", c.Name)
		}
	}
	return nil
}
