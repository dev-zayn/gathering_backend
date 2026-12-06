package friends

import (
	"net/http"
	"testing"
	"time"

	"github.com/jamaa/gathering/backend/internal/biz/biztest"
	"github.com/jamaa/gathering/backend/internal/biz/identity"
	"github.com/jamaa/gathering/backend/internal/biz/players"
	"github.com/jamaa/gathering/backend/internal/data/enum"
	"github.com/jamaa/gathering/backend/internal/data/model"
)

// set changes p's privacy as the player would.
func (f *fixture) set(p *model.Player, profile, presence, requests string) {
	f.t.Helper()
	in := players.PrivacyUpdate{}
	if profile != "" {
		in.Profile = &profile
	}
	if presence != "" {
		in.Presence = &presence
	}
	if requests != "" {
		in.Requests = &requests
	}
	if _, err := f.profiles().EditPrivacy(f.ctx, p.ID, in); err != nil {
		f.t.Fatalf("privacy: %v", err)
	}
}

func (f *fixture) profiles() *players.Profiles {
	return &players.Profiles{Players: identity.NewPlayerStore(f.db)}
}

func (f *fixture) best(game, board string, p *model.Player, best float64, at time.Time) {
	f.t.Helper()
	err := f.db.Create(&model.BestScore{
		GameID: game, Board: board, PlayerID: p.ID, Best: best, Plays: 3,
		BestAt: at.UTC().Truncate(time.Microsecond), LastAt: at.UTC().Truncate(time.Microsecond),
	}).Error
	if err != nil {
		f.t.Fatal(err)
	}
}

// The card carries what a player played: every round in stats, the store's
// games they played most, and their bests alone, newest first.
func TestTheCardShowsGamesAndScores(t *testing.T) {
	f := newFixture(t)
	gone := biztest.SeedGame(t, f.db, "fixture.gone", manifest("لعبة راحت"))
	if err := f.db.Model(gone).Update("listing", enum.Suspended).Error; err != nil {
		t.Fatal(err)
	}
	viewer, sara := f.player("علي"), f.player("سارة")
	if err := f.db.Model(sara).Update("bio", "أحب الإكس أو").Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	f.result(xo, sara, 10, 1, now.Add(-3*time.Hour))
	f.result(xo, sara, 5, 2, now.Add(-2*time.Hour))
	f.result(xo, sara, 9, 1, now.Add(-time.Hour))
	f.result(tap, sara, 30, 1, now)
	f.result(gone.ID, sara, 1, 3, now)
	f.best(tap, "classic", sara, 3120, now.Add(-time.Hour))
	f.best(gone.ID, "classic", sara, 50, now)
	f.best(xo, "solo", sara, 7, now.Add(-2*time.Hour))

	c := f.card(viewer, sara.ID)
	if c.Private != "" || c.Bio != "أحب الإكس أو" {
		t.Fatalf("shown to anybody: private %q bio %q", c.Private, c.Bio)
	}
	if c.Stats == nil || *c.Stats != (CardStats{Rounds: 5, Wins: 3, Games: 3}) {
		t.Fatalf("stats: %+v", c.Stats)
	}
	if len(c.Games) != 2 || c.Games[0].Game.ID != xo || c.Games[0].Rounds != 3 || c.Games[0].Wins != 2 ||
		c.Games[1].Game.ID != tap || c.Games[1].Rounds != 1 || c.Games[1].Wins != 1 {
		t.Fatalf("games (most played, store's only): %+v", c.Games)
	}
	if c.Games[0].Game.Name != "إكس أو" || c.Games[0].LastPlayedAt == "" {
		t.Fatalf("a game's tile and last round: %+v", c.Games[0])
	}
	if len(c.Scores) != 2 || c.Scores[0].Game.ID != tap || c.Scores[0].Board != "classic" || c.Scores[0].Best != 3120 ||
		c.Scores[1].Game.ID != xo || c.Scores[1].Board != "solo" {
		t.Fatalf("scores (newest best first, store's only): %+v", c.Scores)
	}
	if !c.RequestsOpen {
		t.Fatal("anybody may ask by default")
	}

	// Nothing played: zeros and empty lists, never null lists.
	fresh := f.card(sara, viewer.ID)
	if fresh.Stats == nil || *fresh.Stats != (CardStats{}) || fresh.Games == nil || fresh.Scores == nil {
		t.Fatalf("a player with nothing: %+v", fresh)
	}
}

// profile decides who sees the bio, the stats, the games and the scores;
// the player always sees their own.
func TestTheProfileSetting(t *testing.T) {
	f := newFixture(t)
	stranger, friend, sara := f.player("علي"), f.player("حسن"), f.player("سارة")
	f.friends(friend, sara)
	if err := f.db.Model(sara).Update("bio", "مرحبا").Error; err != nil {
		t.Fatal(err)
	}
	f.result(xo, sara, 10, 1, time.Now())

	hidden := func(c *PlayerCard, private string) {
		t.Helper()
		if c.Private != private || c.Bio != "" || c.Stats != nil || len(c.Games) != 0 || len(c.Scores) != 0 {
			t.Fatalf("want hidden (%s): %+v", private, c)
		}
		if c.Nickname != "سارة" || c.Handle == "" {
			t.Fatalf("the name and handle are always shown: %+v", c.Card)
		}
	}
	shown := func(c *PlayerCard) {
		t.Helper()
		if c.Private != "" || c.Bio != "مرحبا" || c.Stats == nil || len(c.Games) != 1 {
			t.Fatalf("want shown: %+v", c)
		}
	}

	f.set(sara, "friends", "", "")
	hidden(f.card(stranger, sara.ID), "friends")
	shown(f.card(friend, sara.ID))
	shown(f.card(sara, sara.ID))

	f.set(sara, "only_me", "", "")
	hidden(f.card(stranger, sara.ID), "only_me")
	hidden(f.card(friend, sara.ID), "only_me")
	shown(f.card(sara, sara.ID))

	f.set(sara, "everyone", "", "")
	shown(f.card(stranger, sara.ID))
}

