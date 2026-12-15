package piss

import (
	"context"
	"fmt"
	"log"
	"math"

	"goirc/internal/responder"
	"goirc/model"
	"goirc/pubsub"

	"github.com/rcy/gopiss"
)

// getTankLevel fetches the tank level; tests replace it.
var getTankLevel = gopiss.GetISSUrineTankLevel

func Handle(params responder.Responder) error {
	level, err := getTankLevel()
	if err != nil {
		return fmt.Errorf("couldn't get piss tank level: %w", err)
	}

	params.Privmsgf(params.Target(), "%s: the iss urine tank level is at %.0f%%", params.Nick(), level)
	return nil
}

// StartWatcher connects to the ISS urine tank telemetry and publishes
// the integer tank level via pubsub on each change.
func StartWatcher(ctx context.Context) {
	ch, err := gopiss.WatchISSUrineTankLevel(ctx)
	if err != nil {
		log.Printf("piss watcher: %v", err)
		return
	}

	var lastIntLevel int

	for level := range ch {
		currentInt := int(math.Floor(level))
		if currentInt != lastIntLevel {
			pubsub.Publish("piss", currentInt)
			lastIntLevel = currentInt

			_, err := model.DB.Exec(`INSERT INTO piss_levels(level) VALUES (?)`, currentInt)
			if err != nil {
				log.Printf("piss watcher: recording level: %v", err)
			}
		}
	}
	log.Printf("piss watcher: died")
}
