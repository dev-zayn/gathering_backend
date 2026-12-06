package players

import (
	"context"
	stderrors "errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jamaa/gathering/backend/internal/biz/audit"
	"github.com/jamaa/gathering/backend/internal/biz/identity"
	"github.com/jamaa/gathering/backend/internal/data"
	"github.com/jamaa/gathering/backend/internal/data/enum"
	"github.com/jamaa/gathering/backend/internal/data/model"
	"github.com/jamaa/gathering/backend/internal/pkg/errors"
	applog "github.com/jamaa/gathering/backend/internal/pkg/log"
)

// Profiles is the record as its owner edits it and as others read it.
type Profiles struct {
	Players *identity.PlayerStore
	Audit   audit.Log

	// Tx holds an admin's edit in one transaction with the player's row
	// locked (Moderate).
	Tx *data.Tx

	// HandleCooldown is how long a changed @name is kept before it may change
	// again: friends search by it, and a name that moves every day is a name
	// nobody finds.
	HandleCooldown time.Duration
}

// Update is what PATCH /v1/me, and the console's edit, may carry. A nil
// field is left alone.
type Update struct {
	Nickname *string
	Handle   *string
	Bio      *string
	Avatar   *string
	Language *string
}

var (
	handleRe = regexp.MustCompile(`^[a-z0-9_]{3,20}$`)
	avatarRe = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
)

// Limits on what a profile holds. The nickname is what sits under an avatar in
// a seat, so it is short.
const (
	MinNickname = 2
	MaxNickname = 20
	MaxBio      = 120
)

// Me is the signed-in player's own record. A token whose player is gone is a
// token that opens nothing.
func (p *Profiles) Me(ctx context.Context, id string) (*model.Player, error) {
	pl, err := p.Players.ByID(ctx, id)
	if err != nil {
		return nil, errors.Internal(err)
	}
	if pl == nil {
		return nil, errors.Unauthorized("invalid_token")
	}
	return pl, nil
}

// Edit applies an Update, every problem reported at once.
func (p *Profiles) Edit(ctx context.Context, id string, in Update) (*model.Player, error) {
	pl, err := p.Me(ctx, id)
	if err != nil {
		return nil, err
	}

	f, bad := clean(in, false)
	changed := map[string]any{}
	now := time.Now()

	if f.nickname != nil {
		pl.Nickname = *f.nickname
		changed["nickname"] = *f.nickname
	}
	if f.bio != nil {
		pl.Bio = *f.bio
	}
	if f.avatar != nil {
		// A bundled avatar: an id the app ships. Uploaded pictures carry a
		// key with a slash and are set by the upload, never here.
		pl.AvatarKey = *f.avatar
	}
	if f.language != nil {
		pl.Language = enum.Language(*f.language)
	}
	if f.handle != nil {
		h := *f.handle
		switch {
		case h == pl.Handle:
			// The same name: nothing to do, and no cooldown spent.
		case pl.HandleChangedAt != nil && now.Sub(*pl.HandleChangedAt) < p.HandleCooldown:
			return nil, errors.Conflict("handle_cooldown")
		default:
			taken, err := p.Players.HandleTaken(ctx, h)
			if err != nil {
				return nil, errors.Internal(err)
			}
			if taken {
				return nil, errors.Conflict("handle_taken")
			}
			pl.Handle = h
			pl.HandleChangedAt = &now
			changed["handle"] = h
		}
	}
	if len(bad) > 0 {
		return nil, errors.Invalid(bad)
	}

	if err := p.Players.Update(ctx, pl); err != nil {
		return nil, errors.Internal(err)
	}
	if len(changed) > 0 {
		p.record(ctx, pl.ID, model.ActionProfileEdited, pl.ID, changed)
	}
	return pl, nil
}

