package mlb

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"goirc/internal/responder/respondertest"
)

// fakeFangraphs serves h in place of fangraphs until the test ends. Each call
// starts a new server on its own port, so fetch.Get's URL-keyed cache never
// carries responses between tests.
func fakeFangraphs(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	old := fangraphsBaseURL
	fangraphsBaseURL = srv.URL
	t.Cleanup(func() {
		fangraphsBaseURL = old
		srv.Close()
	})
	return srv
}

func team(abb, league string, wsWin float64) Team {
	return Team{AbbName: abb, League: league, EndData: TeamEndData{WsWin: wsWin}}
}

// servePlayoffOdds checks the request is for the playoff odds endpoint and
// serves teams as JSON.
func servePlayoffOdds(t *testing.T, teams []Team, requests *int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests != nil {
			*requests++
		}
		if r.URL.Path != "/api/playoff-odds/odds" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		if r.URL.Query().Get("dateEnd") == "" {
			t.Errorf("request %q has no dateEnd", r.URL)
		}
		_ = json.NewEncoder(w).Encode(teams)
	})
}

func thirtyTeams() []Team {
	var teams []Team
	for i := range 15 {
		teams = append(teams,
			team(fmt.Sprintf("A%02d", i), "AL", float64(i)/100),
			team(fmt.Sprintf("N%02d", i), "NL", float64(i)/200))
	}
	return teams
}

func TestFetchTeams(t *testing.T) {
	fakeFangraphs(t, servePlayoffOdds(t, thirtyTeams(), nil))

	teams, err := fetchTeams()
	if err != nil {
		t.Fatal(err)
	}
	if len(teams) != 30 {
		t.Fatalf("got %d teams, want 30", len(teams))
	}
	for i := 1; i < len(teams); i++ {
		if teams[i-1].EndData.WsWin < teams[i].EndData.WsWin {
			t.Errorf("teams not sorted by WsWin descending at %d: %v then %v",
				i, teams[i-1].EndData.WsWin, teams[i].EndData.WsWin)
		}
	}
}

func TestFetchLeagueTeams(t *testing.T) {
	fakeFangraphs(t, servePlayoffOdds(t, thirtyTeams(), nil))

	for _, league := range []string{"AL", "NL"} {
		t.Run(league, func(t *testing.T) {
			teams, err := fetchLeagueTeams(league)
			if err != nil {
				t.Fatal(err)
			}
			if len(teams) != 15 {
				t.Errorf("expected 15 teams, got %d", len(teams))
			}
			for _, tm := range teams {
				if tm.League != league {
					t.Errorf("team %s is in %s, want %s", tm.AbbName, tm.League, league)
				}
			}
		})
	}
}

func TestPlayoffOdds(t *testing.T) {
	var requests int
	fakeFangraphs(t, servePlayoffOdds(t, []Team{
		team("BOS", "AL", 0.10),
		team("TOR", "AL", 0),
		team("NYY", "AL", 0.30),
		team("SDP", "NL", 0.05),
		team("LAD", "NL", 0.25),
	}, &requests))

	r := respondertest.Run(t, PlayoffOdds, "rcy", "#test", "!odds", `^!odds`)

	r.AssertTexts(t, "AL: NYY:30% BOS:10%", "NL: LAD:25% SDP:5%")
	// The NL lookup reuses the AL response from fetch.Get's cache.
	if requests != 1 {
		t.Errorf("got %d requests, want 1", requests)
	}
}

func TestPlayoffOddsUpstreamError(t *testing.T) {
	fakeFangraphs(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}))

	r := respondertest.New(t, "rcy", "#test", "!odds", `^!odds`)
	if err := PlayoffOdds(r); err == nil {
		t.Error("PlayoffOdds returned nil error, want a decode error")
	}
	r.AssertNothingSent(t)
}

func TestGameOdds(t *testing.T) {
	var g Game
	g.Schedule.AwayTeamName = "Away"
	g.Schedule.HomeTeamName = "Home"
	g.Scores.AwayScore = 3
	g.Scores.HomeScore = 2
	g.Scores.LiveWEAway = 0.25
	g.Scores.LiveWEHome = 0.75
	g.Scores.Outs = 1
	g.Scores.Ih = "Top"
	g.Scores.Inning = 7
	g.Scores.Has1B = 1
	g.Scores.Has3B = 1

	fakeFangraphs(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/scores/most-recent" {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode([]Game{g})
	}))

	r := respondertest.Run(t, GameOdds, "rcy", "#test", "!godds", `^!godds`)
	r.AssertTexts(t, "Away 3 [25%], Home 2 [75%], 1 out Top 7 <.>")
}

func TestGameOddsUpstreamError(t *testing.T) {
	fakeFangraphs(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "internal error", http.StatusInternalServerError)
	}))

	r := respondertest.New(t, "rcy", "#test", "!godds", `^!godds`)
	if err := GameOdds(r); err == nil {
		t.Error("GameOdds returned nil error, want a decode error")
	}
	r.AssertNothingSent(t)
}
