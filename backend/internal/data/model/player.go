package model

// What a person is: a phone, a name to show, a handle to be found by, and the
// language they read in.

import (
	"time"

	"github.com/jamaa/gathering/backend/internal/data/enum"
)

// Player is a person. A phone belongs to exactly one record, which is why a
// number is enough to sign in. It is a pointer because a player who arrives
// through a provider need not have one.
type Player struct {
	ID       string  `gorm:"primaryKey"`
	Phone    *string // canonical +9647XXXXXXXXX
	Nickname string

	// Handle is the @name friends search by: unique, lowercase, letters digits
	// and _. HandleChangedAt is when it last moved; changing it has a cooldown.
	Handle          string
	HandleChangedAt *time.Time

	// AvatarKey is avatars/<id>.<ext> in object storage, or a bundled avatar's
	// id. Empty is the default picture.
	AvatarKey string
	Bio       string

	// The privacy settings (docs/FRIENDS.md): who sees the bio, the games
	// and the scores on their card; whether friends see them online; who may
	// ask to be friends. Empty reads as the default (the Privacy methods).
	PrivacyProfile  enum.ProfileVisibility  `gorm:"default:everyone"`
	PrivacyPresence enum.PresenceVisibility `gorm:"default:friends"`
	PrivacyRequests enum.RequestsFrom       `gorm:"default:everyone"`

	Disabled   bool
	Language   enum.Language
	LastSeenAt *time.Time

	// DeletedAt is when the player deleted their account: the row stays,
	// emptied and switched off (docs/ACCOUNTS.md).
	DeletedAt *time.Time

	CreatedAt time.Time
	UpdatedAt time.Time
}

func (Player) TableName() string { return "players" }

// DeletedNickname is the name a deleted player keeps in the games they played.
const DeletedNickname = "لاعب محذوف"

// ProfileFor is the profile setting, the default when unset.
func (p *Player) ProfileFor() enum.ProfileVisibility {
	if p.PrivacyProfile.Valid() {
		return p.PrivacyProfile
	}
	return enum.ProfileEveryone
}

// PresenceFor is the presence setting, the default when unset.
func (p *Player) PresenceFor() enum.PresenceVisibility {
	if p.PrivacyPresence.Valid() {
		return p.PrivacyPresence
	}
	return enum.PresenceFriends
}

// RequestsFor is the requests setting, the default when unset.
func (p *Player) RequestsFor() enum.RequestsFrom {
	if p.PrivacyRequests.Valid() {
		return p.PrivacyRequests
	}
	return enum.RequestsEveryone
}

// CanSignIn is false for someone an admin has switched off. They keep their
// record, their history and their phone; they just cannot get a session.
func (p *Player) CanSignIn() bool { return !p.Disabled }

// Identity is a sign-in through a provider (docs/SSO.md): the provider's own
// id for the person, and the player it opens. Email is what the provider's
// last token said, for the console's eyes only; empty when it said nothing.
type Identity struct {
	Provider  enum.Provider `gorm:"primaryKey"`
	Subject   string        `gorm:"primaryKey"`
	PlayerID  string
	Email     string
	CreatedAt time.Time
}

func (Identity) TableName() string { return "identities" }
