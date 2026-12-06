package rooms

import (
	"strings"
	"testing"

	"github.com/jamaa/gathering/backend/internal/biz/biztest"
	"github.com/jamaa/gathering/backend/internal/data/enum"
)

// The host changes the game between rounds: the same room, code, members and
// seats, the new game's block, the event and the frame. Joining and opening
// follow the new game; each round keeps the game that played it, in its rows
// and for the game's own server.
func TestChangingTheGameBetweenRounds(t *testing.T) {
	f := newFixture(t)
	host, guest, third := f.player("زين"), f.player("سارة"), f.player("علي")
	r, err := f.s.Create(f.ctx, host.ID, CreateRequest{Game: xo, LAN: true})
	if err != nil {
		t.Fatal(err)
	}
	f.pub.published(r.ID)
	f.join(guest, r)
	f.start(host, r)
	f.finish(host, r, ScoreIn{Player: host.ID, Score: 1}, ScoreIn{Player: guest.ID, Score: 0})

	got, err := f.s.ChangeGame(f.ctx, host.ID, r.ID, tap)
	if err != nil {
		t.Fatalf("change: %v", err)
	}
	c := got.Config
	if got.Game.ID != tap || got.Game.Name != "سباق النقر" || c.Min != 2 || c.Max != 8 ||
		c.Host != string(enum.HostPeer) || c.State != string(enum.StateNone) || got.LAN {
		t.Fatalf("the room after the change: game %+v, config %+v, lan %v", got.Game, c, got.LAN)
	}
	if got.Code != r.Code || got.Round != 1 || got.Status != string(enum.RoomLobby) || got.Host != host.ID ||
		len(got.Members) != 2 || got.Members[0].ID != host.ID || got.Members[1].ID != guest.ID {
		t.Fatalf("the room changed more than its game: %+v", got)
	}
	if len(got.Results) != 2 {
		t.Fatalf("the lobby lost the last round's results: %+v", got.Results)
	}

	frames := f.pub.published(r.ID)
	if k := kinds(frames); len(k) != 1 || k[0] != FrameGame {
		t.Fatalf("frames %v; want one game", k)
	}
	frame, ok := frames[0].(GameChanged)
	if !ok || frame.By != host.ID || frame.Game.ID != tap || frame.Config.Max != 8 || frame.LAN {
		t.Fatalf("the game frame %+v", frames[0])
	}
	detail := f.detailOf(r.ID, enum.EventGame)
	if !strings.Contains(detail, `"from": "fixture.xo"`) || !strings.Contains(detail, `"round": 1`) {
		t.Fatalf("the game event's detail %s", detail)
	}

	// A join for the old game is refused; for the new one it seats a third,
	// whom xo could not have.
	_, err = f.s.Join(f.ctx, third.ID, r.Code, xo)
	wantCode(t, "a join for the earlier game", err, 409, "another_game")
	if _, err := f.s.Join(f.ctx, third.ID, r.Code, tap); err != nil {
		t.Fatalf("a join for the new game: %v", err)
	}
	f.pub.published(r.ID)
	_, err = f.s.CheckLaunch(f.ctx, r.ID, guest.ID, xo)
	wantField(t, "opening the earlier game", err, "room", "another_game")
	if _, err := f.s.CheckLaunch(f.ctx, r.ID, guest.ID, tap); err != nil {
		t.Fatalf("opening the new game: %v", err)
	}

	// Round 2 is tap's.
	f.start(host, r)
	var started []string
	if err := f.db.Raw(`SELECT game_id FROM logs.room_events WHERE room_id = ? AND event = 'started' ORDER BY at, id`,
		r.ID).Scan(&started).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Join(started, " ") != xo+" "+tap {
		t.Fatalf("the rounds' started events name %v", started)
	}
	f.finish(host, r, ScoreIn{Player: third.ID, Score: 30}, ScoreIn{Player: host.ID, Score: 20})
	for round, want := range map[int]string{1: xo, 2: tap} {
		rows := f.roundRows(r.ID, round)
		if len(rows) == 0 {
			t.Fatalf("round %d has no rows", round)
		}
		for _, row := range rows {
			if row.GameID != want {
				t.Fatalf("round %d's row names %s; want %s", round, row.GameID, want)
			}
		}
	}

	// The game's own server writes only a round its game played.
	if _, err := f.s.SubmitResults(f.ctx, Submission{GameID: xo, PlayerID: guest.ID, RoomID: r.ID, Round: roundNo(1),
		Scores: []ScoreIn{{Player: guest.ID, Score: 3}, {Player: host.ID, Score: 1}}}); err != nil {
		t.Fatalf("xo writing its round: %v", err)
	}
	for _, row := range f.roundRows(r.ID, 1) {
		if row.GameID != xo || row.SubmittedBy != enum.SubmitterGame {
			t.Fatalf("xo's rewrite of round 1: %+v", row)
		}
	}
	_, err = f.submit(xo, guest, r.ID, ScoreIn{Player: guest.ID, Score: 1})
	wantField(t, "xo writing tap's round", err, "room", "another_game")
	_, err = f.s.SubmitResults(f.ctx, Submission{GameID: tap, PlayerID: guest.ID, RoomID: r.ID, Round: roundNo(1),
		Scores: []ScoreIn{{Player: guest.ID, Score: 1}}})
	wantField(t, "tap writing xo's round", err, "room", "another_game")
	if _, err := f.submit(tap, third, r.ID, ScoreIn{Player: third.ID, Score: 31}); err != nil {
		t.Fatalf("tap writing its round: %v", err)
	}
}

