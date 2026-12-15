package main

import (
	"goirc/bot"
	"slices"
	"testing"

	irc "github.com/thoj/go-ircevent"
)

// TestHandlerRouting checks which registered handlers match a message, in
// registration order. bot.RunHandlers only runs the first match; later
// entries document which handlers it shadows.
//
// Every registered handler must be the first match for at least one case;
// the test fails otherwise. When adding a b.Handle call to registerHandlers,
// add a case here and a handler test using respondertest.
//
// Names are as the runtime reports them: the main package is "goirc", and
// closures returned by topic.Handle and handlers.Link are inlined into
// registerHandlers, so they are named after it.
func TestHandlerRouting(t *testing.T) {
	var b bot.Bot
	b.Conn = irc.IRC("testbot", "testbot")

	registerHandlers(&b, nil)

	const (
		dispatch = "lua.Dispatch"
		lone     = "goirc.loneWord"
		deferred = "handlers.DeferredDelivery"
	)

	// covered[i] records whether b.Handlers[i] is the first match (the one
	// that actually runs) for at least one case below.
	covered := make([]bool, len(b.Handlers))

	for _, tc := range []struct {
		message string
		want    []string
	}{
		// nice
		{"69", []string{"handlers.Nice"}},
		{"691", nil},
		{"169", nil},
		{"69.", []string{"handlers.Nice"}},
		{"69th", []string{"handlers.Nice"}},
		{"x69", nil},
		{"sixty nine", []string{"handlers.Nice"}},

		// addressed to the bot
		{"testbot: hello", []string{"annie.Handle", deferred}},
		{"hello, testbot", []string{"annie.Handle"}},
		{"Annnie: hi", []string{"annietts.Handle", deferred}},
		{"hi, Annnie", []string{"annietts.Handle"}},
		{"Annie: hi", []string{"annietts.Handle", deferred}},
		{"hi, Annie", []string{"annietts.Handle"}},

		// ! commands, all shadowing lua dispatch
		{"!code foo", []string{"code.Handle", dispatch}},
		{"!catchup", []string{"handlers.Catchup", dispatch}},
		{"!feedme", []string{"handlers.AnonLink", dispatch}},
		{"!pipehealth", []string{"handlers.AnonStatus", dispatch}},
		{"!lua print(1)", []string{"lua.Handle", dispatch}},
		{"!day", []string{"day.NationalDay", dispatch}},
		{"!img cat", []string{"day.Image", dispatch}},
		{"!odds", []string{"mlb.PlayoffOdds", dispatch}},
		{"!godds", []string{"mlb.GameOdds", dispatch}},
		{"!pom", []string{"handlers.POM", dispatch}},
		{"!left", []string{"handlers.TimeLeft", dispatch}},
		{"!epi", []string{"epigram.Handle", dispatch}},
		{"!weather", []string{"weather.Handle", dispatch}},
		{"!weather x", []string{"weather.Handle", dispatch}},
		{"!w", []string{"weather.Handle", dispatch}},
		{"!w x", []string{"weather.Handle", dispatch}},
		{"!f", []string{"weather.HandleForecast", dispatch}},
		{"!f x", []string{"weather.HandleForecast", dispatch}},
		{"!wf", []string{"weather.HandleWeatherForecast", dispatch}},
		{"!wf x", []string{"weather.HandleWeatherForecast", dispatch}},
		{"!xweather x", []string{"weather.XHandle", dispatch}},
		{"!gold", []string{"gold.Handle", dispatch}},
		{"!hn",[]string{"hn.Handle", dispatch}},
		{"!movie x", []string{"movie.Handle", dispatch}},
		{"!auth", []string{"web.HandleAuth", dispatch}},
		{"!deauth", []string{"web.HandleDeauth", dispatch}},
		{"!cnn", []string{"news.Handle", dispatch}},
		{"!bsky", []string{"bsky.Handle", dispatch}},
		{"!get k", []string{"handlers.GetConfig", dispatch}},
		{"!set k v", []string{"handlers.SetConfig", dispatch}},
		{"!bug x", []string{"bug.Handle", dispatch}},
		{"!bug", []string{"bug.Handle", dispatch}},
		{"!tts x", []string{"tts.Handle", dispatch}},
		{"!git log", []string{"gitx.Handle", dispatch}},
		{"!ontyranny", []string{"ontyranny.Handle", dispatch}},
		{"!xkcd", []string{"xkcd.Handle", dispatch}},
		{"!track x", []string{"track.Handle", dispatch}},
		{"!piss", []string{"piss.Handle", dispatch}},
		{"!balance", []string{"handlers.Balance", dispatch}},
		{"!delete abc", []string{"handlers.DeleteUpload", dispatch}},
		{"!summarize", []string{"summarize.Handle", dispatch}},
		{"!wordle", []string{"wordle.Start", dispatch}},
		{"!wordle 6", []string{"wordle.Start", dispatch}},
		{"!topic x", []string{"goirc.registerHandlers.Handle.func1", dispatch}},
		{"!buy X 1", []string{"stock.HandleBuy", dispatch}},
		{"!sell X", []string{"stock.HandleSell", dispatch}},
		{"!sell X 2", []string{"stock.HandleSell", dispatch}},
		{"!portfolio", []string{"stock.HandlePortfolio", dispatch}},
		{"!mcp", []string{"mcp.Handle", dispatch}},
		{"!help", []string{"goirc.help", dispatch}},
		{"!foo bar", []string{dispatch}},

		// other patterns
		{"remind me 5m tea", []string{"handlers.RemindMe"}},
		{"tip", []string{"tip.Handle", lone}},
		{"date", []string{"ddate.Handle", lone}},
		{"tz", []string{"tz.Handle", lone}},
		{"$AAPL", []string{"stock.Handle"}},
		{",a note", []string{"handlers.CreateNote"}},
		{"bob: see you later", []string{deferred}},
		{"?bob", []string{"handlers.Seen"}},
		{`"a quote`, []string{"handlers.Quote"}},
		{"see https://example.com", []string{"goirc.registerHandlers.Link.func2"}},

		// lone words and bedtime
		{"crane", []string{lone}},
		{"night", []string{lone, "bedtime.Handle"}},
		{"good night all", []string{"bedtime.Handle"}},

		{"hello there", nil},
	} {
		t.Run(tc.message, func(t *testing.T) {
			var got []string
			for i, handler := range b.Handlers {
				if len(handler.Regexp().FindStringSubmatch(tc.message)) > 0 {
					if got == nil {
						covered[i] = true
					}
					got = append(got, handler.Name())
				}
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}

	for i, ok := range covered {
		if !ok {
			h := b.Handlers[i]
			t.Errorf("handler %d %s (%s) has no routing case where it is the first match", i, h.Regexp().String(), h.Name())
		}
	}
}
