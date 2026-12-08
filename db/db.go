package db

import (
	"fmt"
	"goirc/internal/lots"
	"log"

	"github.com/BurntSushi/migration"
	"github.com/jmoiron/sqlx"

	_ "modernc.org/sqlite"
)

func Open(dbfile string) *sqlx.DB {
	log.Printf("Opening db: %s", dbfile)

	migrations := []migration.Migrator{
		func(tx migration.LimitedTx) error {
			_, err := tx.Exec(`create table if not exists notes(created_at text, nick text, text text)`)
			return err
		},
		func(tx migration.LimitedTx) error {
			_, err := tx.Exec(`create table if not exists links(created_at text, nick text, text text)`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: adding kind column to notes")
			_, err := tx.Exec(`alter table notes add column kind string not null default "note"`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: adding laters table")
			_, err := tx.Exec(`create table laters(created_at text, nick text, target text, message text, sent boolean default false)`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: adding channel_nicks table")
			_, err := tx.Exec(`create table channel_nicks(channel text not null, nick text not null, present bool not null default false)`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add unique constrant to channel_nicks table")

			// delete duplicates, keeping oldest records
			_, err := tx.Exec(`delete from channel_nicks where rowid not in (select min(rowid) from channel_nicks group by nick, channel)`)
			if err != nil {
				return err
			}

			// add unique constraint
			_, err = tx.Exec(`create unique index channel_nick_unique_index on channel_nicks(channel, nick)`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add primary key to notes")
			_, err := tx.Exec(`
pragma foreign_key = off;

alter table notes rename to old_notes;

create table notes(
  id INTEGER not null primary key,
  created_at datetime not null default current_timestamp,
  nick text,
  text text,
  kind string not null default "note"
);

insert into notes select rowid, * from old_notes;

drop table old_notes;

pragma foreign_key = on;
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add seen table")
			_, err := tx.Exec(`
create table seen_by(
  created_at datetime not null default current_timestamp,
  note_id references notes not null,
  nick text not null
);`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add updated_at to channel_nicks")
			_, err := tx.Exec(`alter table channel_nicks add column updated_at text`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: transactions table")
			_, err := tx.Exec(`
create table transactions(
  created_at datetime not null default current_timestamp,
  nick text not null,
  verb text not null,
  symbol text not null,
  shares number not null,
  price number not null
);`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: reminders table")
			_, err := tx.Exec(`
create table reminders(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  nick text not null,
  remind_at datetime not null,
  what text not null
);`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: revs table")
			_, err := tx.Exec(`
create table revs(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  sha text not null
);`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add target to notes")
			_, err := tx.Exec(`
alter table notes add column target string not null default "";
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: drop transactions")
			_, err := tx.Exec(`drop table transactions;`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: drop seen_by")
			_, err := tx.Exec(`drop table seen_by;`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: fix notes.kind")
			_, err := tx.Exec(`
alter table notes add column kindx text not null default 'note';
update notes set kindx = kind;
alter table notes drop column kind;
alter table notes rename column kindx to kind;
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: fix notes.kind")
			_, err := tx.Exec(`
alter table notes add column targetx text not null default '';
update notes set targetx = target;
alter table notes drop column target;
alter table notes rename column targetx to target;
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: create visits")
			_, err := tx.Exec(`
create table visits(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  session text not null,
  note_id integer references notes not null
);
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: create nick_weather_requests")
			_, err := tx.Exec(`
create table nick_weather_requests(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  nick text not null,
  query text not null,
  city text not null,
  country text not null
);
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: fix channel_nicks.updated_at")
			_, err := tx.Exec(`
drop index channel_nick_unique_index;

create table new_channel_nicks(
  channel text not null,
  nick text not null,
  present bool not null default false,
  updated_at datetime not null
);
create unique index channel_nick_unique_index on new_channel_nicks(channel, nick);

insert into new_channel_nicks select * from channel_nicks;
drop table channel_nicks;
alter table new_channel_nicks rename to channel_nicks;
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add anon to notes")
			_, err := tx.Exec(`
alter table notes add column anon bool not null default false;
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add generated_images table")
			_, err := tx.Exec(`
create table generated_images(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  filename text not null,
  prompt text not null,
  revised_prompt text not null
);
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add nick_sessions table")
			_, err := tx.Exec(`
create table nick_sessions(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  nick text not null,
  session text not null
);
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add bedtimes table")
			_, err := tx.Exec(`
create table bedtimes(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  nick text not null,
  message text
);
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add future messages")
			_, err := tx.Exec(`
create table future_messages(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  kind text not null
);
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add cache")
			_, err := tx.Exec(`
create table cache(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  key text not null,
  value text not null
);
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add files")
			_, err := tx.Exec(`
create table files(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  nick text not null,
  content blob not null
);
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add nick_timezones")
			_, err := tx.Exec(`
create table nick_timezones(
  nick text not null primary key,
  tz text not null
);
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add thumbnail to files")
			_, err := tx.Exec(`alter table files add column thumbnail blob`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add configs")
			_, err := tx.Exec(`
create table configs(
  key text not null primary key,
  value text not null,
  nick text not null
);
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add mime to files")
			_, err := tx.Exec(`alter table files add column mime text`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add covering index for files listing")
			_, err := tx.Exec(`create index idx_files_listing on files(created_at desc, id, nick, mime)`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add og columns to notes")
			_, err := tx.Exec(`
alter table notes add column og_title text;
alter table notes add column og_description text;
alter table notes add column og_image text;
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add piss_levels table")
			_, err := tx.Exec(`
create table piss_levels(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  level integer not null
);
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add stock_transactions table")
			_, err := tx.Exec(`
create table stock_transactions(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  nick text not null,
  verb text not null,
  symbol text not null,
  amount_usd real not null,
  shares real not null,
  price real not null
);
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add portfolio_snapshots table")
			_, err := tx.Exec(`
create table portfolio_snapshots(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  date text not null,
  nick text not null,
  value real not null,
  unique(date, nick)
);
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add on_this_day table")
			_, err := tx.Exec(`
create table on_this_day(
  date text not null primary key,
  note_id integer references notes,
  amount real,
  credited_at datetime,
  posted_at datetime
);
`)
			return err
		},
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: link on_this_day to its stock transaction")
			_, err := tx.Exec(`
alter table on_this_day add column stock_transaction_id integer references stock_transactions;

-- credited_at and the ledger row's created_at were set in the same
-- transaction, so they match to within a second.
update on_this_day set stock_transaction_id = (
  select t.id from stock_transactions t
  where (t.verb = 'CREDIT' and t.amount_usd = on_this_day.amount
      or t.verb = 'DEBIT' and t.amount_usd = -on_this_day.amount)
    and abs(julianday(t.created_at) - julianday(on_this_day.credited_at)) * 86400 <= 1
  order by t.id
  limit 1
)
where credited_at is not null;

create unique index on_this_day_stock_transaction_id on on_this_day(stock_transaction_id);

alter table on_this_day drop column credited_at;
`)
			return err
		},
		linkSellsToLots,
		func(tx migration.LimitedTx) error {
			log.Println("MIGRATE: add topics table")
			_, err := tx.Exec(`
create table topics(
  id integer not null primary key,
  created_at datetime not null default current_timestamp,
  nick text not null,
  text text not null
);
`)
			return err
		},
	}

	db, err := migration.Open("sqlite", dbfile, migrations)
	if err != nil {
		log.Fatalf("MIGRATION: %v", err)
	}

	for _, pragma := range []string{
		"PRAGMA journal_mode = WAL",
		"PRAGMA busy_timeout = 5000",
	} {
		if _, err := db.Exec(pragma); err != nil {
			log.Fatalf("pragma: %v", err)
		}
	}

	return sqlx.NewDb(db, "sqlite")
}

// linkSellsToLots adds stock_transactions.lot_id, the BUY a SELL came from,
// and fills it in for existing sells. It replays each nick's buys and sells in
// order, taking each sell from the oldest buys first, as positions were
// valued before. A sell that spans several buys is split into one row per
// buy: the original row keeps the first part, and new rows with the same time
// and price hold the rest.
func linkSellsToLots(tx migration.LimitedTx) error {
	log.Println("MIGRATE: link sells to the buys they came from")
	if _, err := tx.Exec(`alter table stock_transactions add column lot_id integer references stock_transactions`); err != nil {
		return err
	}

	type row struct {
		id                    int64
		nick, verb, symbol    string
		amount, shares, price float64
	}
	rs, err := tx.Query(`select id, nick, verb, symbol, amount_usd, shares, price from stock_transactions where verb in ('BUY', 'SELL') order by created_at, id`)
	if err != nil {
		return err
	}
	var rows []row
	for rs.Next() {
		var r row
		if err := rs.Scan(&r.id, &r.nick, &r.verb, &r.symbol, &r.amount, &r.shares, &r.price); err != nil {
			_ = rs.Close()
			return err
		}
		rows = append(rows, r)
	}
	if err := rs.Close(); err != nil {
		return err
	}

	open := map[string][]lots.Lot{} // by nick and symbol, oldest first
	for _, r := range rows {
		key := r.nick + "\x00" + r.symbol
		if r.verb == "BUY" {
			open[key] = append(open[key], lots.Lot{ID: r.id, Shares: r.shares})
			continue
		}

		takes, short := lots.Allocate(open[key], r.shares)
		if len(takes) == 0 {
			log.Printf("MIGRATE: sell %d of %s by %s has no buy to come from; leaving it unlinked", r.id, r.symbol, r.nick)
			continue
		}
		if short > 0 {
			log.Printf("MIGRATE: sell %d of %s by %s is %g shares more than was held; adding them to its last part", r.id, r.symbol, r.nick, short)
			takes[len(takes)-1].Shares += short
		}

		amounts := lots.Amounts(takes, r.amount)
		for i, take := range takes {
			amount := amounts[i]
			if i == 0 {
				_, err = tx.Exec(`update stock_transactions set lot_id = ?, shares = ?, amount_usd = ? where id = ?`, take.LotID, take.Shares, amount, r.id)
			} else {
				// Copy created_at in SQL: a round trip through Go would change
				// its text format, and times are ordered as text.
				_, err = tx.Exec(`insert into stock_transactions(created_at, nick, verb, symbol, amount_usd, shares, price, lot_id)
select created_at, nick, verb, symbol, ?, ?, price, ? from stock_transactions where id = ?`,
					amount, take.Shares, take.LotID, r.id)
			}
			if err != nil {
				return fmt.Errorf("sell %d: %w", r.id, err)
			}
		}

		// Take the sold shares out of the open lots.
		taken := map[int64]float64{}
		for _, take := range takes {
			taken[take.LotID] += take.Shares
		}
		for i := range open[key] {
			open[key][i].Shares -= taken[open[key][i].ID]
		}
	}
	return nil
}
