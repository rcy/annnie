package og

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// YouTube serves its "confirm you're not a bot" page, with no Open Graph tags,
// to requests from datacenter IPs like the production server's. Its oEmbed
// endpoint still answers there, so video links are looked up through it.

var videoIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{11}$`)

// IsYouTubeVideo reports whether rawURL is a YouTube video link, which Fetch
// looks up through oEmbed.
func IsYouTubeVideo(rawURL string) bool {
	return youtubeVideoID(rawURL) != ""
}

// youtubeVideoID returns the video ID for a YouTube video link, or "" if
// rawURL isn't one (channels, playlists, and other sites).
func youtubeVideoID(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	segments := strings.Split(strings.Trim(u.Path, "/"), "/")

	var id string
	switch host {
	case "youtu.be":
		id = segments[0]
	case "youtube.com", "m.youtube.com", "music.youtube.com":
		switch segments[0] {
		case "watch":
			id = u.Query().Get("v")
		case "shorts", "live", "embed":
			if len(segments) > 1 {
				id = segments[1]
			}
		}
	}

	if !videoIDPattern.MatchString(id) {
		return ""
	}
	return id
}

type youtubeOEmbed struct {
	Title        string `json:"title"`
	AuthorName   string `json:"author_name"`
	ThumbnailURL string `json:"thumbnail_url"`
}

// fetchYouTube looks up a video through YouTube's oEmbed endpoint. oEmbed has
// no description, so the channel name is used instead.
func fetchYouTube(ctx context.Context, videoID string) (Data, error) {
	v := url.Values{}
	v.Set("url", "https://www.youtube.com/watch?v="+videoID)
	v.Set("format", "json")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://www.youtube.com/oembed?"+v.Encode(), nil)
	if err != nil {
		return Data{}, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return Data{}, err
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode >= 400 && resp.StatusCode < 500:
		// Private, deleted, or not embeddable: retrying won't help.
		return Data{}, fmt.Errorf("youtube oembed %s: %s: %w", videoID, resp.Status, ErrNoTags)
	default:
		return Data{}, fmt.Errorf("youtube oembed %s: %s", videoID, resp.Status)
	}

	var o youtubeOEmbed
	if err := json.NewDecoder(resp.Body).Decode(&o); err != nil {
		return Data{}, fmt.Errorf("youtube oembed %s: decode: %w", videoID, err)
	}

	nullStr := func(s string) sql.NullString {
		return sql.NullString{String: s, Valid: s != ""}
	}
	data := Data{
		Title:       nullStr(o.Title),
		Description: nullStr(o.AuthorName),
		Image:       nullStr(o.ThumbnailURL),
	}
	if !data.Title.Valid && !data.Image.Valid {
		return Data{}, ErrNoTags
	}
	return data, nil
}
