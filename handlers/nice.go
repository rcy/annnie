package handlers

import (
	"goirc/internal/responder"
	"time"
)

// niceDelay is how long Nice waits before replying. Tests shorten it.
var niceDelay = 10 * time.Second

func Nice(params responder.Responder) error {
	delay := niceDelay
	go func() {
		time.Sleep(delay)
		params.Privmsgf(params.Target(), "%s: nice", params.Nick())
	}()

	return nil
}
