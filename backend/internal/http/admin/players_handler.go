package admin

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/jamaa/gathering/backend/internal/biz/friends"
	"github.com/jamaa/gathering/backend/internal/biz/identity"
	"github.com/jamaa/gathering/backend/internal/biz/players"
	"github.com/jamaa/gathering/backend/internal/data/model"
	"github.com/jamaa/gathering/backend/internal/http/authn"
	"github.com/jamaa/gathering/backend/internal/pkg/caller"
	"github.com/jamaa/gathering/backend/internal/pkg/errors"
)

// Players, as the console sees them: the list, one record, and the switch.

type playersRequest struct {
	Q     string `query:"q" maxLength:"24" doc:"The start of a handle."`
	Limit int    `query:"limit" default:"50" minimum:"1" maximum:"200"`
}

type playerRowJSON struct {
	ID        string   `json:"id"`
	Nickname  string   `json:"nickname"`
	Handle    string   `json:"handle"`
	Phone     string   `json:"phone,omitempty"`
	Email     string   `json:"email,omitempty" doc:"The address their Google or Apple sign-in gave (docs/SSO.md); left out when there is none."`
	SignsIn   []string `json:"signs_in_with" enum:"phone,google,apple" doc:"How they sign in: phone when they have a number, then each provider in the order linked; empty for a deleted account."`
	Reports   int      `json:"open_reports" doc:"Open reports naming them (docs/REPORTS.md)."`
	Avatar    string   `json:"avatar"`
	Language  string   `json:"language"`
	Disabled  bool     `json:"disabled"`
	Presence  string   `json:"presence" enum:"online,in_room,offline"`
	CreatedAt *string  `json:"created_at"`
	LastSeen  *string  `json:"last_seen_at" doc:"Their last sign-in or session refresh: within the hour of their last use."`
	LastLogin *string  `json:"last_signed_in_at" doc:"When their newest session began: their last sign-in, or their signup. Null when they have none."`
}

type playersResponse struct {
	Body struct {
		Players []playerRowJSON `json:"players"`
	}
}

// playerDetailJSON is one player's record: the row the list draws, and how
// far they have got (docs/CONSOLE.md, "The dashboard and the players").
type playerDetailJSON struct {
	ID        string          `json:"id"`
	Nickname  string          `json:"nickname"`
	Handle    string          `json:"handle"`
	Phone     string          `json:"phone,omitempty"`
	Email     string          `json:"email,omitempty" doc:"The address their Google or Apple sign-in gave (docs/SSO.md); left out when there is none."`
	SignsIn   []string        `json:"signs_in_with" enum:"phone,google,apple" doc:"How they sign in: phone when they have a number, then each provider in the order linked; empty for a deleted account."`
	Reports   int             `json:"open_reports" doc:"Open reports naming them (docs/REPORTS.md)."`
	Avatar    string          `json:"avatar"`
	Bio       string          `json:"bio" doc:"What they wrote about themselves: other players read it on their card, so a report may be about it."`
	Language  string          `json:"language"`
	Disabled  bool            `json:"disabled"`
	Presence  string          `json:"presence" enum:"online,in_room,offline"`
	CreatedAt *string         `json:"created_at"`
	LastSeen  *string         `json:"last_seen_at" doc:"Their last sign-in or session refresh: within the hour of their last use."`
	LastLogin *string         `json:"last_signed_in_at" doc:"When their newest session began: their last sign-in, or their signup. Null when they have none."`
	Friends   int64           `json:"friends" doc:"Accepted friendships."`
	Rounds    int64           `json:"rounds" doc:"Rounds played: their rows in results."`
	Room      *playerRoomJSON `json:"room" doc:"The open room they are in; null when none."`
}

type playerRoomJSON struct {
	ID   string `json:"id" example:"room_7f3k9d2m8q1x4b6n"`
	Code string `json:"code" example:"K7M2QX"`
}

type playerResponse struct {
	Body playerDetailJSON
}

// playerEditRequest is what an admin may change about a player
// (docs/CONSOLE.md, "Editing a player"). The bounds are the rules' own, so a
// field past them is named by its rule, not by the schema.
type playerEditRequest struct {
	Player string `path:"player" maxLength:"24" example:"ply_7f3k9d2m8q1x4b6n"`
	Body   struct {
		Nickname *string `json:"nickname,omitempty" maxLength:"200" doc:"2 to 20 characters, trimmed."`
		Handle   *string `json:"handle,omitempty" maxLength:"200" doc:"3 to 20 of a-z, 0-9 and _, lowercased. No cooldown, and the player's own is not touched."`
		Bio      *string `json:"bio,omitempty" maxLength:"1000" doc:"At most 120 characters, trimmed; empty clears it."`
		Avatar   *string `json:"avatar,omitempty" maxLength:"32" doc:"A bundled avatar id, or empty for the default picture."`
		Language *string `json:"language,omitempty" maxLength:"8" doc:"ar or en."`
	}
}

