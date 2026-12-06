// Package admin is the console's routes: a different audience and a different
// scope of token, so nothing here is reachable with a player's session.
package admin

import (
	"github.com/danielgtaylor/huma/v2"

	"github.com/jamaa/gathering/backend/internal/biz"
	"github.com/jamaa/gathering/backend/internal/biz/audit"
	"github.com/jamaa/gathering/backend/internal/biz/friends"
	"github.com/jamaa/gathering/backend/internal/biz/games"
	"github.com/jamaa/gathering/backend/internal/biz/identity"
	"github.com/jamaa/gathering/backend/internal/biz/inbox"
	"github.com/jamaa/gathering/backend/internal/biz/players"
	"github.com/jamaa/gathering/backend/internal/biz/reports"
	"github.com/jamaa/gathering/backend/internal/biz/rooms"
	"github.com/jamaa/gathering/backend/internal/biz/tournaments"
	"github.com/jamaa/gathering/backend/internal/http/authn"
	"github.com/jamaa/gathering/backend/internal/pkg/files"
)

type Handler struct {
	Console  *identity.Console
	Cookie   authn.Cookie
	Admins   *identity.AdminStore
	Players  *identity.PlayerStore
	Sessions *identity.SessionStore
	Presence *players.Presence

	// Switch is a player switched off, everything they hold ended with it,
	// and back on.
	Switch *biz.Switch

	// Profiles is a player's card as an admin edits it (docs/CONSOLE.md,
	// "Editing a player").
	Profiles *players.Profiles

	Dashboard *biz.Dashboard
	Audit     audit.Reader

	// Registry is the games as an admin sees them; Files signs the links to
	// their pictures.
	Registry *games.Registry
	Files    files.Files

	// Rooms is every room, and the close; Inbox sends the announcements.
	Rooms *rooms.Service
	Inbox *inbox.Inbox

	// Tournaments is every tournament, the official ones made here, and the
	// console's hand in any of them.
	Tournaments *tournaments.Service

	// Reports is what players reported (docs/REPORTS.md).
	Reports *reports.Service

	// Friends is a player's blocks, and an admin lifting one
	// (docs/CONSOLE.md, "A player's blocks").
	Friends *friends.Service

	// Publishers is the studios' accounts; Review the builds they send
	// (docs/PUBLISHERS.md).
	Publishers *identity.Publishers
	Review     *games.Review
}

func (h *Handler) Register(api huma.API) {
	h.registerSession(api)
	h.registerAdmin(api)
	h.registerPlayers(api)
	h.registerRegistry(api)
	h.registerCategories(api)
	h.registerDashboard(api)
	h.registerAudit(api)
	h.registerRooms(api)
	h.registerAnnouncements(api)
	h.registerTournaments(api)
	h.registerReports(api)
	h.registerPublishers(api)
	h.registerReview(api)
}
