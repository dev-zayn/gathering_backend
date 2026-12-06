# The console's last pages (M8)

The contract for what M8 adds to the admin console (`web/console`) and the
routes under it (`/v1/admin/*`, admin scope, the HttpOnly console cookie),
and for the two things the app must understand because of them: a room
**closed from the console**, and an **announcement** in the inbox. The
platform builds the routes and the pages; the app builds its two parts.
When they disagree this file decides; when it is wrong it is fixed here
first.

Every route here follows the console's existing rules: the admin session,
the per-operation metadata (`authn.ScopeKey` `admin` on every route, and
`authn.RoleKey` `admin` on every change, as the registry's and the players'
changes have it: an `operator` reads; `authn.PermKey` is a game token's
permission and opens nothing here), the audit log for every change, the
API's one error body. An audit line is written as every audit line is: on
the log's own pool, after the change has committed and before the answer;
a failed write is logged, never refused. Names below are operation ids.

## Rooms

### `admin-rooms`: `GET /v1/admin/rooms?status=&game=&cursor=&limit=`

The rooms, newest first (`created_at` descending, then id), a page at a
time (`next_cursor` opaque, null on the last page; `limit` 1 to 100,
default 50).

- `status`: `open` (the default: `lobby` and `playing`), `lobby`,
  `playing`, `ended`, or `all`. `game`: one game's rooms.
- An item: `{id, code, game: {id, name, icon}, status, round, visibility,
  host: {id, nickname, handle}, members, connected, created_at,
  started_at, ended_at, end_reason}`. `members` counts the current
  members; `connected` those with a live socket (presence, as a Member's
  `connected`).
- The answer also carries `live: {lobby, playing}`, the open rooms by
  status across the platform, whatever the filters.
- The answer is `{items: [Item], next_cursor, live}`. Refusals, all at once
  as 422 `invalid_fields`: `status: unknown`, `limit: 1_to_100`, `cursor:
  invalid` (anything that is not a cursor this route handed out). A `game`
  with no rooms is an empty page, not a refusal.

### `admin-room`: `GET /v1/admin/rooms/{room}`

One room for the console: the list item's fields, plus `members` as the
list (`{id, nickname, handle, role, seat, connected, joined_at}`, by
seat), `config` (the room block), `results` (the latest round's, as the
Room has them) and `events` (its last 50 `logs.room_events`, newest first:
`{at, event, player, detail}`, `player` the player's id, null where nobody
was: the clock, an empty room, the console). 404 `not_found` for no such
room (a room deleted a day after its end is gone from here; its results are
not).

### `admin-room-close`: `POST /v1/admin/rooms/{room}/close`

Closes an open room for good, as if its host had ended it, with one
difference: the reason is **`admin`**, and nobody is named.

