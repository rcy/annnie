// Package summarize implements !summarize, which summarizes the most recent
// link posted in the channel.
package summarize

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"goirc/db/model"
	"goirc/internal/ai"
	"goirc/internal/responder"
	db "goirc/model"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const (
	maxReply     = 400
	maxPageText  = 20000   // characters of page text sent to the model
	maxPageBytes = 5 << 20 // bytes read from the page
)

func Handle(params responder.Responder) error {
	ctx := params.Context()
	q := model.New(db.DB.DB)
	slog.Info("summarize: start", "nick", params.Nick(), "target", params.Target())

	note, err := q.LatestChannelLink(ctx, params.Target())
	if errors.Is(err, sql.ErrNoRows) {
		slog.Info("summarize: no link found", "target", params.Target())
		params.Privmsgf(params.Target(), "%s: no links posted here yet", params.Nick())
		return nil
	}
	if err != nil {
		return fmt.Errorf("LatestChannelLink: %w", err)
	}
	url := note.Text.String
	slog.Info("summarize: latest link", "note", note.ID, "url", url, "posted_by", note.Nick.String)

	start := time.Now()
	title, text, err := fetchText(ctx, url)
	if err != nil {
		slog.Warn("summarize: fetch failed", "url", url, "err", err, "took", time.Since(start))
		return fmt.Errorf("fetch %s: %w", url, err)
	}
	slog.Info("summarize: fetched", "title", title, "chars", len([]rune(text)), "took", time.Since(start))
	if text == "" {
		// fall back to the page's preview data, if any
		text = strings.TrimSpace(note.OgTitle.String + "\n" + note.OgDescription.String)
		slog.Info("summarize: no page text, using preview data", "chars", len([]rune(text)))
	}
	if text == "" {
		params.Privmsgf(params.Target(), "%s: couldn't find any text to summarize at %s", params.Nick(), url)
		return nil
	}

	start = time.Now()
	slog.Info("summarize: asking AI")
	summary, err := ai.Complete(ctx, ai.Params{
		SystemPrompt: "Summarize the web page below in 1 or 2 sentences, under 350 characters. " +
			"Say what it is about and its main point. Plain text only: no markdown, no preamble like 'this page'.",
		UserPrompt: fmt.Sprintf("URL: %s\nTitle: %s\n\n%s", url, title, text),
	})
	if err != nil {
		slog.Warn("summarize: AI failed", "err", err, "took", time.Since(start))
		return err
	}
	reply := truncate(oneLine(summary), maxReply)
	slog.Info("summarize: posting", "chars", len([]rune(reply)), "took", time.Since(start), "reply", reply)

	params.Privmsgf(params.Target(), "%s", reply)
	return nil
}

// fetchText loads url and returns its title and readable text. Pages that
// aren't HTML or plain text return no text.
func fetchText(ctx context.Context, url string) (string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		return "", "", fmt.Errorf("status %d", resp.StatusCode)
	}

	body := io.LimitReader(resp.Body, maxPageBytes)
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	slog.Info("summarize: response", "status", resp.StatusCode, "type", mediaType)
	switch mediaType {
	case "text/plain":
		b, err := io.ReadAll(body)
		if err != nil {
			return "", "", err
		}
		return "", truncate(string(b), maxPageText), nil
	case "text/html", "application/xhtml+xml", "":
	default:
		return "", "", nil
	}

	doc, err := goquery.NewDocumentFromReader(body)
	if err != nil {
		return "", "", err
	}
	title := strings.TrimSpace(doc.Find("title").First().Text())
	if og, ok := doc.Find(`meta[property="og:title"]`).Attr("content"); ok && og != "" {
		title = og
	}

	doc.Find("script, style, noscript, svg, nav, header, footer, aside, form, iframe").Remove()
	root := doc.Find("article").First()
	if root.Length() == 0 {
		root = doc.Find("main").First()
	}
	if root.Length() == 0 {
		root = doc.Find("body")
	}
	text := strings.Join(strings.Fields(root.Text()), " ")
	if text == "" {
		if desc, ok := doc.Find(`meta[property="og:description"], meta[name="description"]`).First().Attr("content"); ok {
			text = desc
		}
	}
	return title, truncate(text, maxPageText), nil
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// truncate shortens s to at most n characters, ending in an ellipsis if cut.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
