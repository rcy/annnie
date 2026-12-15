package weather

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	db "goirc/db/model"
	"goirc/internal/responder/respondertest"
	"goirc/model"
)

const (
	weatherPattern     = `^!weather (.*)$`
	weatherBarePattern = `^!weather$`
	forecastPattern    = `^!f (.*)$`
	wfPattern          = `^!wf (.*)$`
	xweatherPattern    = `^!xweather (.+)$`
)

const chicagoWeather = "-6.8°C (feels like -11.2°C), snow, mist, 1.1mm pcpn over last hour, visibility 2.0km, wind 9 kph wsw"

// fakeAPI serves h in place of the OpenWeatherMap API until the test ends.
func fakeAPI(t *testing.T, h http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(h)
	old := apiBaseURL
	apiBaseURL = srv.URL
	t.Cleanup(func() {
		apiBaseURL = old
		srv.Close()
	})
	return srv
}

// requests records the queries the fake OpenWeatherMap received.
type requests struct {
	mu   sync.Mutex
	urls []*http.Request
}

func (r *requests) add(req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.urls = append(r.urls, req)
}

func (r *requests) all() []*http.Request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]*http.Request(nil), r.urls...)
}

// fakeOWM serves /weather from testdata/<q>.json (404 if missing) and
// /forecast from the Chicago forecast fixture, or 404 if forecast404 is set.
func fakeOWM(t *testing.T, forecast404 bool) *requests {
	t.Helper()
	reqs := &requests{}
	fakeAPI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqs.add(r)
		var file string
		switch r.URL.Path {
		case "/weather":
			file = "testdata/" + strings.ToLower(r.URL.Query().Get("q")) + ".json"
		case "/forecast":
			if forecast404 {
				http.NotFound(w, r)
				return
			}
			file = "testdata/chicago,us,forecast.json"
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
			return
		}
		body, err := os.ReadFile(file)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	return reqs
}

// setup clears weather requests and sets a dummy API key. IQAIR_API_KEY is
// emptied so the AQI lookup fails fast and is left out of the output.
func setup(t *testing.T) {
	t.Helper()
	respondertest.ResetTables(t, model.DB, "nick_weather_requests")
	t.Setenv("OPENWEATHERMAP_API_KEY", "dummy")
	t.Setenv("IQAIR_API_KEY", "")
}

func lastRequest(t *testing.T, nick string) db.NickWeatherRequest {
	t.Helper()
	last, err := db.New(model.DB).LastNickWeatherRequest(context.Background(), nick)
	if err != nil {
		t.Fatal(err)
	}
	return last
}