- 404 `not_found` (no such room), 409 `room_closed` (it has ended).
- A round under way is finished by the close, as every end does
  (docs/ROOMS.md "Rounds": its results are the game's when its server
  wrote this round's, else none; the console sends no scores).
- `end_reason: "admin"`; the `ended` frame carries `by: null`, `reason:
  "admin"`, `round`, `results`; every socket closes with 4004, as on any
  end. The room event is `ended`, with nobody as its player and detail
  `{reason: "admin", admin: <admin id>, round}` (`round` as every `ended`
  event carries it since rounds); the audit log gains `room.closed` in the
  `rooms` area, subject the room's id, detail `{code, game, round}`.
- Answers 200 with the room as `admin-room` shows it.

`admin` joins the end reasons (`host`, `empty`, `idle`, `timeout`) in
docs/ROOMS.md, the Room's `end_reason` enum and the console's words.

## Announcements

An announcement is a notification from the platform to many players at
once: kind **`system`** (reserved in docs/FRIENDS.md since M6), no actor,
no game of its own (so no game's rate limit counts it).

### Storage (migration `00012_announcements.sql`)

```sql
announcements(
  id varchar(24) PRIMARY KEY,          -- ann_ + 16
  admin_id varchar(24) NOT NULL REFERENCES admins(id),
  audience jsonb NOT NULL,             -- as sent: {kind, players?, game?}
  title text NOT NULL,
  body text NOT NULL DEFAULT '',
  game_id varchar(64) REFERENCES games(id),   -- the game the row opens, if any
  reach integer NOT NULL,              -- how many players it was written for
  created_at timestamptz NOT NULL
)
INDEX announcements_recent ON announcements(created_at DESC, id)
```

### `admin-notify`: `POST /v1/admin/notifications`

Body `{audience, title, body?, game?, dry_run?}`.

- `audience` is one of:
  - `{kind: "all"}`: every player who is not disabled;
  - `{kind: "game", game: <id>}`: every player, not disabled, who has the
    game in their library (has opened it);
  - `{kind: "players", players: [<id or @handle>, …]}`: those players, at
    most 500, unknown or disabled ones skipped. A ref shaped like a player
    id is read as one; anything else is a handle, its `@` optional and its
    case ignored. A player named twice (by id and by handle) is written
    once.
- `title` 1 to 60 characters, `body` at most 240 (both trimmed, counted in
  characters), `game` an optional game id the row opens (its store page in
  the app; the game must be registered, in any listing).
- Refusals, all at once as 422 `invalid_fields`: `title: required` /
  `too_long`, `body: too_long`, `audience: required` (no audience, or one
  with no kind), `audience.kind: unknown`, `audience.game: not_found` (none
  named, or no such game), `audience.players: required` / `up_to_500`,
  `game: not_found`. A `players` audience that resolves to nobody is
  `audience.players: nobody`. An `all` or `game` audience that reaches
  nobody is not refused: the console's confirmation shows the 0 first.
- `dry_run: true` writes nothing and answers 200 `{reach: N}`: the number
  the send would reach, for the console's confirmation. It refuses what a
  send would refuse.
- Otherwise it writes, in one transaction, the `announcements` row and one
  `notifications` row per recipient (`kind: "system"`, `title`, `body`,
  `deep_link: ""`, `data: {announcement: <id>, game?: <id>}`, `actor`
  null, `game_id` null, key `announcement:<id>`); then the audit row
  `notification.sent` in the `players` area (subject the announcement id,
  detail `{audience: <kind>, reach}`), and answers 201 `{id, reach}`.
  `reach` is the rows written, which may differ from a dry run's a moment
  before. Once committed, each row is pushed to its recipient's phones
  (docs/PUSH.md).

### `admin-announcements`: `GET /v1/admin/notifications?cursor=&limit=`

The announcements sent, newest first (`created_at` descending, then id), a
page at a time: `{items: [Announcement], next_cursor}`, `next_cursor`
opaque and null on the last page, `limit` 1 to 100, default 50 (422
`invalid_fields`: `limit: 1_to_100`, `cursor: invalid`). An Announcement is
`{id, title, body, game: {id, name} | null, audience, reach, admin: {id,
name}, created_at}`, `audience` as it was sent.

## The dashboard and the players

- `admin-dashboard` gains `rooms: {lobby, playing, today}` (open rooms by
  status; rooms made since midnight UTC) and `rounds_today` (rounds
  started since midnight UTC, counted from the `started` room events, which
  outlive the rooms), beside what it answers already (`rooms_live` stays:
  `lobby` + `playing`). The first page draws them with the players and
  games it shows now.
- A player in the console (`GET /v1/admin/players/{player}`) gains
  `friends` (accepted friendships), `rounds` (results rows: rounds
  played), `room` (the open room they are in, `{id, code}`, or null) and
  `bio` (other players read it on the card, so a report may be about it).
- The list (`GET /v1/admin/players?q=&limit=`) is the console's own, not
  the players' search: with nothing typed it is everybody, the newest
  first; with a handle's start, those handles in order. Switched-off
  players are in both, since the console is where they are switched back
  on (2026-10-25; it was the players' search, which answers nobody for an
  empty box and hides the switched off).
- A row in the list and a player's record carry `email` (2026-12-01): the
  address their Google or Apple sign-in gave (docs/SSO.md), from the newest
  of their identities that has one; left out when there is none (a phone
  player, an Apple player, a Google player not seen since). The console
  shows it in its own column and on the record. Nothing searches by it.
- A row and a record also carry `last_signed_in_at` (2026-12-01): when their
  newest session began, which is their last sign-in by a code, Google or
  Apple, or their signup; null when they have none. Sessions outlive a sign
  out (revoked, not deleted), so it stays. A session lasts 90 days
  refreshing, so it can be weeks old for a player who plays daily: the
  console shows it as "Last login" beside "Last seen" (`last_seen_at`,
  moved by every sign-in and every refresh, so within the hour of their last
  use; since 2026-12-01 a signup sets it too, where it was empty until the
  first refresh).
- A row and a record also carry (2026-12-02) `signs_in_with`, how the player
  gets in: `phone` when they have a number, then each provider they have
  an identity with (`google`, `apple`) in the order they were linked; empty
  for a deleted account. And `open_reports`, how many open reports name them
  (docs/REPORTS.md). The console shows the first as a tag beside the name and
  the second as a red count in its own column, which, like the record's,
  leads to the Reports page filtered to them (`/reports?player=<id>`).

### Switching a player off

`admin-player-disable`, `POST /v1/admin/players/{player}/disable`, and
`admin-player-enable`, `POST /v1/admin/players/{player}/enable`, role
`admin`, answer 204, or 404 `not_found` for nobody or a deleted account
(`biz.Switch`, 2026-11-05; until then the switch only set the flag, and a
switched-off player kept their session for up to an hour and their games'
tokens until they expired).

- **Off**, in one transaction under the player's row lock: `disabled`
  true, every session revoked, the player's `game_tokens` (a game's refresh
  tokens) and unspent `oauth_codes` deleted. After the commit: each
  session's tokens and each game's tokens for the player (every game with a
  refresh token or on their shelf) cleared from the whitelist, so an access
  token is refused at its next use; the player taken out of every open room
  as by their own leave (the room hears `left`, a host's room passes to the
  next seat or ends `empty`, their socket closes 4003 `left`); presence
  cleared; the audit line `player.disabled` in area `players` (actor the
  admin, subject the player, detail `{sessions, rooms}`). A failure after the
  commit is logged; the player stays off. Switching off a player already off
  ends anything since, and writes no second line.
- What follows from the flag, as before: sign-in, a provider's sign-in and
  a refresh answer 403 `player_disabled` / 401, the player is left out of
  every search, card and list, pushes skip them, a game's renewal is
  `invalid_grant`. Their library, friendships, results and tournament seats
  stay; a tournament match they cannot play goes the way any absence does.
- **On**: `disabled` false and the audit line `player.enabled`; nothing they
  held comes back, so their next sign-in is a new session, and a game's
  server signs them in again from their next launch. On a player already
  on, nothing is written.
- A room ticket a game's server already holds (signed, verified offline
  through the JWKS) lives out its ten minutes (`TOKEN_ROOM_TTL`): the
  platform cannot reach it.

