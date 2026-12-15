package movie

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"goirc/internal/responder/respondertest"
	"goirc/internal/tmdb"
)

const pattern = `^!movie (.+)$`

// fakeTMDB serves h in place of the TMDB API until the test ends.
func fakeTMDB(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	t.Setenv("TMDB_API_KEY", "dummy")
	srv := httptest.NewServer(h)
	old := tmdb.BaseURL
	tmdb.BaseURL = srv.URL
	t.Cleanup(func() {
		tmdb.BaseURL = old
		srv.Close()
	})
	return srv
}

const matrixSearch = `{"results":[{"id":603,"title":"The Matrix","release_date":"1999-03-31","vote_average":8.7,"overview":"  A hacker learns the truth.  "}]}`

const matrixCredits = `{
  "cast": [
    {"name":"Keanu Reeves","character":"Neo","order":0},
    {"name":"Laurence Fishburne","character":"Morpheus","order":1},
    {"name":"Carrie-Anne Moss","character":"Trinity","order":2},
    {"name":"Hugo Weaving","character":"Agent Smith","order":3},
    {"name":"Joe Pantoliano","character":"Cypher","order":4},
    {"name":"Gloria Foster","character":"Oracle","order":5}
  ],
  "crew": [
    {"name":"Bill Pope","job":"Director of Photography"},
    {"name":"Lana Wachowski","job":"Director"},
    {"name":"Lilly Wachowski","job":"Writer"}
  ]
}`

func searchHandler(t *testing.T, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if got := q.Get("query"); got != "the matrix" {
			t.Errorf("query = %q, want %q", got, "the matrix")
		}
		if got := q.Get("year"); got != "1999" {
			t.Errorf("year = %q, want 1999", got)
		}
		if got := q.Get("api_key"); got != "dummy" {
			t.Errorf("api_key = %q, want dummy", got)
		}
		_, _ = w.Write([]byte(body))
	}
}

func TestHandle(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/search/movie", searchHandler(t, matrixSearch))
	mux.HandleFunc("/movie/603/credits", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(matrixCredits))
	})
	fakeTMDB(t, mux)

	r := respondertest.Run(t, Handle, "rcy", "#test", "!movie the matrix 1999", pattern)
	r.AssertTexts(t, "The Matrix (1999) ★ 8.7 — A hacker learns the truth."+
		" | Cast: Keanu Reeves as Neo, Laurence Fishburne as Morpheus, Carrie-Anne Moss as Trinity, Hugo Weaving as Agent Smith, Joe Pantoliano as Cypher"+
		" | Lana Wachowski (Director), Lilly Wachowski (Writer)")
}

func TestHandleCreditsError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/search/movie", searchHandler(t, matrixSearch))
	mux.HandleFunc("/movie/603/credits", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	fakeTMDB(t, mux)

	r := respondertest.Run(t, Handle, "rcy", "#test", "!movie the matrix 1999", pattern)
	r.AssertTexts(t, "The Matrix (1999) ★ 8.7 — A hacker learns the truth.")
}

func TestHandleNoResults(t *testing.T) {
	fakeTMDB(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))

	r := respondertest.Run(t, Handle, "rcy", "#test", "!movie zzz", pattern)
	r.AssertTexts(t, `no results for "zzz"`)
}

func TestHandleSearchError(t *testing.T) {
	fakeTMDB(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))

	r := respondertest.New(t, "rcy", "#test", "!movie zzz", pattern)
	err := Handle(r)
	if err == nil || !strings.Contains(err.Error(), "status 500") {
		t.Errorf("Handle error = %v, want one mentioning status 500", err)
	}
	r.AssertNothingSent(t)
}
