package identity

// Where the records actually live. GORM is used here and nowhere else; the
// schema itself belongs to the migrations.

import (
	"context"
	stderrors "errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/jamaa/gathering/backend/internal/data"
	"github.com/jamaa/gathering/backend/internal/data/enum"
	"github.com/jamaa/gathering/backend/internal/data/model"
	"github.com/jamaa/gathering/backend/internal/pkg/errors"
)

type PlayerStore struct{ db *gorm.DB }

func NewPlayerStore(db *gorm.DB) *PlayerStore { return &PlayerStore{db: db} }

// ByPhone returns nil, nil when nobody has that number. Not finding someone is
// an answer sign-in needs, not a failure.
func (s *PlayerStore) ByPhone(ctx context.Context, phone string) (*model.Player, error) {
	return s.one(ctx, "phone = ?", phone)
}

func (s *PlayerStore) ByID(ctx context.Context, id string) (*model.Player, error) {
	return s.one(ctx, "id = ?", id)
}

// ByIdentity is the player a provider's account opens, or nil, nil when
// nobody has signed up with it.
func (s *PlayerStore) ByIdentity(ctx context.Context, provider enum.Provider, subject string) (*model.Player, error) {
	return s.one(ctx, "id = (SELECT player_id FROM identities WHERE provider = ? AND subject = ?)",
		string(provider), subject)
}

// AddIdentity ties a provider's account to a player. The pair is the primary
// key: a second player for one account fails here (IsIdentityConflict).
func (s *PlayerStore) AddIdentity(ctx context.Context, in *model.Identity) error {
	in.CreatedAt = data.Now()
	return data.Conn(ctx, s.db).Create(in).Error
}

// SetIdentityEmail keeps the address a provider's latest token gave for the
// pair (docs/SSO.md). Writing the same one again changes nothing.
func (s *PlayerStore) SetIdentityEmail(ctx context.Context, provider enum.Provider, subject, email string) error {
	return data.Conn(ctx, s.db).Model(&model.Identity{}).
		Where("provider = ? AND subject = ? AND email <> ?", string(provider), subject, email).
		Update("email", email).Error
}

// Linked is what a player's identities say, for the console
// (docs/CONSOLE.md): the providers they sign in with, in the order they were
// linked, and the email from the newest identity that has one.
type Linked struct {
	Providers []enum.Provider
	Email     string
}

// Linked reads every listed player's identities at once. A player with none
// is not in the map.
func (s *PlayerStore) Linked(ctx context.Context, playerIDs []string) (map[string]Linked, error) {
	out := make(map[string]Linked, len(playerIDs))
	if len(playerIDs) == 0 {
		return out, nil
	}
	var rows []model.Identity
	err := data.Conn(ctx, s.db).Where("player_id IN ?", playerIDs).
		Order("player_id").Order("created_at").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		l := out[r.PlayerID]
		l.Providers = append(l.Providers, r.Provider)
		if r.Email != "" {
			l.Email = r.Email // oldest first, so the newest one wins
		}
		out[r.PlayerID] = l
	}
	return out, nil
}

// ByHandle is case-blind: the column is lowercase, and what a person typed
// need not be.
func (s *PlayerStore) ByHandle(ctx context.Context, handle string) (*model.Player, error) {
	return s.one(ctx, "handle = ?", strings.ToLower(strings.TrimSpace(handle)))
}

func (s *PlayerStore) one(ctx context.Context, where string, args ...any) (*model.Player, error) {
	var out model.Player
	err := data.Conn(ctx, s.db).Where(where, args...).Take(&out).Error
	if stderrors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *PlayerStore) Create(ctx context.Context, p *model.Player) error {
	if p.Language == "" {
		p.Language = enum.Arabic
	}
	p.Handle = strings.ToLower(p.Handle)
	now := data.Now()
	p.CreatedAt, p.UpdatedAt = now, now
	// Signing up is using the app, as a sign-in is (Touch).
	p.LastSeenAt = &now
	return data.Conn(ctx, s.db).Create(p).Error
}

// Update writes what a player may change about themselves. The phone and the
// switch are not among them: the phone is proven, not edited, and the switch
// is an admin's (biz.Switch).
func (s *PlayerStore) Update(ctx context.Context, p *model.Player) error {
	p.UpdatedAt = data.Now()
	p.Handle = strings.ToLower(p.Handle)
	return data.Conn(ctx, s.db).Model(&model.Player{ID: p.ID}).Updates(map[string]any{
		"nickname":          p.Nickname,
		"handle":            p.Handle,
		"handle_changed_at": p.HandleChangedAt,
		"avatar_key":        p.AvatarKey,
		"bio":               p.Bio,
		"language":          string(p.Language),
		"updated_at":        p.UpdatedAt,
	}).Error
}