// The room's own game is no change at all: the room as it is, no event, no
// frame.
func TestTheRoomsOwnGameChangesNothing(t *testing.T) {
	f := newFixture(t)
	host := f.player("زين")
	r := f.room(host, xo)
	before := f.events(r.ID)
	got, err := f.s.ChangeGame(f.ctx, host.ID, r.ID, xo)
	if err != nil || got.Game.ID != xo || got.Config.Max != 2 {
		t.Fatalf("the same game: %+v, %v", got, err)
	}
	if frames := f.pub.published(r.ID); len(frames) != 0 {
		t.Fatalf("the same game published %v", kinds(frames))
	}
	if after := f.events(r.ID); len(after) != len(before) {
		t.Fatalf("the same game wrote events: %v", after)
	}
}

// Changing the game is refused in the order docs/ROOMS.md names: who asks,
// the room, then the game.
func TestChangingTheGameIsRefused(t *testing.T) {
	f := newFixture(t)
	host, guest, stranger := f.player("زين"), f.player("سارة"), f.player("نور")
	r := f.room(host, xo)
	f.join(guest, r)

	_, err := f.s.ChangeGame(f.ctx, stranger.ID, r.ID, tap)
	wantCode(t, "a stranger", err, 403, "not_member")
	_, err = f.s.ChangeGame(f.ctx, guest.ID, r.ID, tap)
	wantCode(t, "a player who is not the host", err, 403, "host_only")

	f.start(host, r)
	_, err = f.s.ChangeGame(f.ctx, host.ID, r.ID, tap)
	wantCode(t, "during a round", err, 409, "room_started")
	f.finish(host, r)

	_, err = f.s.ChangeGame(f.ctx, host.ID, r.ID, "no.such-game")
	wantCode(t, "a game that does not exist", err, 404, "not_found")

	solo := manifest("وحيد", 1, 1, enum.HostAuthoritative, enum.StateBlob, false, false)
	biztest.SeedGame(t, f.db, "fixture.solo", solo)
	_, err = f.s.ChangeGame(f.ctx, host.ID, r.ID, "fixture.solo")
	wantField(t, "a game for one", err, "game", "not_a_room_game")

	biztest.SeedGame(t, f.db, "fixture.gone", manifest("مسحوبة", 2, 4, enum.HostPeer, enum.StateBlob, false, false))
	if err := f.db.Exec(`UPDATE games SET listing = ? WHERE id = ?`, enum.Suspended, "fixture.gone").Error; err != nil {
		t.Fatal(err)
	}
	_, err = f.s.ChangeGame(f.ctx, host.ID, r.ID, "fixture.gone")
	wantCode(t, "a suspended game", err, 404, "not_found")

	// Three in a tap room are too many for xo's two seats.
	t3 := f.player("علي")
	big := f.room(f.player("مها"), tap)
	f.join(t3, big)
	f.join(f.player("رنا"), big)
	_, err = f.s.ChangeGame(f.ctx, big.Host, big.ID, xo)
	wantCode(t, "a game too small for the room", err, 409, "too_many_players")

	// A tester's room plays its build, and keeps it.
	tester := f.player("سما")
	f.underTest(tester)
	test := f.room(tester, xo)
	_, err = f.s.ChangeGame(f.ctx, tester.ID, test.ID, tap)
	wantCode(t, "a test room", err, 409, "test_room")

	if _, err := f.s.End(f.ctx, host.ID, r.ID, nil); err != nil {
		t.Fatal(err)
	}
	_, err = f.s.ChangeGame(f.ctx, host.ID, r.ID, tap)
	wantCode(t, "an ended room", err, 409, "room_closed")
}
