package players

import (
	"context"

	"github.com/jamaa/gathering/backend/internal/data/enum"
	"github.com/jamaa/gathering/backend/internal/data/model"
	"github.com/jamaa/gathering/backend/internal/pkg/errors"
)

// Privacy is a player's privacy settings (docs/FRIENDS.md, "A player's card
// and their privacy").
type Privacy struct {
	Profile  enum.ProfileVisibility  `json:"profile" enum:"everyone,friends,only_me" doc:"Who sees the bio, the games played and the scores on the card: anybody signed in, accepted friends, nobody else."`
	Presence enum.PresenceVisibility `json:"presence" enum:"friends,nobody" doc:"Whether friends see the player online or in a room; nobody reads them offline."`
	Requests enum.RequestsFrom       `json:"requests" enum:"everyone,friends_of_friends,nobody" doc:"Who may ask to be friends; a new request from anybody else is refused requests_closed."`
}

// PrivacyUpdate is what PATCH /v1/me/privacy may carry. A nil field is left
// alone.
type PrivacyUpdate struct {
	Profile  *string
	Presence *string
	Requests *string
}

// PrivacyOf is the player's settings as they stand, the defaults for any
// not set.
func PrivacyOf(p *model.Player) Privacy {
	return Privacy{Profile: p.ProfileFor(), Presence: p.PresenceFor(), Requests: p.RequestsFor()}
}

// Privacy is the signed-in player's settings.
func (p *Profiles) Privacy(ctx context.Context, id string) (*Privacy, error) {
	pl, err := p.Me(ctx, id)
	if err != nil {
		return nil, err
	}
	out := PrivacyOf(pl)
	return &out, nil
}

// EditPrivacy changes any of the settings, every unknown value reported at
// once, and answers them all as they now stand. Only the player sets them:
// the console's edit does not carry them.
func (p *Profiles) EditPrivacy(ctx context.Context, id string, in PrivacyUpdate) (*Privacy, error) {
	pl, err := p.Me(ctx, id)
	if err != nil {
		return nil, err
	}
	bad := map[string]string{}
	set := map[string]any{}
	if in.Profile != nil {
		if v := enum.ProfileVisibility(*in.Profile); v.Valid() {
			set["privacy_profile"], pl.PrivacyProfile = string(v), v
		} else {
			bad["profile"] = "unknown"
		}
	}
	if in.Presence != nil {
		if v := enum.PresenceVisibility(*in.Presence); v.Valid() {
			set["privacy_presence"], pl.PrivacyPresence = string(v), v
		} else {
			bad["presence"] = "unknown"
		}
	}
	if in.Requests != nil {
		if v := enum.RequestsFrom(*in.Requests); v.Valid() {
			set["privacy_requests"], pl.PrivacyRequests = string(v), v
		} else {
			bad["requests"] = "unknown"
		}
	}
	if len(bad) > 0 {
		return nil, errors.Invalid(bad)
	}
	if err := p.Players.Set(ctx, id, set); err != nil {
		return nil, errors.Internal(err)
	}
	out := PrivacyOf(pl)
	return &out, nil
}
