//go:build e2e

package e2e

import "testing"

// A player's privacy and the card (docs/FRIENDS.md, "A player's card and
// their privacy"): the defaults; the card's stats, games and scores shown
// to anybody; the profile kept to friends, then to its owner; requests
// closed and opened to friends of friends; presence hidden from a friend;
// an unknown value refused with every field named.
func TestPrivacy(t *testing.T) {
	a, pa := player(t, "زين")
	b, pb := player(t, "Mariam")
	c, pc := player(t, "Ali")
	aID, bID, cID := pa["id"].(string), pb["id"].(string), pc["id"].(string)

	type privacyJSON struct {
		Profile  string `json:"profile"`
		Presence string `json:"presence"`
		Requests string `json:"requests"`
	}
	type cardJSON struct {
		Bio          string          `json:"bio"`
		Friendship   string          `json:"friendship"`
		Stats        *map[string]int `json:"stats"`
		Games        []any           `json:"games"`
		Scores       []any           `json:"scores"`
		Private      string          `json:"private"`
		RequestsOpen bool            `json:"requests_open"`
		Presence     *struct {
			State string `json:"state"`
		} `json:"presence"`
	}

	var p privacyJSON
	b.call("GET", "/v1/me/privacy", nil, 200, &p)
	if p != (privacyJSON{Profile: "everyone", Presence: "friends", Requests: "everyone"}) {
		t.Fatalf("the defaults: %+v", p)
	}
	b.call("PATCH", "/v1/me", map[string]any{"bio": "أحب الدومينو"}, 200, nil)
	var card cardJSON
	a.call("GET", "/v1/players/"+bID, nil, 200, &card)
	if card.Private != "" || card.Bio != "أحب الدومينو" || card.Stats == nil || (*card.Stats)["rounds"] != 0 ||
		card.Games == nil || card.Scores == nil || !card.RequestsOpen {
		t.Fatalf("a stranger's card by default: %+v", card)
	}
	t.Logf("ok   the defaults; a stranger's card carries the bio, stats {rounds 0}, games [] and scores []")

	// B keeps the profile to friends: A, a stranger, sees no bio and no stats.
	b.call("PATCH", "/v1/me/privacy", map[string]any{"profile": "friends"}, 200, &p)
	if p.Profile != "friends" || p.Presence != "friends" {
		t.Fatalf("one changed: %+v", p)
	}
	card = cardJSON{}
	a.call("GET", "/v1/players/"+bID, nil, 200, &card)
	if card.Private != "friends" || card.Bio != "" || card.Stats != nil || len(card.Games) != 0 {
		t.Fatalf("kept to friends: %+v", card)
	}
	t.Logf("ok   profile friends: a stranger reads private friends, no bio, stats null")

	// B takes no requests: A's is refused, and the card said so.
	b.call("PATCH", "/v1/me/privacy", map[string]any{"requests": "nobody"}, 200, nil)
	card = cardJSON{}
	a.call("GET", "/v1/players/"+bID, nil, 200, &card)
	if card.RequestsOpen {
		t.Fatalf("requests nobody: %+v", card)
	}
	var refused errorJSON
	a.call("POST", "/v1/friends/requests", map[string]any{"player": bID}, 403, &refused)
	if refused.Error != "requests_closed" {
		t.Fatalf("a request to nobody: %+v", refused)
	}
	t.Logf("ok   requests nobody: requests_open false, a request 403 requests_closed")

	// Friends of friends: C, a friend of B's (B asked), lets A in once A and
	// C are friends.
	b.call("PATCH", "/v1/me/privacy", map[string]any{"requests": "friends_of_friends"}, 200, nil)
	b.call("POST", "/v1/friends/requests", map[string]any{"player": cID}, 201, nil)
	c.call("POST", "/v1/friends/requests/"+bID+"/accept", nil, 200, nil)
	a.call("POST", "/v1/friends/requests", map[string]any{"player": bID}, 403, &refused)
	a.call("POST", "/v1/friends/requests", map[string]any{"player": cID}, 201, nil)
	c.call("POST", "/v1/friends/requests/"+aID+"/accept", nil, 200, nil)
	a.call("POST", "/v1/friends/requests", map[string]any{"player": bID}, 201, nil)
	b.call("POST", "/v1/friends/requests/"+aID+"/accept", nil, 200, nil)
	t.Logf("ok   requests friends_of_friends: refused with no friend shared, taken once C is shared")

	// Now friends: A sees the profile kept to friends, and B online until B
	// hides it.
	b.call("PUT", "/v1/me/presence", nil, 204, nil)
	card = cardJSON{}
	a.call("GET", "/v1/players/"+bID, nil, 200, &card)
	if card.Private != "" || card.Bio != "أحب الدومينو" || card.Presence == nil || card.Presence.State != "online" {
		t.Fatalf("a friend's card: %+v", card)
	}
	b.call("PATCH", "/v1/me/privacy", map[string]any{"presence": "nobody", "profile": "only_me"}, 200, nil)
	card = cardJSON{}
	a.call("GET", "/v1/players/"+bID, nil, 200, &card)
	if card.Private != "only_me" || card.Presence == nil || card.Presence.State != "offline" {
		t.Fatalf("hidden from a friend: %+v", card)
	}
	var mine cardJSON
	b.call("GET", "/v1/players/"+bID, nil, 200, &mine)
	if mine.Private != "" || mine.Bio != "أحب الدومينو" || mine.Stats == nil {
		t.Fatalf("one's own card: %+v", mine)
	}
	t.Logf("ok   a friend sees the profile and B online; profile only_me and presence nobody hide both; B's own card shows all")

	var bad errorJSON
	b.call("PATCH", "/v1/me/privacy", map[string]any{"profile": "strangers", "requests": "maybe"}, 422, &bad)
	if bad.Error != "invalid_fields" || bad.Fields["profile"] != "unknown" || bad.Fields["requests"] != "unknown" {
		t.Fatalf("unknown values: %+v", bad)
	}
	t.Logf("ok   unknown values: 422 profile and requests unknown")
}
