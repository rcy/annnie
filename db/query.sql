-- name: InsertVisit :exec
insert into visits(session, note_id) values(?,?);

-- name: Link :one
select * from notes where id = ? and kind = 'link';

-- name: InsertNickWeatherRequest :exec
insert into nick_weather_requests(nick, query, city, country) values(?,?,?,?);

-- name: LastNickWeatherRequest :one
select * from nick_weather_requests where nick = ? order by created_at desc limit 1;

-- name: LastWeatherRequestByPrefix :one
select * from nick_weather_requests where city like ? || '%' order by created_at desc limit 1;

-- name: InsertNote :one
insert into notes(target, nick, kind, text, anon, og_title, og_description, og_image) values(?,?,?,?,?,?,?,?) returning *;

-- name: LastDaysNotes :many
select created_at, nick, text, kind from notes where created_at > datetime('now', '-1 day') order by created_at asc;

-- name: UnsentAnonymousNotes :many
select * from notes where anon = 1 and created_at <= ? and kind = ? and nick = target order by id asc limit 420;

-- name: UnsentAnonymousNotesAny :many
select * from notes where anon = 1 and created_at <= ? and nick = target order by id asc limit 420;

-- name: MarkAnonymousNoteDelivered :one
update notes set target = ?, created_at = current_timestamp where id = ? returning *;

-- name: YoutubeLinks :many
select * from notes where kind = 'link' and text like '%youtube.com%' or text like '%youtu.be%';

-- name: AllNotes :many
select * from notes where target != nick order by created_at desc limit 10000;

-- name: AllNickNotes :many
select * from notes where target != nick and nick = ? order by created_at desc limit 10000;

-- name: NotesBetween :many
select *
from notes
where
  created_at >= @start_at and created_at < @end_at
order by created_at asc;

-- name: NicksWithNoteCount :many
select nick, count(nick) as count from notes group by nick;

-- name: ChannelNick :one
select * from channel_nicks where present = ? and channel = ? and nick = ? collate nocase;

-- name: ChannelNotesSince :many
select * from notes where target = ? and created_at > ? order by created_at asc limit 69;

-- name: CreateGeneratedImage :one
insert into generated_images(filename, prompt, revised_prompt) values(?,?,?) returning *;

-- name: RandomHistoricalNote :one
-- A random note from the given month and day (MM-DD) in a year before the given year (YYYY).
select * from notes
where
  strftime('%m-%d', created_at) = cast(sqlc.arg(month_day) as text)
and
  strftime('%Y', created_at) < cast(sqlc.arg(year) as text)
order by random()
limit 1;

-- name: NoteByID :one
select * from notes where id = ?;

-- name: UpdateNoteTextByID :one
update notes set text = ? where id = ? returning *;

-- name: ListLinkNotesNeedingOG :many
select id, text from notes where kind = 'link' and og_title is null and og_description is null and og_image is null order by id desc;

-- name: ListYouTubeLinkNotes :many
select id, text, og_title, og_image from notes where kind = 'link' and (text like '%youtube.com%' or text like '%youtu.be%') order by id;

-- name: UpdateNoteOG :exec
update notes set og_title = @og_title, og_description = @og_description, og_image = @og_image where id = @id;

-- name: DeleteNoteByID :exec
delete from notes where id = ?;

-- name: NickBySession :one
select * from nick_sessions where session = ?;

-- name: CreateNickSession :exec
insert into nick_sessions(nick, session) values(?,?);

-- name: DeleteNickSessions :exec
delete from nick_sessions where nick = ?;

-- name: GeneratedImageByID :one
select * from generated_images where id = ?;

-- name: GeneratedImages :many
select * from generated_images order by created_at desc;

-- name: Notes :many
select * from notes where kind='note' order by created_at desc;

-- name: NonAnonNotes :many
select * from notes where kind='note' and nick != target order by created_at desc;

-- name: NotesAndQuotes :many
select * from notes where kind='note' or kind='quote' order by created_at desc;