type playerBlockPath struct {
	Player  string `path:"player" maxLength:"24" example:"ply_7f3k9d2m8q1x4b6n"`
	Blocked string `path:"blocked" maxLength:"24" example:"ply_2k8d1m4q7x9b3n6f"`
}

type playerBlocksResponse struct {
	Body struct {
		Blocked   []friends.BlockRow `json:"blocked" doc:"Who this player blocked, newest first."`
		BlockedBy []friends.BlockRow `json:"blocked_by" doc:"Who blocked this player, newest first."`
	}
}

func (h *Handler) registerPlayers(api huma.API) {
	admin := map[string]any{authn.ScopeKey: caller.ScopeAdmin}
	write := map[string]any{authn.ScopeKey: caller.ScopeAdmin, authn.RoleKey: "admin"}

	huma.Register(api, huma.Operation{
		OperationID: "admin-players", Method: http.MethodGet, Path: "/v1/admin/players",
		Summary:     "Players",
		Description: "By the start of a handle, or the newest without one; switched-off players included. Presence is read from Redis as the list is built; the email and the ways in from the players' identities, the last sign-in from their sessions, the open reports naming them.",
		Tags:        []string{"admin"}, Metadata: admin,
	}, h.players)

	huma.Register(api, huma.Operation{
		OperationID: "admin-player", Method: http.MethodGet, Path: "/v1/admin/players/{player}",
		Summary:     "One player",
		Description: "The list's row, with their friends, the rounds they have played and the open room they are in.",
		Tags:        []string{"admin"}, Metadata: admin,
	}, h.player)

	huma.Register(api, huma.Operation{
		OperationID: "admin-player-edit", Method: http.MethodPatch, Path: "/v1/admin/players/{player}",
		Summary: "Edit a player",
		Description: "Any of nickname, handle, bio, avatar and language, by the player's own rules but with no handle cooldown; " +
			"answers the record as admin-player does. 404 not_found for nobody or a deleted account, then 422 invalid_fields " +
			"with every problem at once, then 409 handle_taken. The audit line player.edited names each field's from and to.",
		Tags: []string{"admin"}, Metadata: write,
	}, h.editPlayer)

	huma.Register(api, huma.Operation{
		OperationID: "admin-player-blocks", Method: http.MethodGet, Path: "/v1/admin/players/{player}/blocks",
		Summary:     "A player's blocks",
		Description: "Who they blocked and who blocked them, newest first; switched-off players in both, marked. 404 not_found for nobody or a deleted account.",
		Tags:        []string{"admin"}, Metadata: admin,
	}, h.playerBlocks)

	huma.Register(api, huma.Operation{
		OperationID: "admin-player-unblock", Method: http.MethodDelete, Path: "/v1/admin/players/{player}/blocks/{blocked}",
		Summary:     "Lift a player's block",
		Description: "Lifts {player}'s block of {blocked}, as their own unblock does: nothing restored, nobody told. 204 also when there was no such block; the audit line block.lifted only when one went. 404 not_found when {player} is nobody or a deleted account.",
		Tags:        []string{"admin"}, Metadata: write, DefaultStatus: http.StatusNoContent,
	}, h.liftBlock)

	huma.Register(api, huma.Operation{
		OperationID: "admin-player-disable", Method: http.MethodPost, Path: "/v1/admin/players/{player}/disable",
		Summary:     "Switch a player off",
		Description: "They cannot sign in again and are not found by anybody. Every session they hold ends now, and so do their games' tokens; they are taken out of an open room, and their socket closes. 404 not_found for nobody or a deleted account.",
		Tags:        []string{"admin"}, Metadata: write, DefaultStatus: http.StatusNoContent,
	}, h.disable)

	huma.Register(api, huma.Operation{
		OperationID: "admin-player-enable", Method: http.MethodPost, Path: "/v1/admin/players/{player}/enable",
		Summary:     "Switch a player back on",
		Description: "They may sign in again; nothing they held comes back. 404 not_found for nobody or a deleted account.",
		Tags:        []string{"admin"}, Metadata: write, DefaultStatus: http.StatusNoContent,
	}, h.enable)
}

// facts are what the list and the record read beside the players' rows:
// their identities, their last sign-ins and their open reports, one query
// each for the whole page.
type facts struct {
	linked  map[string]identity.Linked
	logins  map[string]time.Time
	reports map[string]int
}

func (h *Handler) facts(ctx context.Context, ids []string) (facts, error) {
	linked, err := h.Players.Linked(ctx, ids)
	if err != nil {
		return facts{}, errors.Internal(err)
	}
	logins, err := h.Sessions.LastSignIns(ctx, ids)
	if err != nil {
		return facts{}, errors.Internal(err)
	}
	open, err := h.Reports.OpenAgainst(ctx, ids)
	if err != nil {
		return facts{}, err
	}
	return facts{linked: linked, logins: logins, reports: open}, nil
}