// Moderate is an admin's edit from the console (docs/CONSOLE.md, "Editing a
// player"): the player's own rules, but the handle has no cooldown and its
// clock is not touched, and an empty avatar is the default picture. Under
// the row lock, only the columns that change are written. The console reads
// the record afterwards, so nothing is answered.
func (p *Profiles) Moderate(ctx context.Context, adminID, playerID string, in Update) error {
	f, bad := clean(in, true)
	changed := map[string]any{}
	err := p.Tx.Do(ctx, func(ctx context.Context) error {
		pl, err := p.Players.Lock(ctx, playerID)
		if err != nil {
			return err
		}
		if pl == nil {
			return errors.NotFound("not_found")
		}
		if len(bad) > 0 {
			return errors.Invalid(bad)
		}

		columns := map[string]any{}
		note := func(field, column, from string, to *string) {
			if to == nil || *to == from {
				return
			}
			columns[column] = *to
			changed[field] = map[string]any{"from": from, "to": *to}
		}
		note("nickname", "nickname", pl.Nickname, f.nickname)
		note("handle", "handle", pl.Handle, f.handle)
		note("bio", "bio", pl.Bio, f.bio)
		note("avatar", "avatar_key", pl.AvatarKey, f.avatar)
		note("language", "language", string(pl.Language), f.language)

		if _, moved := columns["handle"]; moved {
			taken, err := p.Players.HandleTaken(ctx, *f.handle)
			if err != nil {
				return err
			}
			if taken {
				return identity.ErrHandleTaken
			}
		}
		return p.Players.Set(ctx, playerID, columns)
	})
	var e *errors.Error
	switch {
	case err == nil:
	case identity.IsHandleConflict(err):
		// Another player took it between the look and the write.
		return identity.ErrHandleTaken
	case stderrors.As(err, &e):
		return e
	default:
		return errors.Internal(err)
	}
	if len(changed) > 0 {
		p.record(ctx, adminID, model.ActionPlayerEdited, playerID, changed)
	}
	return nil
}

// cleaned is an Update as both edits apply it: each given field trimmed or
// lowercased as it will be kept, nil where it was left out or refused.
type cleaned struct {
	nickname, handle, bio, avatar, language *string
}

// clean checks an Update against the profile's rules, every problem at once.
// defaultPicture lets an empty avatar through: the console's, not the
// player's.
func clean(in Update, defaultPicture bool) (cleaned, map[string]string) {
	var out cleaned
	bad := map[string]string{}
	if in.Nickname != nil {
		n := strings.TrimSpace(*in.Nickname)
		if c := utf8.RuneCountInString(n); c < MinNickname || c > MaxNickname {
			bad["nickname"] = "2_to_20"
		} else {
			out.nickname = &n
		}
	}
	if in.Bio != nil {
		b := strings.TrimSpace(*in.Bio)
		if utf8.RuneCountInString(b) > MaxBio {
			bad["bio"] = "too_long"
		} else {
			out.bio = &b
		}
	}
	if in.Avatar != nil {
		a := *in.Avatar
		if !avatarRe.MatchString(a) && (a != "" || !defaultPicture) {
			bad["avatar"] = "unknown"
		} else {
			out.avatar = &a
		}
	}
	if in.Language != nil {
		l := *in.Language
		if !enum.Language(l).Valid() {
			bad["language"] = "unknown"
		} else {
			out.language = &l
		}
	}
	if in.Handle != nil {
		h := strings.ToLower(strings.TrimSpace(*in.Handle))
		if !handleRe.MatchString(h) {
			bad["handle"] = "letters_digits_underscore_3_to_20"
		} else {
			out.handle = &h
		}
	}
	return out, bad
}

// Search finds players by the start of their handle. Three characters at
// least: two would list half the platform.
func (p *Profiles) Search(ctx context.Context, q string, limit int) ([]model.Player, error) {
	q = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(q, "@")))
	if utf8.RuneCountInString(q) < 3 {
		return nil, errors.Invalid(map[string]string{"q": "min_3"})
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	out, err := p.Players.Search(ctx, q, limit)
	if err != nil {
		return nil, errors.Internal(err)
	}
	return out, nil
}

// record writes the audit line and never fails the request over it.
func (p *Profiles) record(ctx context.Context, actor, action, subject string, detail map[string]any) {
	if p.Audit == nil {
		return
	}
	err := p.Audit.Write(ctx, model.Entry{
		At: time.Now(), Actor: actor, Action: action, Subject: subject, Detail: detail,
	})
	if err != nil {
		applog.From(ctx).Warn("audit write failed", "action", action, "err", err)
	}
}
