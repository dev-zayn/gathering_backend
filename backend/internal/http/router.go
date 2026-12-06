package http

import (
	"context"
	stdhttp "net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"

	"github.com/jamaa/gathering/backend/internal/biz"
	"github.com/jamaa/gathering/backend/internal/biz/audit"
	"github.com/jamaa/gathering/backend/internal/biz/friends"
	"github.com/jamaa/gathering/backend/internal/biz/games"
	"github.com/jamaa/gathering/backend/internal/biz/guests"
	"github.com/jamaa/gathering/backend/internal/biz/identity"
	"github.com/jamaa/gathering/backend/internal/biz/inbox"
	"github.com/jamaa/gathering/backend/internal/biz/players"
	"github.com/jamaa/gathering/backend/internal/biz/relay"
	"github.com/jamaa/gathering/backend/internal/biz/reports"
	"github.com/jamaa/gathering/backend/internal/biz/rooms"
	"github.com/jamaa/gathering/backend/internal/biz/scores"
	"github.com/jamaa/gathering/backend/internal/biz/tournaments"
	"github.com/jamaa/gathering/backend/internal/http/admin"
	"github.com/jamaa/gathering/backend/internal/http/authn"
	"github.com/jamaa/gathering/backend/internal/http/guest"
	"github.com/jamaa/gathering/backend/internal/http/player"
	"github.com/jamaa/gathering/backend/internal/http/publisher"
	"github.com/jamaa/gathering/backend/internal/http/ws"
	"github.com/jamaa/gathering/backend/internal/pkg/caller"
	"github.com/jamaa/gathering/backend/internal/pkg/files"
	"github.com/jamaa/gathering/backend/internal/pkg/token"
)

// Deps is everything the routes need, in one struct because there is one binary.
type Deps struct {
	// Resolve turns an Authorization header into who is calling. The authn
	// middleware asks it on every guarded request.
	Resolve authn.Resolver

	// AdminCookie is where the console's session travels, and which origins
	// may send it.
	AdminCookie authn.Cookie

	// Signing in, and everything that follows from holding a token.
	SignIn  *identity.SignIn
	Verify  *identity.Verify
	SSO     *identity.ProviderSignIn
	Refresh *identity.Refresh
	Signup  *biz.Signup

	// Deletion is a player deleting their own account (docs/ACCOUNTS.md);
	// Switch is the console switching one off and back on (docs/CONSOLE.md).
	Deletion *biz.Deletion
	Switch   *biz.Switch
	Devices  *identity.Devices

	// The player's own record, and who is here.
	Profiles *players.Profiles
	Presence *players.Presence
	Players  *identity.PlayerStore
	// Sessions is read by the console for a player's last sign-in.
	Sessions *identity.SessionStore

	// The games: the store and the shelf for a player, the registry for an
	// admin, the launch and the bridge for a game's own server.
	Games    *games.Catalogue
	Registry *games.Registry
	Launch   *guests.Launch
	Bridge   *guests.Bridge

	// Rooms is every rule about rooms; Relay carries their frames to the
	// sockets, which open at /v1/rooms/{room}/socket.
	Rooms *rooms.Service
	Relay *relay.Hub

	// Tournaments is every rule about tournaments: the player's routes, the
	// console's, and the page behind a tournament's link.
	Tournaments *tournaments.Service

	// Reports is a player reporting another, and the console reading them.
	Reports *reports.Service

	// Scores is a game played alone keeping bests on its boards.
	Scores *scores.Service

	// Publishers is the studios' accounts and sessions; Studio their games,
	// builds and testers, and the testers' own routes; Review the admin's
	// side of the builds they send (docs/PUBLISHERS.md).
	Publishers *identity.Publishers
	Studio     *games.Studio
	Review     *games.Review
	AvatarTTL  time.Duration

	// AppLinks is how the phones claim a room's invite link as the app's,
	// and the stores its page sends a phone without the app to.
	AppLinks guest.AppLinks

	// Friends is who is whose friend; Inbox every player's notifications.
	Friends *friends.Service
	Inbox   *inbox.Inbox

	// Files signs the links to every picture. LocalFiles is a laptop's
	// stand-in for the bucket, served by this process under /files/; nil
	// anywhere a real bucket signs its own links.
	Files      files.Files
	LocalFiles stdhttp.Handler

	// The console.
	Console   *identity.Console
	Admins    *identity.AdminStore
	Dashboard *biz.Dashboard
	Audit     audit.Reader

	// Signer publishes the JWKS a game's server verifies with.
	Signer *token.Signer

	// PublicURL is the address the outside reaches us on, which is not the one
	// this process listens on.
	PublicURL string

	// DocsURL is where the developer documentation is served from.
	DocsURL string

	// Ready is what /ready asks after, by name.
	Ready map[string]Check
}