// Lock holds a live player's row until the transaction in ctx ends: an
// admin's edit reads and writes it under the lock (docs/CONSOLE.md, "Editing
// a player"). A deleted account, like nobody, is nil, nil.
func (s *PlayerStore) Lock(ctx context.Context, id string) (*model.Player, error) {
	var out model.Player
	err := data.Conn(ctx, s.db).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND deleted_at IS NULL", id).Take(&out).Error
	if stderrors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Set writes only the named columns, and updated_at: an admin's edit, which
// must not write back a column the player changed in the meantime.
func (s *PlayerStore) Set(ctx context.Context, id string, columns map[string]any) error {
	if len(columns) == 0 {
		return nil
	}
	set := make(map[string]any, len(columns)+1)
	for k, v := range columns {
		set[k] = v
	}
	set["updated_at"] = data.Now()
	return data.Conn(ctx, s.db).Model(&model.Player{}).Where("id = ?", id).Updates(set).Error
}

// Touch is a sighting: the player used the app just now.
func (s *PlayerStore) Touch(ctx context.Context, id string) error {
	return data.Conn(ctx, s.db).Model(&model.Player{}).Where("id = ?", id).
		Update("last_seen_at", data.Now()).Error
}

// SetDisabled flips the flag and nothing else: it stops the next sign-in.
// The console's switch is biz.Switch, which also ends what the player holds;
// tests use this to seed a player switched off.
func (s *PlayerStore) SetDisabled(ctx context.Context, id string, disabled bool) error {
	return data.Conn(ctx, s.db).Model(&model.Player{}).Where("id = ?", id).
		Updates(map[string]any{"disabled": disabled, "updated_at": data.Now()}).Error
}

// Search is the handles that start with what was typed, lowercase, shortest
// first. A disabled player is not found: there is nothing to do with them.
func (s *PlayerStore) Search(ctx context.Context, handlePrefix string, limit int) ([]model.Player, error) {
	prefix := strings.ToLower(strings.TrimSpace(handlePrefix))
	if prefix == "" {
		return []model.Player{}, nil
	}
	if limit <= 0 {
		limit = 20
	}

	var out []model.Player
	err := data.Conn(ctx, s.db).
		Where("handle LIKE ? AND NOT disabled", likePrefix(prefix)).
		Order("handle").Limit(limit).Find(&out).Error
	if err != nil {
		return nil, err
	}
	return out, nil
}

// List is the console's: the newest first with nothing typed, the handles
// that start with what was typed otherwise, and the switched off with the
// rest, since the console is where they are switched back on.
func (s *PlayerStore) List(ctx context.Context, handlePrefix string, limit int) ([]model.Player, error) {
	if limit <= 0 {
		limit = 50
	}
	q := data.Conn(ctx, s.db).Limit(limit)
	if prefix := strings.ToLower(strings.TrimSpace(handlePrefix)); prefix != "" {
		q = q.Where("handle LIKE ?", likePrefix(prefix)).Order("handle")
	} else {
		q = q.Order("created_at DESC").Order("id DESC")
	}

	var out []model.Player
	if err := q.Find(&out).Error; err != nil {
		return nil, err
	}
	return out, nil
}

// likePrefix is the LIKE pattern for a prefix, with the term's own wildcards
// escaped: a handle holds underscores, and "ali_" must not match "alix".
func likePrefix(term string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(term) + "%"
}

func (s *PlayerStore) HandleTaken(ctx context.Context, handle string) (bool, error) {
	var n int64
	err := data.Conn(ctx, s.db).Model(&model.Player{}).
		Where("handle = ?", strings.ToLower(strings.TrimSpace(handle))).Count(&n).Error
	return n > 0, err
}

var (
	// ErrPhoneTaken is one number already belonging to somebody. A phone is
	// unique across the platform, not just within a game.
	ErrPhoneTaken = errors.Conflict("phone_taken")
	// ErrHandleTaken is a handle somebody else already holds.
	ErrHandleTaken = errors.Conflict("handle_taken")
	// ErrIdentityTaken is a provider's account that already opens a player:
	// two signups racing on one account.
	ErrIdentityTaken = errors.Conflict("identity_taken")
)

// IsIdentityConflict reads the identities' primary key the same way.
func IsIdentityConflict(err error) bool { return isConflict(err, "identities_pkey") }

// IsPhoneConflict reads the unique index on players.phone. Two people
// registering the same number at the same moment is the case it exists for.
func IsPhoneConflict(err error) bool { return isConflict(err, "phone") }

// IsHandleConflict reads the unique index on players.handle the same way.
func IsHandleConflict(err error) bool { return isConflict(err, "handle") }

func isConflict(err error, column string) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "duplicate key") && strings.Contains(s, column)
}

// nowFn exists so a test can stand still.
var nowFn = time.Now
