# CLAUDE.md

Guidance for Claude Code in this repository.

## Project overview

**Gathering** (گعدة) is the platform behind the minigame super app: one
phone sign-in, a player profile, friends and presence, the game registry and
library, rooms with a realtime relay, results and the inbox. Go, in
`backend/`; a React admin console in `web/console`; developer docs in
`web/docs`. Modelled on `../../super_gini-space/super-gini` (read-only reference) but a separate
product with its own brand: `scripts/brand-check.sh` fails on any identifier
borrowed from the reference's.

The build plan is `../GATHERING_PLAN.md` (routes, migrations, the relay, the
milestones); the brief is `../GATHERING_PROMPT.md`.

## Commands

```bash
make env            # backend/.env from the example + a fresh JWT_PRIVATE_KEY
make up / down      # the laptop stack (docker compose)
make run            # go run ./cmd/api
make check          # brand-check, gofmt, tidy-check, ui-check, vet, go test -race
make lint           # golangci-lint (CI runs v2.13.2)
make e2e            # the in-repo sweep against a running api (E2E_API, E2E_CODE, E2E_CONSOLE_ORIGIN;
                    # E2E_FIXTURES too, with the fixtures started on fixture.xo's PARTNER_CLIENT_SECRET);
                    # joined/left must reach a socket within 1 s, each logged as a "time" line
(cd backend && golangci-lint run --build-tags e2e ./...)   # lint the sweep's files too
make keys           # a new signing key
make games          # build the arcade's games (the Makefile's ARCADE, ten) in ../gathering_games (each its own bun project, into its dist/)
make fixtures       # the fixtures on :8091 over ../gathering_games (xo, tap as they are; a built game from its dist/)
scripts/games-local.sh [wifi|ip]   # the fixtures on :8091 at http://localhost (adb reverse for every emulator), every
                    # game in the registry moved there; `wifi` (or an ip) for a phone on the network instead
go run ./cmd/roomplayer -code K7M2QX -taps 10 -rounds 2   # (in backend/) a headless member: signs
                    # up with OTP_FIXED_CODE, joins by code, taps the tap race in every round over the
                    # relay, prints its place per round, leaves after -rounds finished rounds
go run ./cmd/mcp    # (in backend/) the docs' MCP server on :8095 (docs.<domain>/mcp live), reading the
                    # docs from DOCS_SOURCE (https://docs.ga3da.fun by default)
```

Go tests need `TEST_DATABASE_URL` (and `TEST_REDIS_URL` for the whitelist
and the relay) or every database test skips; on this Mac Postgres 16 and
Redis run from Homebrew: `TEST_DATABASE_URL='postgres://zayn@localhost:5432/postgres?sslmode=disable'
TEST_REDIS_URL='redis://localhost:6379/1'`. Docker is not required for
`make check`. To run the api by hand: `DEBUG=true DEV_ADMIN=true
FILES_DIR=.files OTP_FIXED_CODE=123456 INSECURE_COOKIE=true` plus the stores
and `JWT_PRIVATE_KEY` (`make keys`); the sweep then signs in with that code.

## Architecture (backend/internal)

- `http/` is the HTTP surface and holds no rules: `server.go` (huma v2 on
  chi, CORS for named origins, one error body `{error, fields?}`),
  `router.go` (`Deps`, `Mount`), `authn/` (per-operation scope metadata:
  `authn.ScopeKey`, `RoleKey`, `PermKey`; an operation without a scope is
  public and must be named in `guarded_test.go`). Route groups by caller:
  `player/`, `admin/`, `guest/`, `ws/` (arriving with their milestones).
- `biz/` holds the rules, one package per area; `data/` is Postgres (GORM over
  pgx), Redis, the embedded goose migrations applied at boot under an
  advisory lock, and `model/` (the rows: imports nothing of ours but `enum`).
- `pkg/` is what any layer may use and no layer owns: `token` (ES256 JWT, the
  JWKS), `caller` (who is calling, from the token's claims), `errors` (the one
  error type and its codes), `ids` (`ply_`, `gam_`, `room_`…), `phone`
  (E.164, Iraq), `log`. `.golangci.yml` and `pkg/arch` enforce the layering.
- `conf/conf.go` reads every environment variable; `backend/.env.example`
  lists them. `DEBUG=true` is a laptop: codes to the log, `DEV_ADMIN` opens
  the console without a provider, `FILES_DIR` stands in for S3.