// Mount puts every route on one API in three groups. Which group a route is in
// is who may call it: player, admin or guest.
func Mount(api huma.API, d Deps) {
	resolve := d.Resolve
	if resolve == nil {
		resolve = func(context.Context, string) (*caller.Session, string, error) {
			return nil, "missing_token", nil
		}
	}
	api.UseMiddleware(authn.Auth(api, d.PublicURL, resolve, d.AdminCookie))
	ready(api, d.Ready)

	(&player.Handler{
		SignIn:   d.SignIn,
		Verify:   d.Verify,
		SSO:      d.SSO,
		Refresh:  d.Refresh,
		Signup:   d.Signup,
		Deletion: d.Deletion,
		Devices:  d.Devices,
		Profiles: d.Profiles,
		Presence: d.Presence,
		Games:    d.Games,
		Files:    d.Files,
		Rooms:    d.Rooms,
		Friends:  d.Friends,
		Inbox:    d.Inbox,

		Tournaments: d.Tournaments,
		Reports:     d.Reports,
		Scores:      d.Scores,
		Studio:      d.Studio,
	}).Register(api)

	(&admin.Handler{
		Console:   d.Console,
		Cookie:    d.AdminCookie,
		Admins:    d.Admins,
		Players:   d.Players,
		Sessions:  d.Sessions,
		Presence:  d.Presence,
		Switch:    d.Switch,
		Profiles:  d.Profiles,
		Dashboard: d.Dashboard,
		Audit:     d.Audit,
		Registry:  d.Registry,
		Files:     d.Files,
		Rooms:     d.Rooms,
		Inbox:     d.Inbox,

		Tournaments: d.Tournaments,
		Reports:     d.Reports,
		Friends:     d.Friends,
		Publishers:  d.Publishers,
		Review:      d.Review,
	}).Register(api)

	(&publisher.Handler{
		Publishers: d.Publishers,
		Cookie:     d.AdminCookie,
		Studio:     d.Studio,
		Files:      d.Files,
		AvatarTTL:  d.AvatarTTL,
	}).Register(api)

	(&guest.Handler{
		Launch:      d.Launch,
		Bridge:      d.Bridge,
		Signer:      d.Signer,
		Rooms:       d.Rooms,
		Tournaments: d.Tournaments,
		AppLinks:    d.AppLinks,
		PublicURL:   d.PublicURL,
		DocsURL:     d.DocsURL,
	}).Register(api)

	// The relay's socket. Straight onto the router like the pictures below:
	// an upgrade is not an operation, and it answers its own refusals.
	(&ws.Handler{Resolve: resolve, Rooms: d.Rooms, Hub: d.Relay}).Register(api)

	// A laptop serves its own pictures. Straight onto the router, outside the
	// API: a picture is not an operation, carries no token, and is not in the
	// OpenAPI document.
	if d.LocalFiles != nil {
		api.Adapter().Handle(&huma.Operation{Method: stdhttp.MethodGet, Path: "/files/*"}, func(ctx huma.Context) {
			r, w := humachi.Unwrap(ctx)
			d.LocalFiles.ServeHTTP(w, r)
		})
	}
}
