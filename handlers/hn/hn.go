package hn

import (
	"encoding/json"
	"fmt"
	"goirc/internal/responder"
	"math/rand"
	"net/http"
)

// apiBaseURL is the Hacker News API root; tests point it at a fake server.
var apiBaseURL = "https://hacker-news.firebaseio.com/v0"

func Handle(params responder.Responder) error {
	resp, err := http.Get(apiBaseURL + "/beststories.json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	ids := []int{}

	err = json.NewDecoder(resp.Body).Decode(&ids)
	if err != nil {
		return err
	}

	id := ids[rand.Intn(30)]

	resp, err = http.Get(apiBaseURL + fmt.Sprintf("/item/%d.json", id))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var item struct {
		Title string `json:"title"`
		URL   string `json:"url"`
	}
	err = json.NewDecoder(resp.Body).Decode(&item)
	if err != nil {
		return err
	}
	params.Privmsgf(params.Target(), "%s", item.Title)

	return nil
}