// presence nobody: every friend reads the player offline, with no room.
func TestThePresenceSetting(t *testing.T) {
	f := newFixture(t)
	ali, sara := f.player("علي"), f.player("سارة")
	f.friends(ali, sara)
	roomID, _ := f.room(xo, "lobby", sara)
	f.presence.set(sara.ID, players.State{State: players.InRoom, Room: roomID})

	if st := f.card(ali, sara.ID).Presence; st == nil || st.State != players.InRoom {
		t.Fatalf("before: %+v", st)
	}
	f.set(sara, "", "nobody", "")
	if st := f.card(ali, sara.ID).Presence; st == nil || st.State != players.Offline || st.Room != nil {
		t.Fatalf("hidden on the card: %+v", st)
	}
	list, err := f.s.Friends(f.ctx, ali.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Presence.State != players.Offline || list[0].Presence.Room != nil {
		t.Fatalf("hidden in the list: %+v", list)
	}
	f.set(sara, "", "friends", "")
	if st := f.card(ali, sara.ID).Presence; st == nil || st.State != players.InRoom {
		t.Fatalf("shown again: %+v", st)
	}
}

// requests decides who may ask: a request that would be new is refused
// requests_closed; one to somebody who already asked still accepts.
func TestTheRequestsSetting(t *testing.T) {
	f := newFixture(t)
	ali, sara, mutualFriend := f.player("علي"), f.player("سارة"), f.player("حسن")

	f.set(sara, "", "", "nobody")
	if f.card(ali, sara.ID).RequestsOpen {
		t.Fatal("nobody: requests_open false")
	}
	_, _, err := f.s.Request(f.ctx, ali.ID, sara.ID)
	wantCode(t, "nobody", err, http.StatusForbidden, "requests_closed")
	if f.row(ali, sara) != nil {
		t.Fatal("a refused request leaves no row")
	}

	f.set(sara, "", "", "friends_of_friends")
	_, _, err = f.s.Request(f.ctx, ali.ID, sara.ID)
	wantCode(t, "no friend shared", err, http.StatusForbidden, "requests_closed")
	f.friends(ali, mutualFriend)
	f.friends(sara, mutualFriend) // she asks: her own setting is about others asking her
	if !f.card(ali, sara.ID).RequestsOpen {
		t.Fatal("a friend shared: requests_open")
	}
	if standing, created, err := f.s.Request(f.ctx, ali.ID, sara.ID); err != nil || standing != Requested || !created {
		t.Fatalf("a friend shared: %s %v %v", standing, created, err)
	}

	// Sara takes no requests, but asked Omar herself: Omar's asking back is
	// her own request accepted.
	omar := f.player("عمر")
	f.set(sara, "", "", "nobody")
	if _, _, err := f.s.Request(f.ctx, sara.ID, omar.ID); err != nil {
		t.Fatal(err)
	}
	if !f.card(omar, sara.ID).RequestsOpen {
		t.Fatal("she asked: not a new request")
	}
	if standing, _, err := f.s.Request(f.ctx, omar.ID, sara.ID); err != nil || standing != Friends {
		t.Fatalf("asking back: %s %v", standing, err)
	}
}

// The settings: the defaults, a partial change, unknown values refused
// together.
func TestEditingPrivacy(t *testing.T) {
	f := newFixture(t)
	sara := f.player("سارة")
	got, err := f.profiles().Privacy(f.ctx, sara.ID)
	if err != nil {
		t.Fatal(err)
	}
	if *got != (players.Privacy{Profile: enum.ProfileEveryone, Presence: enum.PresenceFriends, Requests: enum.RequestsEveryone}) {
		t.Fatalf("defaults: %+v", got)
	}
	nobody := "nobody"
	got, err = f.profiles().EditPrivacy(f.ctx, sara.ID, players.PrivacyUpdate{Presence: &nobody})
	if err != nil || got.Presence != enum.PresenceNobody || got.Profile != enum.ProfileEveryone {
		t.Fatalf("one changed: %+v %v", got, err)
	}
	again, _ := f.profiles().Privacy(f.ctx, sara.ID)
	if again.Presence != enum.PresenceNobody {
		t.Fatalf("kept: %+v", again)
	}
	bad, worse := "strangers", "maybe"
	_, err = f.profiles().EditPrivacy(f.ctx, sara.ID, players.PrivacyUpdate{Profile: &bad, Requests: &worse, Presence: &nobody})
	wantField(t, "profile", err, "profile", "unknown")
	wantField(t, "requests", err, "requests", "unknown")
	if e := refusal(err); e.Fields["presence"] != "" {
		t.Fatalf("a good value is no problem: %+v", e.Fields)
	}
}
