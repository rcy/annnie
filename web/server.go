package web

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"goirc/bot"
	"goirc/db/model"
	"goirc/events"
	"goirc/handlers/annie"
	"goirc/handlers/stock"
	"goirc/handlers/xkcd"
	"goirc/image"
	"goirc/internal/idstr"
	"goirc/internal/responder"
	"goirc/internal/summary"
	"goirc/internal/uploads"
	db "goirc/model"
	appriver "goirc/river"
	"goirc/web/auth"
	"html/template"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gofrs/uuid/v5"
	"github.com/jmoiron/sqlx"
	"github.com/kkdai/youtube/v2"
	"github.com/rcy/evoke"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	. "maragu.dev/gomponents"      //nolint:staticcheck // gomponents DSL
	. "maragu.dev/gomponents/html" //nolint:staticcheck // gomponents DSL
)

//go:embed "templates/index.gohtml"
var indexTemplate string

//go:embed "templates/login.gohtml"
var loginTemplate string

//go:embed "templates/note.gohtml"
var noteTemplate string

//go:embed "templates/xkcd.gohtml"
var xkcdTemplate string

//go:embed "templates/rss.gohtml"
var rssTemplate string

//go:embed "templates/player.gohtml"
var playerTemplateContent string
var playerTemplate = template.Must(template.New("").Parse(playerTemplateContent))

//go:embed "templates/generatedimage.gohtml"
var generatedImageTemplateContent string
var generatedImageTemplate = template.Must(template.New("").Parse(generatedImageTemplateContent))

//go:embed "templates/generatedimages.gohtml"
var generatedImagesTemplateContent string
var generatedImagesTemplate = template.Must(template.New("").Parse(generatedImagesTemplateContent))

//go:embed "templates/stock_transactions.gohtml"
var stockTransactionsTemplateContent string

//go:embed "templates/readme.html"
var readmeHTML []byte

var pacific = func(name string) *time.Location {
	result, err := time.LoadLocation(name)
	if err != nil {
		log.Fatal(err)
	}
	return result
}("America/Vancouver")

const sessionCookieKey = "annie.session"

type code string

type oneTimeCode struct {
	session string
	nick    string
}

var codes = make(map[code]oneTimeCode)

func HandleAuth(params responder.Responder) error {
	if params.Nick() == params.Target() {
		params.Privmsgf(params.Nick(), "cannot !auth privately, do it in channel")
		return nil
	}
	var c = code(strings.Split(uuid.Must(uuid.NewV4()).String(), "-")[0])
	codes[c] = oneTimeCode{nick: params.Nick()}
	params.Privmsgf(params.Nick(), "hi %s, login with this link: %s/login/code/%s", params.Nick(), os.Getenv("ROOT_URL"), c)
	return nil
}

func HandleDeauth(params responder.Responder) error {
	q := model.New(db.DB.DB)

	err := q.DeleteNickSessions(context.Background(), params.Nick())
	if err != nil {
		return err
	}
	params.Privmsgf(params.Nick(), "%s: all your sessions have been destroyed on %s", params.Nick(), os.Getenv("ROOT_URL"))
	return nil
}

