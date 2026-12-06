//go:build e2e

package e2e

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"
)

// TestChangingTheGame plays a round of one studio game, has the host change
// the room to another between rounds, and plays the next round in it: both
// sockets hear the change, a launch follows the room's game, round 2's ticket
// is the new game's, and each round's results name the game that played it
// (docs/ROOMS.md, "Changing the game").
func TestChangingTheGame(t *testing.T) {
	stamp := strconv.FormatInt(time.Now().UnixNano(), 36)
	first, second := "sweep.first"+stamp, "sweep.second"+stamp

	admin := newClient(t)
	admin.origin = console
	admin.call("POST", "/v1/admin/session/dev", map[string]any{"name": "sweep"}, 200, nil)
	for _, id := range []string{first, second} {
		studio := serveStudio(t, id)
		admin.call("POST", "/v1/admin/games", map[string]any{"url": studio + "/"}, 201, nil)
		admin.call("PATCH", "/v1/admin/games/"+id, map[string]any{"tagline": "غرفة تبدّل لعبتها", "category": "brain"}, 200, nil)
		admin.upload("PUT", "/v1/admin/games/"+id+"/icon", "icon.png", "image/png", tinyPNG(t), 200, nil)
		admin.call("POST", "/v1/admin/games/"+id+"/publish", nil, 200, nil)
		t.Cleanup(func() {
			admin.call("POST", "/v1/admin/games/"+id+"/suspend", map[string]any{"reason": "the sweep is over"}, 200, nil)
		})
	}

	a, pa := player(t, "زين")
	b, pb := player(t, "Mariam")
	aID, bID := pa["id"].(string), pb["id"].(string)

	var room roomJSON
	a.call("POST", "/v1/rooms", map[string]any{"game": first}, 201, &room)
	b.call("POST", "/v1/rooms/join", map[string]any{"code": room.Code}, 200, nil)
	sa := connect(t, a, room.ID, 0, false)
	sb := connect(t, b, room.ID, 0, false)
	sa.expect("hello")
	sb.expect("hello")

	// Round 1, in the first game.
	a.call("POST", "/v1/rooms/"+room.ID+"/start", nil, 200, nil)
	a.call("POST", "/v1/rooms/"+room.ID+"/finish", map[string]any{"scores": []map[string]any{
		{"player": aID, "score": 3}, {"player": bID, "score": 1},
	}}, 200, nil)
	for _, s := range []*socket{sa, sb} {
		s.expect("started")
		s.expect("finished")
	}

	// Only the host changes it; the host does, and both sockets hear it.
	var refused errorJSON
	b.call("POST", "/v1/rooms/"+room.ID+"/game", map[string]any{"game": second}, 403, &refused)
	if refused.Error != "host_only" {
		t.Fatalf("a player changing the game: %+v", refused)
	}
	var changed roomJSON
	a.call("POST", "/v1/rooms/"+room.ID+"/game", map[string]any{"game": second}, 200, &changed)
	if changed.Game.ID != second || changed.Code != room.Code || changed.Status != "lobby" || changed.Round != 1 ||
		len(changed.Members) != 2 || changed.Config.Max != 2 {
		t.Fatalf("the room after the change: %+v", changed)
	}
	for _, s := range []*socket{sa, sb} {
		f := s.expect("game")
		var g struct {
			Game struct {
				ID string `json:"id"`
			} `json:"game"`
			Config struct {
				Max int `json:"max"`
			} `json:"config"`
		}
		if err := json.Unmarshal(f.raw, &g); err != nil || g.Game.ID != second || g.Config.Max != 2 ||
			f.By == nil || *f.By != aID || f.Seq == 0 {
			t.Fatalf("%s's game frame: %s", s.who, f.raw)
		}
	}
	t.Logf("ok   the host changed %s from %s to %s; both sockets heard game", room.Code, first, second)

	// A launch follows the room's game now.
	b.call("POST", "/v1/games/"+first+"/session?room="+room.ID, nil, 422, &refused)
	if refused.Error != "invalid_fields" || refused.Fields["room"] != "another_game" {
		t.Fatalf("opening the earlier game into the room: %+v", refused)
	}
	b.call("POST", "/v1/games/"+second+"/session?room="+room.ID, nil, 200, nil)

	// Round 2, in the second game: its ticket and its results are that game's.
	a.call("POST", "/v1/rooms/"+room.ID+"/start", nil, 200, nil)
	sa.expect("started")
	sb.expect("started")
	var ticket struct {
		Token string `json:"token"`
	}
	b.call("GET", "/v1/rooms/"+room.ID+"/ticket", nil, 200, &ticket)
	if claims := verifyTicket(t, ticket.Token, second); claims["round"] != float64(2) {
		t.Fatalf("round 2's ticket: %v", claims)
	}
	a.call("POST", "/v1/rooms/"+room.ID+"/finish", map[string]any{"scores": []map[string]any{
		{"player": bID, "score": 5}, {"player": aID, "score": 2},
	}}, 200, nil)
	sa.expect("finished")
	sb.expect("finished")
	for round, want := range map[int]string{1: first, 2: second} {
		var sheet sheetJSON
		a.call("GET", "/v1/rooms/"+room.ID+"/results?round="+strconv.Itoa(round), nil, 200, &sheet)
		if sheet.Round != round || sheet.Game.ID != want || len(sheet.Results) != 2 {
			t.Fatalf("round %d's results: %+v", round, sheet)
		}
	}
	t.Logf("ok   round 2 played in %s: its ticket and its results name it, round 1's still name %s", second, first)
	a.call("POST", "/v1/rooms/"+room.ID+"/end", nil, 200, nil)
}