- Tokens: `otp`, `signup`, `session`, `admin` (ours, minted after an OIDC
  provider says who the person is), `game` (a game's backend), `room` (a
  ticket a game's server verifies via JWKS).

## Rules

- Biz returns `*errors.Error`; handlers return it as is. Never translate codes
  in a handler.
- Every migration is forward-only and numbered; the api migrates itself.
- Secrets only in `.env`; never in code, docs or fixtures.
- Conventional commits with a scope; branches `feature/…`; PRs target
  `development`.

## Status

- M0 (scaffold) done 2026-10-20.
- M1 (identity) done 2026-10-20: migrations 00001–00004 (players, sessions,
  admins, logs), phone sign-in with the OTP webhook or the log sender,
  sessions and refresh rotation, the player record (`/v1/me`, presence,
  search, cards), devices, the console session (any OIDC provider through
  `pkg/sso`, or the dev sign-in), admins, players and the audit log in the
  console, the e2e sweep (`cmd/e2e`).
- M3 (games, platform side) done 2026-10-20: migrations 00005–00006 (games,
  scopes, library; oauth_codes, game_tokens), the manifest with its `room`
  block (`model.Manifest.Check`), `biz/games` (catalogue, library, registry,
  held manifests, pictures through `pkg/files`: S3 or `FILES_DIR` served at
  `/files/*`), `biz/guests` (the launch mint, `/oauth/token` and
  `/oauth/authorize` with PKCE, the bridge context), the player, guest and
  admin routes, the console's Games pages, the docs' Authentication and
  Getting listed, the fixtures (`xo`, `tap`, the partner backend under
  `/partner/`), the e2e games sweep. Rooms are M4; `Notify`/`Results` on the
  bridge arrive with their milestones. 2026-10-21: a store row carries the
  game's `permissions` (the app asks for consent before a tile opens a game),
  and the console's cookie is `gathering_admin` (`__Host-` when Secure);
  `scripts/brand-check.sh` also fails on the reference's `sg_` prefix.
- M4 (rooms and the relay, platform side) done 2026-10-21, to
  `docs/ROOMS.md`: migration 00007 (rooms, room_members; `logs.room_events`
  is 00004's), `biz/rooms` (the rules, the views and every frame, the ticket,
  the sweeper job `rooms`), `biz/relay` (one hub per process, one Redis
  subscription per room, the Lua publish and state scripts, `relay.Socket` so
  the rules run without a network), `http/player` rooms routes, `http/ws`
  (the socket, `github.com/coder/websocket`, the only importer: depguard),
  the room check on the launch and the room on the bridge context, the
  docs' Rooms page, the e2e rooms sweep; the fixtures serve the app's own
  games (`make fixtures-sync`).
- M5 (results, platform side) done 2026-10-21, to `docs/ROOMS.md` "Results
  (M5)": migration 00008 (`results`, kept for good: no foreign key on
  `room_id`, the room's code and each player's seat copied in), the host's
  end writing the rows in its transaction unless the game's server wrote
  first (then every end carries the game's results), `POST
  /v1/bridge/results` (`bridge-results`, scope `game` + `results:write`:
  replaces the room's rows whole, rewrites an ended room's `rooms.results`,
  a `results` room event), `GET /v1/me/history` (cursor paging) and `GET
  /v1/rooms/{room}/results` (answers after the room row is gone), the Room's
  `results` read from the table (a room ended before M5 falls back to
  `rooms.results`), the fixtures' `POST /partner/verify-ticket` (ES256
  against the JWKS, cached five minutes), the docs' Rooms page (posting
  results, the refusals, verifying a ticket), the e2e results steps. The
  sweep's `/partner/exchange` step needs `PARTNER_CLIENT_SECRET` on the
  fixtures (fixture.xo's secret).
- M6 (friends and the inbox, platform side) done 2026-10-21, to
  `docs/FRIENDS.md` (fixed first where it was ambiguous: refusal orders, the
  friend notifications' words and empty links, a stale room in presence,
  switched-off players, the leaderboard's `game` and ties, the bridge's
  field codes and what its limit counts): migrations 00009 (`friendships`,
  one row per pair lower id first; `blocks`) and 00010 (`notifications`,
  the key upsert on `(player_id, COALESCE(game_id, ''), key)` keeping the
  id), `biz/friends` (request with the mutual auto-accept, accept, decline,
  cancel, remove, block and unblock, each pair change under a pair advisory
  lock with its notification in the same transaction; the card by handle or
  id with `friendship`, `mutual_friends` and presence between friends only;
  friends by presence; the friends' leaderboard from `results`; `Among`,
  which the rooms ask), `biz/inbox` (raise, the feed with cursor paging and
  the unread count, read by ids or all, the 90-day sweep in the clock's
  `sweep` job), rooms' `visibility: friends` (`friends_only`, right after
  `kicked`) and `POST /v1/rooms/{room}/invites` (`room-invite`, key
  `room_invite:{room}`), `POST /v1/bridge/notifications` (`bridge-notify`,
  scope `game` + `notify:send`, 10 a player per game per hour through
  `identity.Limiter`), `players.Card` and `games.Tile` (huma names schemas
  by bare type name: a second `Card` or `Room` panics at Mount, hence
  `friends.PlayerCard`), the docs' Notifications page and the bridge's
  `friends.*` and `room.invite()`, the e2e friends sweep (`TestFriends`).
- M6.1 (rounds, platform side) done 2026-10-21, to `docs/ROOMS.md`
  "Rounds" (fixed first: the migration's round for rooms with rows, the
  copy in `rooms.results` and what an end between rounds carries, the
  sweeper's finish, the bridge's refusal order and `round` in its answer,
  per-round access and `rounds` on the sheet, the cursor): a room plays
  again in the same room. Migration 00011 (`rooms.round`, `results.round`
  in the key and in `results_history`), `Start` counting the round with the
  relay's reset in the same Lua step as `started` (`Publisher.Start`,
  `relay.Hub.Start`), `Finish` (`room-finish`, `POST /v1/rooms/{room}/finish`:
  the round's results, `finished`, the room back in its lobby, no socket
  closed), `End` finishing a round under way and refusing scores in the
  lobby (`scores: not_playing`), the last leave and the sweeper finishing
  too (a round past `ROOM_MAX_PLAY` is finished `timeout`, then its lobby
  idles), results, history (cursor with the round), `room-results?round=`
  (`round`, `rounds`) and the bridge's results (`round`) per round, the
  ticket's `round` claim (the fixtures answer it), the bridge context's
  `round`, `cmd/roomplayer -rounds N`, the e2e rooms sweep playing two
  rounds in one room, the docs' Rooms and Bridge pages.
- M7 (invite links, platform side) done 2026-10-21, to `docs/JOINING.md`
  (fixed first: the not-found and try-again forms and the words on each,
  how `Accept-Language` decides, the exact headers and policy, the link
  host as a proxy, the documents' operation ids, the env names it
  replaces): `GET /r/{code}` (`invite-link`, an HTML page in
  `http/guest/links_*.go` over `rooms.Service.LinkCard`, which reads the
  code like a typed one and answers the game and the code alone: 200 while
  the room is open, between rounds included, 404 not found, 500 try again;
  Arabic, English by `Accept-Language`; `no-store`, a CSP allowing the
  copy key's script and the one style by hash and pictures from the icon's
  own host), `GET /.well-known/assetlinks.json` and
  `/.well-known/apple-app-site-association` (`assetlinks`,
  `apple-app-site-association`: empty until `APP_LINKS_SHA256` /
  `APPLE_TEAM_ID`, `max-age=3600`), `APP_ANDROID_PACKAGE`,
  `APP_IOS_BUNDLE`, `APP_STORE_URL`, `PLAY_STORE_URL` (M0's unread
  `APP_BUNDLE_ID` and `STORE_URL_*` gone), the docs' Rooms "Invite links",
  the e2e rooms sweep reading the page (fresh, between rounds, ended, a bad
  code) and both documents.
- M8 (the console's last pages, platform side) done 2026-10-21, to
  `docs/CONSOLE.md` (fixed first: a console change takes `authn.RoleKey`
  `admin`, not `authn.PermKey`; an audit line is written after the commit
  on the log's own pool, `room.closed` in area `rooms` and
  `notification.sent` in `players`, subjects and details named; the rooms
  list's `{items, next_cursor, live}` and its refusals; an event's `player`
  null where nobody was; the close's event detail carries `round`; a
  players audience reads an id-shaped ref as an id and anything else as a
  handle, `@` and case ignored, once per player; an empty kind or game is
  `required` / `not_found`; a game in any listing; an `all` or `game`
  audience reaching nobody is not refused; a dry run refuses as a send; the
  announcements' page and limits; `rounds_today` from the `started`
  events, `rooms_live` kept): `enum.EndAdmin` (`admin` in ROOMS.md, the
  Room's `end_reason`, the `ended` frame), migration 00012
  (`announcements`, `ann_` ids), `biz/rooms` console.go (`List`, `Detail`,
  `Close`: an end with nobody named, a round under way finished as by any
  end; the rooms audit area), `biz/inbox` announce.go (`Announce` with its
  dry run, one `system` row per recipient in one transaction with the
  announcement, `Announcements`), `biz.Dashboard` (`rooms`, `rounds_today`,
  and `Tally`: a player's friends, rounds and open room), the routes
  `admin-rooms`, `admin-room`, `admin-room-close`, `admin-notify`,
  `admin-announcements` and the new fields of `admin-dashboard` and
  `admin-player`, `TestConsoleChangesNeedTheAdminRole`, the console's
  Rooms, Room and Notifications pages and the new numbers on Dashboard and
  Players, the e2e steps (`TestConsoleRooms`, `TestConsoleAnnouncements`,
  and `joined`/`left` timed in `TestRooms`), the docs site reviewed against
  the code (navigation, the bridge's promises and refusals, `admin` among
  the end reasons), the README runbook, the `gathering-api-contract` skill
  (`.claude/skills/` now kept in git), CI pushing the fixtures image, and
  brand-check reading the reference's three-letter prefix in text files
  only (a picture's bytes spelled it).
- Rooms from inside a game (platform side) done 2026-10-22, to
  `docs/ROOMS.md` "Rooms from inside a game": `room-join` takes an optional
  `game` and refuses another game's code with 409 `another_game` right after
  the code is found, a member of that room too (the Joining list and the
  HTTP table say so); its rooms tests, an e2e rooms step, the docs' Rooms
  and Bridge pages (`room.create`, `room.join`, the Join sheet, the
  refusals, the frame menu's two entries).
- Push (platform side) done 2026-10-22, to `docs/PUSH.md` (fixed first: a
  game's own notification collapses on its id, not its key, which two games
  can share; an ended session's phone is skipped, and the sweep deletes it;
  the `would push` line's exact form; `E2E_FCM`): `pkg/fcm` (FCM HTTP v1,
  one call per token, OAuth 2 from the service account's JSON key through
  `golang.org/x/oauth2/jwt`, now direct at v0.37.0; refusals sorted into
  `Gone` and `Temporary`, the token cut out of every error) and
  `pkg/fcm/fcmtest` (a fake Firebase: the token exchange and
  `messages:send`, scripted answers, held sends), `biz/push` (one planner
  and 8 senders per process; a raise never waits, a full queue drops with a
  log line; the message per kind; a gone token deletes its device row by
  id; a 429 or 5xx tried once more; without a key one `would push` line per
  notification; the api's close drains for 5 s, then cancels),
  `data.AfterCommit` (run by `Tx.Do` after the commit, at once outside a
  transaction, never on a rollback) and `inbox.Inbox.Pusher` (every
  `Raise`, the key upsert included, and every row of an `Announce`),
  `identity.Devices.Live` (live sessions of players not switched off) and
  `Drop` by id, `FCM_PROJECT_ID`, `FCM_CREDENTIALS_FILE`, `FCM_ENDPOINT`
  (M0's base64 `FCM_CREDENTIALS` and unread `PUSH_PER_GAME_HOURLY` gone),
  `scripts/fcm-test-key.sh`, the e2e `TestPush`, the docs' Notifications
  page, the README's key runbook. Once the project's key was in
  (`backend/.env`: `FCM_PROJECT_ID`, `FCM_CREDENTIALS_FILE`, the key file
  itself outside the repo), the same day: the address is the phone's
  Firebase installation id, sent as `message.fid` (`fcm.Message.To` by
  `fcm.IsFID`; any other address still as `token`, and the route's field
  keeps its name), and every send Firebase takes is logged `push sent`
  with the notification and device ids. A friend request then reached an
  Android emulator's foreground and tray through the project (the app's
  `E2E_TEST=push`).
- Tournaments (platform side) done 2026-10-22, to `docs/TOURNAMENTS.md`
  (written first; ROOMS.md, FRIENDS.md, PUSH.md, JOINING.md and CONSOLE.md
  amended to it): migration 00013 (`tournaments` with `trn_` ids and codes
  from the rooms' alphabet, `tournament_entrants`, `tournament_matches`
  with `trm_` ids and void sides, `tournament_plays` — one counted round —
  `rooms.match_id` with one open room per match, `rooms.end_reason` widened
  to 12), `enum.EndTournament` (`tournament` in every end-reason tag),
  `enum.NoticeTournament`, the tournament enums, `biz/tournaments` (create
  and the console's official one, join by code, leave/withdraw, remove,
  invite; the draw in `begin` — crypto shuffle, the standard bracket order,
  byes settled; `settle`/`decide`/`finishLeague` on a `state` read whole
  under the tournament's row lock; `Count`, `Admits` and `Brief` for the
  rooms through `rooms.Matches`; `Play` through `rooms.Seat`; award,
  finish, cancel; the views, the lists with cursors, the link card; the
  notifications; the clock's `tournaments` job), the rooms' match door
  (`not_in_match`), `tournament_room` on kick and invite, every round that
  closes counted in the room's transaction and the deciding one ending the
  room `tournament` (`decidedEnd`; `CloseMatchRoom` after a decision made
  elsewhere, run by `data.AfterCommit` on `data.Outside(ctx)`, new), the
  Room's and the bridge context's `tournament` (`rooms.MatchBrief`), the
  routes (`tournament-*`, `tournaments`, `admin-tournament*`), `GET /t/{code}`
  (`tournament-link`, the invite page generalised) and `/t/*` in the
  apple-app-site-association, `tournament` and `match` in a push's data,
  the audit area `tournaments`, `TOURNAMENT_MAX_ENTRANTS` and
  `TOURNAMENT_OPEN_FOR`, the console's Tournaments pages, the docs'
  Tournaments page. Built and vetted, the OpenAPI document printed; the
  rules' tests and an e2e sweep for tournaments are still to be written.
- The games moved out (2026-10-23, the user's ask "move the minigames out
  all project each into its own directory"): every game is a folder of the
  workspace's `../gathering_games/`, in no repo, beside its own manifest
  (`.well-known/`). `xo` and `tap` came from the app (which no longer
  bundles them) as they were; the arcade (`games/arcade`, gone) split into
  five standalone bun projects, each with its own copy of the kit cut down
  to what it uses, built into its `dist/`. `deploy/fixtures/` is gone; the
  fixtures serve `../gathering_games` and answer a game that has a `dist/`
  from it (`games.built`, `cmd/fixtures/games_test.go`); compose mounts it;
  `make games` builds the five and runs `scripts/brand-check.sh
  ../gathering_games` (the script now takes folders); `make fixtures` runs
  the server over it.
- Hetzner (2026-10-24, the user's domain ga3da.fun; fixed sign-in code and
  no console provider for now, by the user's choice): `deploy/hetzner/`
  (`compose.yml` built on the server with Postgres, Redis and Caddy;
  `Caddyfile`: the api's host refuses `/v1/admin/*`, the console's host
  proxies `/v1/*`, the bare domain carries the links;
  `setup.sh` makes the secrets in /opt/ga3da/secrets; `deploy.sh` from the
  Mac; `games.sh` registers, gives icons and publishes). Caddy's routing
  checked locally; live on the server the same day. CI's govulncheck action pinned
  to v1.1.0 (v1.8.0 never existed, so the check job never ran).
- The console's password sign-in (2026-10-25, the user's ask: one sign-in,
  not Caddy's dialog and the console's screen): `admin-session-password`
  (`identity.Console.OpenPassword`, bcrypt against `CONSOLE_PASSWORD_HASH`,
  20 tries in 15 minutes for everybody, subject `password:<name>`), the
  console's card showing only the ways in its build has
  (`VITE_PASSWORD_SIGNIN`), Caddy's basic auth and the server's
  `DEV_ADMIN` gone (`setup.sh` moves an existing server's password over).
  The players list is the console's own `PlayerStore.List` (everybody,
  newest first, the switched off included); it was the players' search,
  which answers nobody for an empty box (docs/CONSOLE.md). The e2e
  `TestConsolePasswordSignIn` (with `E2E_CONSOLE_PASSWORD`, else skipped)
  and the newest-first step in `TestConsole`.
- The console's design (2026-10-25, the user's ask): the گعدة brand
  (../gathering_brand) in `web/console/src/index.css`: its palette as the
  tokens (Amber the main action with Navy ink, `--color-accent-text` for
  amber words, Indigo second), a dark page (Navy, Slate, Gray) following the
  system or the rail's switch (`lib/theme.js`, `data-theme` set by
  `public/boot.js`), IBM Plex Sans Arabic, Cairo for headings and Geist Mono
  for codes and numbers (`src/fonts`, cut to Latin and Arabic, OFL), `chip`
  for filter keys (`aria-pressed`), sentence-case `label`s; the rail on Navy
  with the brand's wordmark (`public/brand/`, never set in a font) and a
  drawer on a phone; the sign-in beside the brand's pattern and lockup; the
  dashboard's groups as cards; a game's tile falling back to its letter.
- The landing page (2026-10-30, the user's ask) and the privacy policy:
  `deploy/hetzner/site/` (`index.html`, one static Arabic page with the
  games' posters and the app's shots in `site/img/`; `privacy.html`, Arabic
  then English, `#delete` saying how to delete an account, the page the
  store listings link to), served by Caddy from the bare domain beside the
  invite links.
- Google and Apple sign-in (platform side) done 2026-10-31, to
  `docs/SSO.md` (written first; the user's ask: no phone for such a player,
  not linked to a phone account): `enum.Provider`, `model.Identity`'s
  provider typed, `pkg/idtoken` (one provider's id tokens: discovery on the
  first token, the keys through go-oidc, any of several client ids in
  `aud`; tested on `ssotest`'s fake), `identity.ProviderSignIn` (`auth-sso`:
  a session for a known (provider, sub), a signup token carrying the pair
  (`idp`, `idp_sub` claims) for a new one, nothing written; `not_supported`,
  `provider_unavailable`, `invalid_provider_token`, `player_disabled` in
  that order), `biz.Signup` making a player with no phone and its
  identities row in one transaction (`identity_taken`),
  `PlayerStore.ByIdentity`/`AddIdentity`, `GOOGLE_CLIENT_IDS` and
  `APPLE_CLIENT_IDS` (empty: 501; Hetzner's compose defaults Google to the
  Firebase project's web client and Apple to the bundle id), the docs' Sign-in page, the e2e step (`E2E_SSO` names the
  configured providers; a junk token is refused). The privacy page names
  Google and Apple. No migration: 00001 had the identities table.
- Deleting an account (platform side) done 2026-10-31, to
  `docs/ACCOUNTS.md` (written first): migration 00014
  (`players.deleted_at`), `biz.Deletion` (`me-delete`, `DELETE /v1/me`: in
  one transaction under the player's row lock, `in_room` then
  `in_tournament`, then the identities, devices, friendships, blocks,
  notifications either way, library, game tokens and codes deleted, every
  session revoked, the row emptied to `model.DeletedNickname` and
  `deleted_<id tail>`, switched off; after the commit the whitelist, the
  presence, an uploaded picture and `player.deleted`), the docs' Sign-in
  page, the e2e `TestDeletingAnAccount` (run against an api on the new code
  beside the shared one). Hetzner's compose now defaults `APPLE_TEAM_ID` to
  ADX36X2G34 (the iraqflutter account that holds the App ID, from
  2026-11-21, live that day: compose.yml sent and only the api recreated;
  97YS86UB59 before) and `APP_LINKS_SHA256` to Play's two
  signing keys and the upload key.
- Reporting a player (platform side) done 2026-11-01, to `docs/REPORTS.md`
  (written first; the App Store asks for it): migration 00015 (`reports`, one
  open per reporter and player, `rpt_` ids), `enum.ReportReason` and
  `ReportStatus`, `biz/reports` (`File`, `List`, `Resolve`; 20 an hour),
  `player-report`, `admin-reports`, `admin-report-resolve`, the console's
  Reports page (and Players reading `?q=`), `biz.Deletion` deleting the
  reports by and against a player, the privacy page, the e2e
  `TestReportingAPlayer`. Nothing tells an admin a report came in: the
  console's page is the only place to see it.
- The room's chat (platform side) done 2026-11-01, to `docs/ROOMS.md` "The
  chat" (the user's ask: chat with emotes in every room): a `chat` relay
  frame carries words or one of ten emotes, and pages never hear it. The
  relay cleans the words and masks listed ones (`biz/rooms/chat_words.txt`),
  limits a socket to one a second with a burst of five (`RELAY_CHAT_RATE`),
  and keeps the room's last 50 for hello, apart from the log a game's
  traffic moves on. A manifest's `room.chat: false` turns it off (refused
  `chat_off`); the Room says `config.chat`, so an older app or platform
  simply has no chat. `friends-blocked` (`GET /v1/friends/blocked`) lets the
  app hide what blocked players say.
- The notification's own sound (platform side) done 2026-11-01, to
  `docs/PUSH.md`: a push names channel `inbox_chime`, Android sound
  `gaada_notify` and iOS sound `gaada_notify.wav`. A build without them plays the
  phone's sound, so the server and the app may ship in any order.
- One game at a time on ga3da.fun (انقلاب 2026-10-26, طابو 2026-11-02, the
  user's ask): the game's folder alone sent to the server and only its id
  registered, given its icon and store copy, and published
  (`deploy/hetzner/README.md`, "One game alone"); `deploy.sh` deliberately
  not run, since it sends the Mac's whole tree and every game as they are.
  `make games` builds طابو too (`ARCADE`, ten games).
- A player's bio on their card (platform side), committed 2026-11-04, to
  `docs/FRIENDS.md`, `docs/CONSOLE.md` and `docs/REPORTS.md`: the card
  another player opens carries `bio`, the console's player page shows it,
  and a `name` report covers the nickname, the @handle and the bio.
- Switching a player off ends what they hold, done 2026-11-05, to
  `docs/CONSOLE.md` "Switching a player off" (fixed first: the switch only
  set the flag, so a switched-off player kept their session for up to an
  hour and their games' tokens until they expired; found by the docs audit
  of 2026-11-04): `biz.Switch` (`Off`: under the row lock the flag, every
  session revoked, `game_tokens` and unspent `oauth_codes` deleted; after
  the commit the whitelist cleared for each session and each game, the
  player taken out of every open room by `rooms.Service.Leave` so their
  socket closes 4003, presence cleared, the audit line `player.disabled`
  with `{sessions, rooms}`; `On`: the flag and `player.enabled`; a deleted
  account 404 both ways), `admin-player-disable` and `admin-player-enable`
  calling it (the handler held the old rule), `PlayerStore.SetDisabled`
  left as the tests' seed, the tests `TestSwitchingAPlayerOff` and
  `TestSwitchingFindsOnlyLivePlayers`, the e2e `TestSwitchingAPlayerOff`
  (on its own players: `TestConsole` no longer switches off another test's
  player; signing the same number in twice within a minute is 429, so the
  refused sign-in stays the identity tests'), the docs' Sign-in pages.
- The console and the docs say which build they are, done 2026-11-05:
  `version.mjs` in each (the `package.json` version, the commit from
  `BUILD_COMMIT` or git with a `+` for uncommitted changes in that folder,
  the build time) as `virtual:version` and `/version.json` (no-cache in
  both nginx configs; the docs' app section has its own under `/app/`), shown
  in the console's rail and on its sign-in page and in the docs' footer;
  `BUILD_COMMIT` a build arg in both Dockerfiles and `compose.yml`, set by
  `deploy.sh` and by the "alone" commands in `deploy/hetzner/README.md`
  ("Which build is live").
- Blocks, read and lifted (2026-11-22, the user's ask), to
  `docs/FRIENDS.md` "The blocked list" and `docs/CONSOLE.md` "A player's
  blocks" (written first): `friends-blocked` also answers `players` (each a
  Card with `blocked_at`, newest first, the switched-off left out; `blocked`
  unchanged for older apps); `admin-player-blocks` (`GET
  /v1/admin/players/{player}/blocks`: `blocked` and `blocked_by`) and
  `admin-player-unblock` (`DELETE /v1/admin/players/{player}/blocks/{blocked}`,
  role admin, audit `block.lifted` when a block went); `biz/friends`
  `BlockedPlayers`, `Blocks`, `Lift` (its `Audit` is the players' area); the
  console's player record lists both ways with "Unblock" (disabled without
  the admin role). Tests `biz/friends/blocklist_test.go`; the e2e
  `TestBlockedLists`, run with `TestFriends` against an api on the new code
  on :8097. No migration. Live on ga3da.fun the same day (backend and
  web/console sent alone, then `build api console` and `up -d --no-deps api
  console`, BUILD_COMMIT c644cad+).
- Publishers (2026-11-23, the user's ask: a publisher user type that makes a
  game, tests it with invite codes, sends it to review, then publishes it),
  to `docs/PUBLISHERS.md` (written first; ROOMS.md, ACCOUNTS.md and
  CONSOLE.md amended): migration 00016 (`publishers` with `pub_` ids, a
  bcrypt password chosen through a one-time link whose sha256 is kept;
  `games.publisher_id`; `game_builds` with `bld_` ids and one open build per
  game by a partial unique index; `game_testers`; `tester_invites`, eight
  symbols of the rooms' alphabet; `rooms.build_id`), `caller.ScopePublisher`
  (the console's cookie with a token of its own kind, idle and revoked like
  an admin's), `identity.Publishers` (accounts, setup links, sign-in with a
  dummy bcrypt for unknown emails, switching off ends every session),
  `biz/games` `version.go` (the one decision of which version a player
  gets: `SeenBy` outside a room, `SeenIn` for a room's build), `studio.go`
  and `studio_pictures.go` (the publisher's games and builds; a build's own
  pictures under `games/<id>/builds/<build>/`), `testers.go` (codes,
  testers, the player's join/list/leave), `review.go` (queue, approve,
  reject, a reviewer's code, `Changes` against the live game), `views.go`
  (one JSON shape for both audiences); the catalogue, the launch
  (`OpenIn`/`GrantIn`, `CheckLaunch` answering the room's build), rooms (a
  tester's room is a test room, `testers_only` at the door and in invites,
  `testing` on the Room) and the deletion follow it; a publisher's game is
  never re-read by the clock. Routes `http/publisher` (new package),
  `admin-publisher*`, `admin-review`, `admin-build*`, `admin-game-builds`,
  `test-join`, `my-tests`, `test-leave`; registry JSON gains `owner` and
  `build`. Caddy refuses `/v1/publisher/*` on the api host. The console's
  publisher side (sign-in switch, `/setup`, My games, a game's page with
  its version, testers and history, Account) and the admin's Publishers,
  Review and build pages; the docs site's "Getting listed" rewritten for
  publishers. Tests: `biz/games/studio_test.go`,
  `biz/identity/publishers_test.go`, `biz/rooms/testers_test.go` (which
  found the room insert dropping `build_id`). Live on ga3da.fun 2026-11-23
  (`deploy.sh`, BUILD_COMMIT 37ac386, the database dumped first to
  `/opt/ga3da/backups/`); the app's side (Me → Beta games) needs the app's
  next store build. The SSH session streaming the build froze after the
  server had finished: the stack was up and Caddy reloaded, and `games.sh`
  was run again by hand.
- The site, the console and the docs linked together (2026-11-23, the
  user's ask, once the app was in both stores): the landing page's store
  badges link to Google Play and the App Store (and iOS Safari's banner
  through `apple-itunes-app`), a "للمطوّرين" section says studios can make
  games for گعدة (register, test with codes, review, publish) and links the
  docs' "Getting listed" and the console; the console links the docs from
  its rail (a publisher's to "Getting listed") and its sign-in card
  (`src/lib/links.js`, `VITE_DOCS_URL`, `VITE_SITE_URL`); the docs link the
  console in their bar, and the console, the site and both stores in the
  rail's "Elsewhere" and the footer (`src/lib/links.js`,
  `VITE_CONSOLE_URL`, `VITE_SITE_URL`). `compose.yml` defaults
  `APP_STORE_URL` and `PLAY_STORE_URL` to the listings, so an invite link's
  page offers both stores.
- Categories and a game's publisher, platform side (2026-11-24, the user's
  ask: "change game publisher from dashboard", "crud categories at
  dashboard"), to `docs/CATEGORIES.md` and `docs/PUBLISHERS.md` "A game's
  publisher": migration `00017_categories.sql` (`game_categories`, seeded
  with the eight there were and the app's words, `other` at 1000; `games`
  and `game_builds` reference it), `enum.GameCategory` keeps only
  `CategoryOther`, `biz/games/categories.go` (`Registry.Categories`,
  `CreateCategory`, `EditCategory`, `DeleteCategory` moving games and builds
  to other; `category_exists`, `category_protected`; every category a game,
  a build or the store's filter names is checked against the table),
  `biz/games/owner.go` (`Review.SetOwner`: `publisher: unknown|disabled`,
  `build_open` when taking the publisher away with a build open; the name
  players see follows the account). Routes `admin-categories` (now with
  `items`), `admin-category-create`, `admin-category-edit`,
  `admin-category-delete`, `admin-game-owner`, the player's `categories`
  (`GET /v1/categories`), and `publisher-categories` with `items`. biztest
  keeps `game_categories` as vocabulary (a test cleans up the categories it
  makes). The console's Categories page (`/categories`, under Games), a
  game's "Change" publisher in "Reaching every player", every category
  label from the API (`useCategories`). e2e `TestCategoriesAndAGamesPublisher`.
  The local `.env` turns Google sign-in on: run the sweep with
  `E2E_SSO=google,apple`.
- The docs for AI models (2026-11-27, the user's ask: "an helper for LLM
  like md file or mcp"): the docs site writes `llms.txt`, `llms-full.txt`
  and a `.md` beside every page from its own MDX (`web/docs/mdx/llms.mjs`;
  a component with no Markdown form fails the build), every page has "Copy
  page" and "Markdown", and the page "Building with AI" (`/ai`) says how to
  use them. `cmd/mcp` is the docs' MCP server at `https://docs.<domain>/mcp`
  (the official go-sdk, stateless streamable HTTP with JSON answers):
  `list_docs`, `search_docs`, `read_doc` and `get_minigame_brief` over the
  docs service's own files (cached five minutes, the last copy kept while the
  docs are down), and `check_manifest` through the registry's `HTTPFetcher`
  and `Manifest.Check` (its `knownScopes` stands in for the scopes table:
  `TestKnownScopesAreTheTables`); 60 requests a minute per address. Its own
  compose service `mcp`, no secret and no database; Caddy sends
  `docs.<domain>/mcp` to it (`deploy/hetzner/README.md`, "The docs' MCP
  server"). The minigame brief in `../gathering_docs` gained "Getting it
  into the store" (publishers) and points at both. Live the same day.
- Scores from a game played alone (2026-11-28, the user's ask: solo modes and
  "the platform score"), to `docs/SCORES.md` (written first; ACCOUNTS.md
  amended): a game declares boards in its manifest (`scores.boards`: `id`,
  `order` high|low, optional `min`/`max`, at most 8; `model.ScoresBlock`,
  checked by `Manifest.Check` under `scores.boards`, first problem only, so
  the registry, builds and the docs' MCP `check_manifest` refuse a bad one),
  read from the published game's manifest kept whole in its row (no column).
  Migration `00018_scores.sql` (`best_scores`: one row per game, board and
  player, the best and the plays), `enum.ScoreOrder` (`Beats`),
  `biz/scores` (`Submit`: one upsert whose comparison is the board's order,
  `new_best` only when strictly better; refusals `not_found`, then every
  field (`board: required|unknown`, `score: required|below_min|above_max`),
  then 200 an hour per player and game; `Board`: the caller and friends in
  the board's order, equal bests sharing a rank, listed by `best_at`), routes
  `game-score` (`POST /v1/games/{game}/scores`) and `game-scores` (`GET
  /v1/games/{game}/scores/{board}?scope=friends`), `biz.Deletion` deleting a
  player's rows. Tests `biz/scores/scores_test.go`, the manifest's, the
  deletion's; the e2e `TestScores` (the sweep's studio declares a board),
  run against an api on the new code on :8097 over a throwaway database.
  The docs site's Manifest and Bridge pages ("Scores"). Not deployed.
- A player's email in the console (2026-12-01, the user's ask: "the players
  table show the mail"), to `docs/SSO.md` and `docs/CONSOLE.md` (written
  first): migration `00019_identity_email.sql` (`identities.email`),
  `idtoken.Verifier.Account` reading the token's `email` (none when
  `email_verified` is false, boolean or Apple's string), `identity.IDToken`
  answering a `ProviderAccount`, the signup ticket's `idp_email` written with
  the pair at signup, a known pair's email rewritten at each sign-in that
  gives a different one (`PlayerStore.SetIdentityEmail`), and
  `PlayerStore.Emails` (the newest identity with one) behind `email` on
  `admin-players` and `admin-player`; the console's Email column and record
  line. Google's tokens carry it; Apple's none (the app asks no scopes).
  Players from before have none until their next Google sign-in. The privacy
  page (Arabic and English) now says the email is kept and seen only by the
  team. Tests in `pkg/idtoken`, `biz/identity/providers_test.go`,
  `biz/signup_test.go`; the routes read against an api on the new code on
  :8097 over a throwaway database.
- Last login and last seen in the console's players (2026-12-01, the user's
  ask), to `docs/CONSOLE.md`: `SessionStore.LastSignIns` (each player's
  newest session, a revoked one included) behind `last_signed_in_at` on
  `admin-players` and `admin-player` (`Sessions` in the router's Deps and
  the admin handler), the console's "Last login" and "Last seen" columns
  ("3h ago", the full time on hover; `ago` in `src/lib/games.js`) and the
  record's "Last login". `PlayerStore.Create` now stamps `last_seen_at`, so
  a signup is a sighting (it was empty until the first refresh). Tests
  `TestLastSignInsAreTheNewestSessions` and the provider signup's; seen in
  Chrome against an api on the new code on :8097.
- How a player signs in and their open reports in the console's players
  (2026-12-02, the user's ask), to `docs/CONSOLE.md` and `docs/REPORTS.md`:
  `signs_in_with` (`phone`, then each provider in the order linked) and
  `open_reports` on `admin-players` and `admin-player`, from
  `PlayerStore.Linked` (the identities' providers and email in one read; it
  replaces `Emails`) and `reports.Service.OpenAgainst`; `admin-reports`
  takes `player` (`reports.ConsoleQuery`; `player: too_long`). The console's
  tags beside a name (Phone, Google, Apple), the red "N open" column and the
  record's "Open reports" tile both leading to `/reports?player=<id>`, which
  the Reports page reads ("Only about … · everyone's"), and the record's
  "Signs in with". Tests `TestOnePlayersReports`,
  `TestLinkedIsEachPlayersIdentities`; seen in Chrome against an api on the
  new code on :8097.
- Changing a room's game (2026-12-06, the user's ask "add change the room's
  game functionality to the app"), to `docs/ROOMS.md` "Changing the game"
  (written first: a room plays one game at a time): `room-game` (`POST
  /v1/rooms/{room}/game`, host only, in the lobby; refusals not_member,
  room_closed, host_only, room_started, tournament_room, test_room, then the
  room's own game a no-op, not_found, `game: not_a_room_game`,
  too_many_players), `biz/rooms/game.go` (`ChangeGame`: game_id, config
  through `configFor` as at create, lan only while the new game allows it;
  event `game` `{from, round}`; frame `game{seq, at, by, game, config,
  lan}`), `enum.EventGame`, and `SubmitResults` letting a game's server
  write only a round its game played (`roundGame`, the round's `started`
  event). No migration. Tests `biz/rooms/game_test.go`; the e2e
  `TestChangingTheGame` (`cmd/e2e/rooms_game_test.go`) with `TestRooms` and
  `TestFriends`, run against an api on the new code on :8097 over a
  throwaway database. The docs site's Rooms page (round numbers count
  across a room's games). Live on ga3da.fun 2026-12-06 (`backend` and
  `web/docs` sent alone from the commit, then `build api docs` and `up -d
  --no-deps api docs`, BUILD_COMMIT 4df6f21; the database dumped first to
  `/opt/ga3da/backups/`).
- Editing a player from the console (2026-12-06, the user's ask "add
  ability to change user's details from the console"), to `docs/CONSOLE.md`
  "Editing a player" (written first): `admin-player-edit` (`PATCH
  /v1/admin/players/{player}`, role admin, answers the record as
  `admin-player`): nickname, handle, bio, avatar, language by the player's
  own rules (`players.clean`, now shared with `Profiles.Edit`), but no handle
  cooldown and `handle_changed_at` untouched, and an empty avatar (the
  default picture) allowed. `Profiles.Moderate` under the row lock
  (`PlayerStore.Lock`, `Set` writing only the changed columns; `Profiles.Tx`);
  refusals 404 not_found (nobody or deleted), 422 invalid_fields, 409
  handle_taken; audit `player.edited` with each field's `{from, to}`. The
  phone and email are not editable. The console's record has "Edit"
  (disabled without the admin role) turning it into the form. No migration.
  Tests `biz/players/profiles_test.go` (the admin's edit, its refusals, the
  player's own edit unchanged); seen in Chrome against an api on the new
  code on :8097 over a throwaway database. Live on ga3da.fun 2026-12-06 with
  the 2026-12-02 entry above (`backend` and `web/console` sent alone from
  the commit, then `build api console` and `up -d --no-deps api console`,
  BUILD_COMMIT 203cc1c; the database dumped first to `/opt/ga3da/backups/`).
- A player's card and their privacy (2026-12-06, the user's ask: other
  players' bio, games played and scores, and privacy settings), to
  `docs/FRIENDS.md` "A player's card and their privacy" (written first):
  migration `00020_privacy.sql` (`players.privacy_profile` everyone|friends|
  only_me, `privacy_presence` friends|nobody, `privacy_requests`
  everyone|friends_of_friends|nobody), `enum` privacy.go, the model's
  `ProfileFor`/`PresenceFor`/`RequestsFor` (the default for an empty or
  unknown value), `players.Privacy` with `me-privacy` and `me-privacy-edit`
  (`GET/PATCH /v1/me/privacy`, `<field>: unknown`; not in the console's
  edit), the card (`friends.PlayerCard`) gaining `stats`, `games` (six, the
  store's games only, most played), `scores` (six bests, newest first),
  `private` and `requests_open` (`biz/friends/profile.go`), the bio and the
  rest emptied when the profile is kept from the viewer, presence `nobody`
  reading offline on the card and the friends list, and a request that would
  be new refused `403 requests_closed` after `already_friends` and
  `request_pending`. No console change. Tests `biz/friends/privacy_test.go`;
  the e2e `TestPrivacy` with `TestFriends`, `TestRooms`, `TestScores`
  against an api on the new code on :8097 over a throwaway database. The
  docs site's Bridge (`requests_closed`) and the app's Sign-in page. The
  first name only (docs/SSO.md "The name", the app's side). Committed
  (c88091c) and deployed 2026-12-06: the api and the docs alone from a
  `git archive` copy, the database dumped first
  (`/opt/ga3da/backups/gathering-20261206T195001Z-before-privacy.sql.gz`);
  migration 20 applied, every player on the open defaults.
