package ddate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"goirc/db/model"
	"goirc/internal/responder"
	db "goirc/model"
	"time"

	"github.com/rcy/disco"
)

// clock returns the current time. Tests replace it to get fixed output.
var clock = time.Now

func Handle(params responder.Responder) error {
	location, err := getNickLocation(context.TODO(), params.Nick())
	if err != nil {
		return fmt.Errorf("getNickLocation: %w", err)
	}
	now := clock().In(location)
	str := disco.FromTime(now).Format(true)

	params.Privmsgf(params.Target(), "%s", str)

	return nil
}

func getNickLocation(ctx context.Context, nick string) (*time.Location, error) {
	q := model.New(db.DB.DB)
	nickTimezone, err := q.GetNickTimezone(ctx, nick)
	var tz string
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			tz = "America/Vancouver"
		} else {
			return nil, fmt.Errorf("GetNickTimezone: %w", err)
		}
	} else {
		tz = nickTimezone.Tz
	}
	location, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("LoadLocation: %w", err)
	}
	return location, nil
}