func countRequests(t *testing.T) int {
	t.Helper()
	var n int
	if err := model.DB.Get(&n, "select count(*) from nick_weather_requests"); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestHandle(t *testing.T) {
	setup(t)
	reqs := fakeOWM(t, false)

	r := respondertest.Run(t, Handle, "rcy", "#test", "!weather chicago,us", weatherPattern)

	r.AssertTexts(t, "Chicago, United States today: "+chicagoWeather)
	if n := countRequests(t); n != 1 {
		t.Errorf("got %d weather request rows, want 1", n)
	}
	if last := lastRequest(t, "rcy"); last.City != "Chicago" || last.Country != "US" || last.Query != "chicago,us" {
		t.Errorf("row = %+v, want Chicago, US for chicago,us", last)
	}
	got := reqs.all()
	if len(got) != 1 {
		t.Fatalf("got %d requests, want 1", len(got))
	}
	q := got[0].URL.Query()
	if q.Get("appid") != "dummy" || q.Get("units") != "metric" {
		t.Errorf("query = %v, want appid=dummy and units=metric", q)
	}
}

func TestHandleRemembersLastQuery(t *testing.T) {
	setup(t)
	reqs := fakeOWM(t, false)

	respondertest.Run(t, Handle, "rcy", "#test", "!weather chicago,us", weatherPattern)
	r := respondertest.Run(t, Handle, "rcy", "#test", "!weather", weatherBarePattern)

	r.AssertTexts(t, "Chicago, United States today: "+chicagoWeather)
	got := reqs.all()
	if len(got) != 2 {
		t.Fatalf("got %d requests, want 2", len(got))
	}
	if q := got[1].URL.Query().Get("q"); strings.ToLower(q) != "chicago,us" {
		t.Errorf("second query q = %q, want chicago,us", q)
	}
}

func TestHandleNoPreviousStation(t *testing.T) {
	setup(t)
	reqs := fakeOWM(t, false)

	r := respondertest.New(t, "rcy", "#test", "!weather", weatherBarePattern)
	err := Handle(r)
	if err == nil || err.Error() != "no previous weather station to report on" {
		t.Errorf("err = %v, want no previous weather station", err)
	}
	r.AssertNothingSent(t)
	if n := len(reqs.all()); n != 0 {
		t.Errorf("got %d requests, want 0", n)
	}
}

func TestHandleCityNotFound(t *testing.T) {
	setup(t)
	fakeOWM(t, false)

	r := respondertest.New(t, "rcy", "#test", "!weather atlantis", weatherPattern)
	err := Handle(r)
	if err == nil || err.Error() != "city not found" {
		t.Errorf("err = %v, want city not found", err)
	}
	r.AssertNothingSent(t)
	if n := countRequests(t); n != 0 {
		t.Errorf("got %d weather request rows, want 0", n)
	}
}

func TestHandleMissingKey(t *testing.T) {
	setup(t)
	t.Setenv("OPENWEATHERMAP_API_KEY", "")
	fakeOWM(t, false)

	r := respondertest.New(t, "rcy", "#test", "!weather chicago,us", weatherPattern)
	err := Handle(r)
	if err == nil || err.Error() != "bad api key" {
		t.Errorf("err = %v, want bad api key", err)
	}
	r.AssertNothingSent(t)
}

const chicagoForecast = "Chicago, United States forecast: Boo 4/4, Pun 4/3, Pri 6/1, Set 5/1, Swe 5/2"

func TestHandleForecast(t *testing.T) {
	setup(t)
	fakeOWM(t, false)

	r := respondertest.Run(t, HandleForecast, "rcy", "#test", "!f chicago,us", forecastPattern)

	r.AssertTexts(t, chicagoForecast)
}

func TestHandleForecastNotFound(t *testing.T) {
	setup(t)
	fakeOWM(t, true)

	r := respondertest.New(t, "rcy", "#test", "!f chicago,us", forecastPattern)
	err := HandleForecast(r)
	if err == nil || err.Error() != "location not found" {
		t.Errorf("err = %v, want location not found", err)
	}
	r.AssertNothingSent(t)
}

func TestHandleWeatherForecast(t *testing.T) {
	setup(t)
	fakeOWM(t, false)

	r := respondertest.Run(t, HandleWeatherForecast, "rcy", "#test", "!wf chicago,us", wfPattern)

	r.AssertTexts(t, "Chicago, United States today: "+chicagoWeather, chicagoForecast)
}

func TestXHandle(t *testing.T) {
	setup(t)
	fakeOWM(t, false)
	body, err := os.ReadFile("testdata/chicago,us.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(body) <= 420 {
		t.Fatalf("fixture is %d bytes, want more than 420", len(body))
	}

	r := respondertest.Run(t, XHandle, "rcy", "#test", "!xweather chicago,us", xweatherPattern)

	var want []string
	for rest := body; len(rest) > 0; {
		n := min(420, len(rest))
		want = append(want, string(rest[:n]))
		rest = rest[n:]
	}
	r.AssertTexts(t, want...)
	if got := strings.Join(r.Texts(), ""); got != string(body) {
		t.Errorf("joined messages differ from the raw body")
	}
}

func TestXHandleNotFound(t *testing.T) {
	setup(t)
	fakeOWM(t, false)

	r := respondertest.New(t, "rcy", "#test", "!xweather atlantis", xweatherPattern)
	err := XHandle(r)
	if err == nil || err.Error() != "city not found" {
		t.Errorf("err = %v, want city not found", err)
	}
	r.AssertNothingSent(t)
}
