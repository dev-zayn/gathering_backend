package player

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/jamaa/gathering/backend/internal/biz/players"
	"github.com/jamaa/gathering/backend/internal/http/authn"
	"github.com/jamaa/gathering/backend/internal/pkg/caller"
)

// The player's privacy settings (docs/FRIENDS.md, "A player's card and their
// privacy").

type privacyResponse struct {
	Body *players.Privacy
}

type privacyUpdateRequest struct {
	Body struct {
		// No enum tags: a value not listed is the platform's own
		// `<field>: unknown`, as docs/FRIENDS.md says.
		Profile  *string `json:"profile,omitempty" maxLength:"24" doc:"everyone, friends or only_me."`
		Presence *string `json:"presence,omitempty" maxLength:"24" doc:"friends or nobody."`
		Requests *string `json:"requests,omitempty" maxLength:"24" doc:"everyone, friends_of_friends or nobody."`
	}
}

func (h *Handler) registerPrivacy(api huma.API) {
	session := map[string]any{authn.ScopeKey: caller.ScopeSession}

	huma.Register(api, huma.Operation{
		OperationID: "me-privacy", Method: http.MethodGet, Path: "/v1/me/privacy",
		Summary: "My privacy settings",
		Description: "Who sees the bio, the games played and the scores on the player's card; whether " +
			"friends see them online; who may ask to be friends.",
		Tags: []string{"me"}, Metadata: session,
	}, h.privacy)

	huma.Register(api, huma.Operation{
		OperationID: "me-privacy-edit", Method: http.MethodPatch, Path: "/v1/me/privacy",
		Summary: "Change my privacy settings",
		Description: "Any of the three, alone or together; the answer is all three as they now stand. " +
			"A value not listed is invalid_fields with <field>: unknown.",
		Tags: []string{"me"}, Metadata: session,
	}, h.editPrivacy)
}

func (h *Handler) privacy(ctx context.Context, _ *struct{}) (*privacyResponse, error) {
	p, err := h.Profiles.Privacy(ctx, caller.FromContext(ctx).Subject)
	if err != nil {
		return nil, err
	}
	return &privacyResponse{Body: p}, nil
}

func (h *Handler) editPrivacy(ctx context.Context, in *privacyUpdateRequest) (*privacyResponse, error) {
	p, err := h.Profiles.EditPrivacy(ctx, caller.FromContext(ctx).Subject, players.PrivacyUpdate{
		Profile:  in.Body.Profile,
		Presence: in.Body.Presence,
		Requests: in.Body.Requests,
	})
	if err != nil {
		return nil, err
	}
	return &privacyResponse{Body: p}, nil
}
