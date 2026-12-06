package enum

// A player's privacy settings (docs/FRIENDS.md, "A player's card and their
// privacy"). The first value of each is its default: how the platform behaved
// before the settings came.

// ProfileVisibility is who sees the bio, the games played and the scores on
// a player's card.
type ProfileVisibility string

const (
	ProfileEveryone ProfileVisibility = "everyone"
	ProfileFriends  ProfileVisibility = "friends"
	ProfileOnlyMe   ProfileVisibility = "only_me"
)

var ProfileVisibilities = []ProfileVisibility{ProfileEveryone, ProfileFriends, ProfileOnlyMe}

func (v ProfileVisibility) Valid() bool { return in(ProfileVisibilities, v) }

// PresenceVisibility is whether a player's friends see them online or in a
// room.
type PresenceVisibility string

const (
	PresenceFriends PresenceVisibility = "friends"
	PresenceNobody  PresenceVisibility = "nobody"
)

var PresenceVisibilities = []PresenceVisibility{PresenceFriends, PresenceNobody}

func (v PresenceVisibility) Valid() bool { return in(PresenceVisibilities, v) }

// RequestsFrom is who may ask a player to be friends.
type RequestsFrom string

const (
	RequestsEveryone         RequestsFrom = "everyone"
	RequestsFriendsOfFriends RequestsFrom = "friends_of_friends"
	RequestsNobody           RequestsFrom = "nobody"
)

var RequestsFroms = []RequestsFrom{RequestsEveryone, RequestsFriendsOfFriends, RequestsNobody}

func (v RequestsFrom) Valid() bool { return in(RequestsFroms, v) }