### A player's blocks

2026-11-22 (docs/FRIENDS.md has what a block does). Many players blocking
one is worth an admin's look; a block made by mistake, or by someone who has
no app any more, is an admin's to lift.

- `admin-player-blocks`, `GET /v1/admin/players/{player}/blocks`, scope
  `admin`: 200 `{blocked: [BlockRow], blocked_by: [BlockRow]}`, both newest
  first: who this player blocked, and who blocked them. A BlockRow is
  `{id, nickname, handle, avatar, disabled, blocked_at}`; switched-off
  players are in both lists, marked. 404 `not_found` for nobody or a deleted
  account (whose blocks went with it).
- `admin-player-unblock`, `DELETE /v1/admin/players/{player}/blocks/{blocked}`,
  role `admin`: lifts `{player}`'s block of `{blocked}`, as the player's own
  unblock does (nothing restored, nobody told). 204, also when there was no
  such block (as the player's own unblock). 404 `not_found` when `{player}`
  is nobody or a deleted account. The audit line `block.lifted` in area
  `players` (actor the admin, subject `{player}`, detail `{blocked}`), only
  when a block went. To lift a block made against a player, the console
  calls it with the two the other way round.

### Editing a player

2026-12-06 (the user's ask: change a player's details from the console). A
name, a handle or a bio another player reported, a language set by mistake:
an admin changes what the player could change themselves.

- `admin-player-edit`, `PATCH /v1/admin/players/{player}`, role `admin`
  (`players.Profiles.Moderate`). The body has any of `nickname`, `handle`,
  `bio`, `avatar` and `language`; a field left out is left alone. The rules
  are the player's own (`me-update`): a nickname is 2 to 20 characters once
  trimmed; a handle 3 to 20 of `a–z`, `0–9` and `_`, lowercased first; a bio
  at most 120 characters once trimmed (empty clears it); a picture is a
  bundled avatar's id; the language `ar` or `en`.
- Two differences from the player's own edit. The handle has no cooldown,
  and `handle_changed_at` is not touched: the player's own allowance is
  neither spent nor started again. `avatar` may be empty, which is the
  default picture (a player's own edit cannot set it).
- 200 with the player's record, as `admin-player` answers it. Refused, in
  this order: 404 `not_found` for nobody or a deleted account; 422
  `invalid_fields` with every problem at once (`nickname: 2_to_20`,
  `handle: letters_digits_underscore_3_to_20`, `bio: too_long`,
  `avatar: unknown`, `language: unknown`); 409 `handle_taken` when another
  player has the handle (the unique index decides when two race for it). A
  switched-off player may be edited; a value that does not change is no
  change.
- In one transaction under the player's row lock, writing only the columns
  that change, and `updated_at`. After the commit, the audit line
  `player.edited` in area `players` (actor the admin, subject the player,
  detail `{<field>: {from, to}}` for each field that changed, so the log
  keeps what an admin took away); nothing written when nothing changed.
- Nobody is told. The app reads the record again at its next `/v1/me` (every
  return to the foreground); a card, a friends list, a leaderboard and a
  room's members read the row, so they show the change at their next read.
  What a game was already given (a launch's context, a room's frames sent
  before) stays as it was.
- The phone and the email are not edited here: the phone is a way in,
  proven by a code, and the email is what the player's Google sign-in said
  (docs/SSO.md).

## Signing in with the console's password

For a team with no identity provider (2026-10-25):
`admin-session-password`, `POST /v1/admin/session/password`, body
`{name, password}`. `CONSOLE_PASSWORD_HASH` is the bcrypt hash of the one
password; without it the route is 404. The right password is an admin
session (role `admin`) in the same cookie a provider sign-in sets, for the
admin whose subject is `password:` + the name lowercased, so the same name
is the same admin and the activity log shows who did what. Refused, in
this order: no Origin or another one 403 `bad_origin`; no password set 404
`not_found`; 422 `invalid_fields` with every problem at once, `name:
required / too_long` (120 characters) and `password: required`, which
counts no try; more than 20 tries in 15 minutes, everybody's counted
together and right ones too, 429 `too_many_requests` before the hash is
asked; the wrong password 401 `wrong_password`, written nowhere but a log
line. The console
shows the form when built with `VITE_PASSWORD_SIGNIN=true`, and only the
ways in a build has.

## The console's pages

Restyled as the console already is (internal; neutral). Every page reads
and writes through the routes above, says every refusal in words, and
works at a laptop's width and at a phone's.

- **Rooms** (`/rooms`): the live counts at the top; the list with filters
  (status, game); a row opens the room: its members and who is connected,
  its config, the latest round's results, its recent events, and
  "Close the room" behind a confirmation that says the players will be
  sent out.
- **Notifications** (`/notifications`): a form (audience: everyone, a
  game's players, or chosen players by @handle; title; body; an optional
  game to open), a preview of the row as the app draws it, a confirmation
  that names the reach (from `dry_run`) before sending; under it, the
  announcements sent.
- **Dashboard** and **Players** show the new numbers. A player's record
  shows "Blocked" and "Blocked by" (their counts, then each player with the
  date, a switched-off one marked) and "Unblock" on each row behind a
  confirmation that names the two players. Its "Edit" (2026-12-06) turns
  the record into a form (nickname, @handle, bio, picture, language) that
  sends only what changed; both keys are disabled without the admin role.
- **Tournaments** (`/tournaments`, 2026-10-22, docs/TOURNAMENTS.md "The
  console"): every tournament with filters (status, game); "New official
  tournament" (public, no organizer, an optional start time); a row opens
  the tournament: its entrants, its bracket by stage or its league's table,
  and, behind confirmations, start, cancel, finish (a league) and award (a
  ready match). Its audit area is `tournaments`.
- **Publishers and Review** (2026-11-23, docs/PUBLISHERS.md): "Publishers"
  (`/publishers`) lists the studios' accounts; "Add a publisher" answers a
  one-time sign-in link to copy and send (`/setup#<token>`, made from the
  console's own address); a publisher's page has its games, edit, a new
  link, and switching it off. "Review" (`/review`) is the queue, the
  oldest waiting first, with filters; a build's page (`/builds/{build}`)
  shows what its manifest asks for beside the live game, the store copy and
  pictures it would carry, the publisher's notes, the game's codes and "A
  code for me", and approve or ask for changes. The Games list and a game's
  page name a publisher's game's owner and its version on the way, and a
  publisher's unpublished game has no "Publish to the store" here: it is
  published by its studio once approved.
- **The publisher's side**: the same console, signed in on the card's
  "Publisher" switch with an email and a password, shows "My games" and
  "Account" only (docs/PUBLISHERS.md "The publisher's routes").

## The app

- **Closed from the console.** A room that ends with reason `admin` sends
  the player back to the hub with its own notice: "سكّرت الإدارة الغرفة"
  (English: "The room was closed by Gathering"), like the other ways the
  platform closes a room. The results, if the round had any, are kept as
  for any end.
- **Announcements in the inbox.** A `system` row draws with the platform's
  mark instead of a player's avatar or a game's icon, the title and the
  body in full (up to the body's 240 characters, wrapped), and its time.
  Tapping it marks it read and, when `data.game` names a game, opens that
  game's store page; otherwise it only marks it read. A game the store no
  longer lists is a quiet toast ("هاللعبة ما موجودة هسه").

## Proofs

- Platform: the rules' tests (the list's filters, paging and counts; the
  detail; a close of a lobby and of a round under way, the `ended` frame
  and the sockets closing, the refusals; every audience, the limits, the
  dry run, the write and its audit row, disabled players skipped; the
  dashboard's and the player's new numbers), the e2e sweep (a console
  close seen by a member's socket as `ended` reason `admin`; an
  announcement to chosen players landing in their inbox), and screenshots
  of the new pages from a headless browser.
- App: the `admin` notice, a `system` row drawn and followed (with and
  without a game), their words in both languages.