// row is one player as the list draws them, with their facts.
func (h *Handler) row(ctx context.Context, p *model.Player, f facts) playerRowJSON {
	linked := f.linked[p.ID]
	out := playerRowJSON{
		ID: p.ID, Nickname: p.Nickname, Handle: p.Handle, Email: linked.Email, Avatar: p.AvatarKey,
		SignsIn: []string{}, Reports: f.reports[p.ID],
		Language: string(p.Language), Disabled: p.Disabled, Presence: "offline",
		LastSeen: stamp(p.LastSeenAt),
	}
	if p.Phone != nil {
		out.SignsIn = append(out.SignsIn, "phone")
	}
	for _, provider := range linked.Providers {
		out.SignsIn = append(out.SignsIn, string(provider))
	}
	if at, ok := f.logins[p.ID]; ok {
		out.LastLogin = stamp(&at)
	}
	created := p.CreatedAt
	out.CreatedAt = stamp(&created)
	if p.Phone != nil {
		out.Phone = *p.Phone
	}
	if h.Presence != nil {
		if st, err := h.Presence.Of(ctx, []string{p.ID}); err == nil {
			out.Presence = st[p.ID].State
		}
	}
	return out
}

func (h *Handler) players(ctx context.Context, in *playersRequest) (*playersResponse, error) {
	q := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(in.Q, "@")))
	rows, err := h.Players.List(ctx, q, in.Limit)
	if err != nil {
		return nil, errors.Internal(err)
	}
	ids := make([]string, len(rows))
	for i := range rows {
		ids[i] = rows[i].ID
	}
	f, err := h.facts(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := &playersResponse{}
	out.Body.Players = make([]playerRowJSON, 0, len(rows))
	for i := range rows {
		out.Body.Players = append(out.Body.Players, h.row(ctx, &rows[i], f))
	}
	return out, nil
}

func (h *Handler) player(ctx context.Context, in *playerPath) (*playerResponse, error) {
	p, err := h.Players.ByID(ctx, in.Player)
	if err != nil {
		return nil, errors.Internal(err)
	}
	if p == nil {
		return nil, errors.NotFound("not_found")
	}
	tally, err := h.Dashboard.Tally(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	f, err := h.facts(ctx, []string{p.ID})
	if err != nil {
		return nil, err
	}
	row := h.row(ctx, p, f)
	out := &playerResponse{Body: playerDetailJSON{
		ID: row.ID, Nickname: row.Nickname, Handle: row.Handle, Phone: row.Phone, Email: row.Email,
		SignsIn: row.SignsIn, Reports: row.Reports, Avatar: row.Avatar, Bio: p.Bio,
		Language: row.Language, Disabled: row.Disabled, Presence: row.Presence, CreatedAt: row.CreatedAt,
		LastSeen: row.LastSeen, LastLogin: row.LastLogin, Friends: tally.Friends, Rounds: tally.Rounds,
	}}
	if tally.Room != nil {
		out.Body.Room = &playerRoomJSON{ID: tally.Room.ID, Code: tally.Room.Code}
	}
	return out, nil
}

func (h *Handler) editPlayer(ctx context.Context, in *playerEditRequest) (*playerResponse, error) {
	err := h.Profiles.Moderate(ctx, actor(ctx), in.Player, players.Update{
		Nickname: in.Body.Nickname,
		Handle:   in.Body.Handle,
		Bio:      in.Body.Bio,
		Avatar:   in.Body.Avatar,
		Language: in.Body.Language,
	})
	if err != nil {
		return nil, err
	}
	return h.player(ctx, &playerPath{Player: in.Player})
}

func (h *Handler) playerBlocks(ctx context.Context, in *playerPath) (*playerBlocksResponse, error) {
	blocked, by, err := h.Friends.Blocks(ctx, in.Player)
	if err != nil {
		return nil, err
	}
	out := &playerBlocksResponse{}
	out.Body.Blocked, out.Body.BlockedBy = blocked, by
	return out, nil
}

func (h *Handler) liftBlock(ctx context.Context, in *playerBlockPath) (*noContent, error) {
	return nil, h.Friends.Lift(ctx, actor(ctx), in.Player, in.Blocked)
}

func (h *Handler) disable(ctx context.Context, in *playerPath) (*noContent, error) {
	return nil, h.Switch.Off(ctx, actor(ctx), in.Player)
}

func (h *Handler) enable(ctx context.Context, in *playerPath) (*noContent, error) {
	return nil, h.Switch.On(ctx, actor(ctx), in.Player)
}