func Serve(db *sqlx.DB, b *bot.Bot, es *evoke.Service, riverClient *appriver.Client) {
	r := chi.NewRouter()
	r.Use(middleware.Logger)

	q := model.New(db.DB)

	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var value string
			c, err := r.Cookie(sessionCookieKey)
			if err != nil {
				value = uuid.Must(uuid.NewV7()).String()
				http.SetCookie(w, &http.Cookie{
					Name:     sessionCookieKey,
					Value:    value,
					Path:     "/",
					Secure:   true,
					HttpOnly: true,
					Expires:  time.Now().Add(time.Hour * 24 * 400),
				})
			} else {
				value = c.Value
			}

			ctx := context.WithValue(r.Context(), auth.SessionKey, value)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})

	r.Get("/.well-known/atproto-did", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("did:plc:okr63g275op4edte4fnmcqin"))
	})

	r.Get("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {})

	r.Get("/readme", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(readmeHTML)
	})

	r.Route("/login", func(r chi.Router) {
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			tmpl, err := template.New("").Parse(loginTemplate)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			err = tmpl.ExecuteTemplate(w, "promptNick", map[string]string{
				"botNick": b.Conn.GetNick(),
				"channel": b.Channel,
			})
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		})
		r.Post("/nick", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()

			nick := r.FormValue("nick")

			skey := r.Context().Value(auth.SessionKey).(string)

			var c = code(strings.Split(uuid.Must(uuid.NewV4()).String(), "-")[0])
			codes[c] = oneTimeCode{session: skey, nick: nick}

			_, err := q.ChannelNick(ctx, model.ChannelNickParams{Nick: nick, Channel: b.Channel, Present: true})
			if err != nil {
				http.Error(w, fmt.Sprintf("couldn't find %s in %s: %s", nick, b.Channel, err.Error()), http.StatusForbidden)
				return
			}

			b.Conn.Privmsgf(nick, "hi %s, login with this link: %s/login/code/%s", nick, os.Getenv("ROOT_URL"), c)

			tmpl, err := template.New("").Parse(loginTemplate)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			err = tmpl.ExecuteTemplate(w, "promptCode", map[string]string{
				"nick":    nick,
				"botNick": b.Conn.GetNick(),
				"channel": b.Channel,
			})
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		})
		r.Get("/code/{code}", func(w http.ResponseWriter, r *http.Request) {
			c := code(chi.URLParam(r, "code"))
			otc, ok := codes[c]
			if !ok {
				http.Error(w, "invalid code", http.StatusBadRequest)
				return
			}

			delete(codes, c)

			sess := r.Context().Value(auth.SessionKey).(string)

			err := q.CreateNickSession(r.Context(), model.CreateNickSessionParams{
				Session: sess,
				Nick:    otc.nick,
			})
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			cookie, err := r.Cookie(auth.FromCookieKey)
			if err != nil {
				http.Redirect(w, r, "/", http.StatusSeeOther)
				return
			}
			// expire "from" cookie
			http.SetCookie(w, &http.Cookie{
				Name:     auth.FromCookieKey,
				Value:    r.URL.Path,
				Path:     "/",
				Secure:   true,
				HttpOnly: true,
				Expires:  time.Unix(0, 0),
			})
			http.Redirect(w, r, cookie.Value, http.StatusSeeOther)
		})
	})

	r.Get("/{sqid}", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		sqid := chi.URLParam(r, "sqid")
		id, err := idstr.Decode(sqid)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		sess := r.Context().Value(auth.SessionKey).(string)
		m := model.New(db.DB)

		note, err := m.Link(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		err = m.InsertVisit(r.Context(), model.InsertVisitParams{Session: sess, NoteID: note.ID})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}

		http.Redirect(w, r, note.Text.String, http.StatusSeeOther)
	})

	r.Get("/vibe", func(w http.ResponseWriter, r *http.Request) {
		contentURL := r.FormValue("url")

		parsedURL, _ := url.Parse(contentURL)
		if parsedURL.Host != "gist.githubusercontent.com" {
			http.Error(w, "host not allowed", http.StatusBadRequest)
			return
		}

		resp, err := http.Get(parsedURL.String())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		defer resp.Body.Close()
		bytes, err := io.ReadAll(resp.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(bytes)
	})

	r.Group(func(r chi.Router) {
		r.Use(auth.NewService(q).Middleware)

		r.Handle("/river/*", riverClient.UIHandler())

		r.Post("/snarf-timezone", func(w http.ResponseWriter, r *http.Request) {
			nick, ok := r.Context().Value(auth.NickKey).(string)
			if ok {
				clientTimezone := r.Header.Get("X-Timezone")

				nickTimezone, err := q.GetNickTimezone(r.Context(), nick)
				if errors.Is(err, sql.ErrNoRows) {
					err = q.InsertNickTimezone(r.Context(), model.InsertNickTimezoneParams{
						Tz:   clientTimezone,
						Nick: nick,
					})
					if err != nil {
						http.Error(w, err.Error(), http.StatusInternalServerError)
						return
					}
				}
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}

				if nickTimezone.Tz != clientTimezone {
					err = q.UpdateNickTimezone(r.Context(), model.UpdateNickTimezoneParams{
						Tz:   clientTimezone,
						Nick: nick,
					})
					if err != nil {
						http.Error(w, err.Error(), http.StatusInternalServerError)
						return
					}
				}
			}
		})

		r.Get("/snapshot.db", func(w http.ResponseWriter, r *http.Request) {
			_ = os.Remove("/tmp/snapshot.db")
			if _, err := db.Exec(`vacuum into '/tmp/snapshot.db'`); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			http.ServeFile(w, r, "/tmp/snapshot.db")
		})

		r.Get("/configs", func(w http.ResponseWriter, r *http.Request) {
			configs, err := q.ListConfigs(r.Context())
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			_ = Table(
				THead(Tr(Th(Text("Key")), Th(Text("Nick")), Th(Text("Value")))),
				TBody(
					Map(configs, func(c model.Config) Node {
						return Tr(
							Td(A(Href("/configs/"+c.Key), Text(c.Key))),
							Td(Text(c.Nick)),
							Td(Text(c.Value)),
						)
					}),
				),
			).Render(w)
		})

		r.Get("/configs/{key}", func(w http.ResponseWriter, r *http.Request) {
			key := chi.URLParam(r, "key")
			cfg, err := q.GetConfig(r.Context(), key)
			if errors.Is(err, sql.ErrNoRows) {
				http.NotFound(w, r)
				return
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			_ = HTML(
				Body(
					El("h1", Text(cfg.Key)),
					El("pre", Text(cfg.Value)),
				),
			).Render(w)
		})

		r.Get("/events", func(w http.ResponseWriter, r *http.Request) {
			eventList, err := es.LoadAllEvents(true)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			_ = Table(TBody(
				Map(eventList, func(event evoke.Event) Node {
					if event.EventType == evoke.EventTypeOf(events.PrivateMessageReceived{}) ||
						event.EventType == evoke.EventTypeOf(events.PrivateMessageSent{}) {
						return nil
					}

					return Tr(Style("white-space: nowrap"),
						Td(Text(event.CreatedAt.Local().Format(time.DateOnly))),
						Td(Text(event.CreatedAt.Local().Format(time.TimeOnly))),
						Td(Text(event.EventType)),
						Td(Text(event.AggregateType)),
						Td(Text(event.AggregateID)),
						Td(Text(string(event.EventData))))
				}))).Render(w)
		})

		funcMap := template.FuncMap{
			"time": func(t time.Time) string {
				return t.In(pacific).Format("2006-01-02 15:04:05")
			},
		}

		r.Get("/old", func(w http.ResponseWriter, r *http.Request) {
			nick := r.URL.Query().Get("nick")

			notes, err := getNotes(r.Context(), q, nick)
			if err != nil {
				log.Fatal(err)
			}

			nicks, err := q.NicksWithNoteCount(r.Context())
			if err != nil {
				log.Fatal(err)
			}

			tmpl, err := template.New("name").Funcs(funcMap).Parse(indexTemplate)
			if err != nil {
				log.Fatal("error parsing template")
			}

			out := new(bytes.Buffer)
			err = tmpl.Execute(out, map[string]any{
				"nicks": nicks,
				"notes": notes,
			})
			if err != nil {
				log.Fatal("error executing template on data")
			}

			_, _ = w.Write(out.Bytes())
		})

		r.Get("/note/{id}", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()

			id, _ := strconv.Atoi(chi.URLParam(r, "id"))

			note, err := q.NoteByID(ctx, int64(id))
			if errors.Is(err, sql.ErrNoRows) {
				http.NotFound(w, r)
				return
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			tmpl, err := template.New("name").Funcs(funcMap).Parse(noteTemplate)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			err = tmpl.Execute(w, map[string]any{
				"note": note,
			})
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		})

		r.Post("/note/{id}", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			nick := r.Context().Value(auth.NickKey).(string)

			id, _ := strconv.Atoi(chi.URLParam(r, "id"))
			text := r.FormValue("text")

			note, err := q.NoteByID(ctx, int64(id))
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			if text == "" {
				err := q.DeleteNoteByID(ctx, int64(id))
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				b.Conn.Privmsgf(b.Channel, "%s deleted note %d (was: %s)", nick, id, note.Text.String)
			} else {
				_, err := q.UpdateNoteTextByID(ctx, model.UpdateNoteTextByIDParams{
					ID:   int64(id),
					Text: sql.NullString{String: text, Valid: true},
				})
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				b.Conn.Privmsgf(b.Channel, "%s edited note %d: (was: %s)", nick, id, note.Text.String)
			}

			http.Redirect(w, r, r.URL.String(), http.StatusSeeOther)
		})

		r.Get("/xkcd/{id}", func(w http.ResponseWriter, r *http.Request) {
			id, err := strconv.Atoi(chi.URLParam(r, "id"))
			if err != nil {
				http.Error(w, "invalid comic number", http.StatusBadRequest)
				return
			}

			comic, err := xkcd.FetchComic(id)
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}

			tmpl, err := template.New("name").Parse(xkcdTemplate)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			err = tmpl.Execute(w, comic)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		})

		r.Get("/rss.xml", func(w http.ResponseWriter, r *http.Request) {
			nick := r.URL.Query().Get("nick")

			notes, err := getNotes(r.Context(), q, nick)
			if err != nil {
				log.Fatal(err)
			}

			tmpl, err := template.New("name").Parse(rssTemplate)
			if err != nil {
				log.Fatal("error parsing template")
			}

			out := new(bytes.Buffer)
			err = tmpl.Execute(out, map[string]any{
				"notes": notes,
			})
			if err != nil {
				log.Fatal("error executing template on data")
			}

			_, _ = w.Write(out.Bytes())
		})

		r.Get("/player", func(w http.ResponseWriter, r *http.Request) {
			youtubeLinks, err := q.YoutubeLinks(r.Context())
			if err != nil {
				log.Fatal("could not select links")
			}

			var videoIDs []string
			for _, link := range youtubeLinks {
				id, err := youtube.ExtractVideoID(link.Text.String)
				if err != nil {
					log.Fatalf("error extracting video id %s", link.Text.String)
				}
				videoIDs = append(videoIDs, id)
			}

			out := new(bytes.Buffer)
			err = playerTemplate.Execute(out, map[string]any{"VideoIDs": videoIDs})
			if err != nil {
				log.Fatalf("error executing template: %s", err)
			}

			_, _ = w.Write(out.Bytes())
		})

		r.Get("/system/{kind}", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			kind := chi.URLParam(r, "kind")
			q := model.New(db.DB)

			override, err := annie.GetSystemOverride(ctx)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			prompt, err := annie.BuildSystemPrompt(ctx, q, kind, override)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if prompt == "" {
				http.Error(w, "unknown kind: "+kind, http.StatusNotFound)
				return
			}

			kinds := []string{"statement", "question", "pleasantry"}
			_ = HTML(
				Head(El("style", Raw("body{font-family:monospace;padding:1em} nav{margin-bottom:1em} nav a{margin-right:1em} nav a.active{color:inherit;text-decoration:none;opacity:0.5} pre{white-space:pre-wrap}"))),
				Body(
					El("h1", Text("annnie system prompt")),
					El("pre", Text(annie.RoutingPrompt)),
					El("nav", Group(Map(kinds, func(k string) Node {
						if k == kind {
							return A(Href("/system/"+k), Attr("class", "active"), Text(k))
						}
						return A(Href("/system/"+k), Text(k))
					}))),
					El("pre", Text(prompt)),
				),
			).Render(w)
		})

		r.Get("/week", func(w http.ResponseWriter, r *http.Request) {
			start := summary.WeekStart(time.Now().AddDate(0, 0, -7), pacific)
			http.Redirect(w, r, "/week/"+start.Format(time.DateOnly), http.StatusSeeOther)
		})

		r.Get("/week/{date}", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			q := model.New(db.DB)

			date, err := time.ParseInLocation(time.DateOnly, chi.URLParam(r, "date"), pacific)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			start := summary.WeekStart(date, pacific)
			end := start.Add(time.Hour * 24 * 7)
			if end.After(time.Now().In(pacific)) {
				_, _ = w.Write([]byte("not yet"))
				return
			}

			s := summary.New(q, start, end)
			b, err := s.DBCache(ctx, q, s.WeeklyNewsletter)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			_, _ = w.Write(b)
		})

		uploader := uploads.NewUploader(q, db.DB, b)
		r.Get("/uploads/success/{id}", uploader.SuccessHandler)
		r.Get("/uploads/{id}/thumb", uploader.ThumbnailHandler)
		r.Get("/uploads/{id}", uploader.FileHandler)
		r.Get("/uploads", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/", http.StatusSeeOther)
		})
		r.Get("/", uploader.GetHandler)
		r.Post("/uploads", uploader.PostHandler)

		r.Get("/stocks", func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/stonks", http.StatusSeeOther)
		})

		r.Get("/stonks", func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			q := model.New(db.DB)
			nickFilter := r.URL.Query().Get("nick")
			var lotFilter int64 // 0 for every lot
			if s := r.URL.Query().Get("lot"); s != "" {
				var err error
				lotFilter, err = strconv.ParseInt(s, 10, 64)
				if err != nil || lotFilter <= 0 {
					http.Error(w, "bad lot: "+s, http.StatusBadRequest)
					return
				}
			}

			// Fetch snapshots for chart
			snapshots, err := q.AllPortfolioSnapshots(ctx)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			type chartPoint struct {
				Date  string  `json:"date"`
				Value float64 `json:"value"`
			}
			chartData := map[string][]chartPoint{}
			for _, s := range snapshots {
				chartData[s.Nick] = append(chartData[s.Nick], chartPoint{Date: s.Date, Value: s.Value})
			}
			chartJSON, _ := json.Marshal(chartData)

			// Fetch transactions for table
			var txns []model.StockTransaction
			if nickFilter != "" {
				txns, err = q.NickStockTransactions(ctx, nickFilter)
				// Reverse to descending for table
				for i, j := 0, len(txns)-1; i < j; i, j = i+1, j-1 {
					txns[i], txns[j] = txns[j], txns[i]
				}
			} else {
				txns, err = q.AllStockTransactions(ctx)
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}

			// The on-this-day note behind each payout, by ledger row id.
			noteRows, err := q.OnThisDayTransactionNotes(ctx)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			// Pointers, so that a missing entry is nil and the template's "with" skips it.
			notes := map[int64]*model.OnThisDayTransactionNotesRow{}
			for i := range noteRows {
				notes[noteRows[i].StockTransactionID.Int64] = &noteRows[i]
			}

			// The gain or loss on each sale. Pointers, as above, so that a gain
			// of exactly $0 still shows; a struct, because templates follow a
			// pointer to a field but won't compare or format a *float64.
			type gainCell struct{ Amount float64 }
			gains := map[int64]*gainCell{}
			for id, gain := range stock.RealizedGains(txns) {
				gains[id] = &gainCell{Amount: gain}
			}

			// Show only one lot's buy and sells, if asked. This comes after the
			// gains, which need the lot's buy.
			if lotFilter != 0 {
				var inLot []model.StockTransaction
				for _, t := range txns {
					if stock.LotOf(t) == lotFilter {
						inLot = append(inLot, t)
					}
				}
				txns = inLot
			}

			tmpl, err := template.New("").Funcs(template.FuncMap{
				"time": func(t time.Time) string {
					return t.In(pacific).Format("2006-01-02 15:04")
				},
				"safeJS": func(s string) template.JS {
					return template.JS(s)
				},
				"abs": math.Abs,
				"lot": stock.LotOf,
			}).Parse(stockTransactionsTemplateContent)
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			err = tmpl.Execute(w, map[string]any{
				"transactions": txns,
				"notes":        notes,
				"gains":        gains,
				"nick":         nickFilter,
				"lot":          lotFilter,
				"chartJSON":    string(chartJSON),
			})
			if err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		})
	})

	backfiller := uploads.NewUploader(q, db.DB, b)
	r.Get("/backfill", backfiller.BackfillStatusHandler)
	r.Post("/backfill", backfiller.BackfillHandler)
	r.Post("/backfill-mime", backfiller.BackfillMimeHandler)
	r.Post("/backfill-og", backfiller.BackfillOGHandler)

	r.Get("/generated_images/{id}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/i/"+chi.URLParam(r, "id"), http.StatusSeeOther)
	})

	r.Get("/i", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		q := model.New(db.DB)
		images, err := q.GeneratedImages(ctx)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		err = generatedImagesTemplate.Execute(w, map[string]any{
			"images": images,
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	})

	r.Get("/i/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		q := model.New(db.DB)
		id, _ := strconv.Atoi(chi.URLParam(r, "id"))
		image, err := q.GeneratedImageByID(ctx, int64(id))
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		err = generatedImageTemplate.Execute(w, map[string]any{
			"image":            image,
			"absoluteImageURL": fmt.Sprintf("%s/images/%d.png", os.Getenv("ROOT_URL"), image.ID),
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	})

	fs := http.FileServer(http.Dir(image.ImageFileBase))
	r.Handle("/images/*",
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%.0f", (time.Hour*24*365).Seconds()))
			http.StripPrefix("/images/", fs).ServeHTTP(w, r)
		}),
	)

	addr := ":" + os.Getenv("PORT")
	log.Printf("web server listening on %s", addr)
	err := http.ListenAndServe(addr, r)
	if err != nil {
		log.Fatal(err)
	}
}

func getNotes(ctx context.Context, q *model.Queries, nick string) ([]model.Note, error) {
	if nick == "" {
		return q.AllNotes(ctx)
	}
	return q.AllNickNotes(ctx, sql.NullString{String: nick, Valid: true})
}