-- name: CacheLoad :one
select * from cache where key = @key;

-- name: CacheStore :one
insert into cache(key, value) values(@key, @value) returning *;

-- name: CacheRemove :exec
delete from cache where key = @key;

-- name: LatestChannelLink :one
select * from notes where kind = 'link' and target = @target and anon = 0 order by id desc limit 1;

-- name: InsertFile :one
insert into files(nick,content) values (@nick, @content) returning *;

-- name: UpdateFileMime :exec
update files set mime = @mime where id = @id;

-- name: GetFile :one
select id, created_at, nick, content, mime from files where id = @id;

-- name: GetFileThumbnail :one
select thumbnail from files where id = @id;

-- name: UpdateFileThumbnail :exec
update files set thumbnail = @thumbnail where id = @id;

-- name: ListFiles :many
select id, created_at, nick, mime from files order by created_at desc limit @limit offset @offset;

-- name: DeleteFile :exec
delete from files where id = @id;

-- name: DeleteLinkNotesByText :exec
delete from notes where kind = 'link' and text = @text;

-- name: ListAllFiles :many
select id, created_at, nick, mime from files order by created_at desc;

-- name: ListAllNotes :many
select id, created_at, nick, text, kind, og_title, og_description, og_image from notes where kind in ('link', 'note', 'quote') and not (anon = 1 and nick = target) order by created_at desc;

-- name: ListFilesNeedingThumbnail :many
select id from files where thumbnail is null;

-- name: ListFilesNeedingMime :many
select id from files where mime is null;

-- name: UpdateNickTimezone :exec
update nick_timezones set tz = @tz where nick = @nick;

-- name: InsertNickTimezone :exec
insert into nick_timezones(tz, nick) values(@tz, @nick);

-- name: GetNickTimezone :one
select * from nick_timezones where nick = @nick;

-- name: ListConfigs :many
select * from configs order by key asc;

-- name: GetConfig :one
select * from configs where key = @key;

-- name: SetConfig :exec
insert into configs(key, value, nick) values(@key, @value, @nick)
on conflict(key) do update set value = excluded.value, nick = excluded.nick;

-- name: DeleteConfig :exec
delete from configs where key = @key;

-- name: InsertStockTransaction :one
-- lot_id is the BUY a SELL comes from, and null for every other verb.
insert into stock_transactions(nick, verb, symbol, amount_usd, shares, price, lot_id) values(?, ?, ?, ?, ?, ?, ?)
returning id;

-- name: NickStockTransactions :many
select * from stock_transactions where nick = ? order by created_at asc, id asc;

-- name: AllStockTransactions :many
select * from stock_transactions order by created_at desc, id desc;

-- name: UpsertPortfolioSnapshot :exec
insert into portfolio_snapshots(date, nick, value) values(?, ?, ?)
on conflict(date, nick) do update set value = excluded.value;

-- name: AllPortfolioSnapshots :many
select * from portfolio_snapshots order by date asc, nick asc;

-- name: DistinctStockNicks :many
select distinct nick from stock_transactions;

-- name: OnThisDayRun :one
select * from on_this_day where date = ?;

-- name: InsertOnThisDayRun :exec
insert into on_this_day(date, note_id) values(?, ?) on conflict(date) do nothing;

-- name: SetOnThisDayAmount :exec
update on_this_day set amount = ? where date = ? and amount is null;

-- name: SetOnThisDayTransaction :execrows
update on_this_day set stock_transaction_id = ? where date = ? and stock_transaction_id is null;

-- name: MarkOnThisDayPosted :exec
update on_this_day set posted_at = current_timestamp where date = ? and posted_at is null;

-- name: OnThisDayTransactionNotes :many
-- The note behind each on-this-day payout, keyed by its ledger row.
select d.stock_transaction_id, n.id as note_id, n.kind, n.text
from on_this_day d
join notes n on n.id = d.note_id
where d.stock_transaction_id is not null;

-- name: InsertTopic :one
insert into topics(nick, text) values(?, ?) returning *;
