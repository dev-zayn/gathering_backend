# Signing in with Google or Apple

The contract for a player signing in through a provider instead of a phone
and a code. The platform (`backend/internal/biz/identity`, `biz.Signup`,
`conf`) and the app (`gathering_app`) both build to it; when they disagree
this file decides, and when it is wrong it is fixed here first.

The app shows **Google** on Android and iOS, and **Apple** on iOS only (the
App Store asks for Apple wherever Google is offered). The phone and its code
stay as they are, next to them.

A provider account is a player of its own: it needs no phone, and it is not
matched to a player who signed up with one. Linking the two is for later.

## `POST /v1/auth/sso/{provider}` (operation `auth-sso`, public)

`{provider}` is `google` or `apple`; anything else is huma's `422`. The body
is `{ "token": "<the provider's id token>" }`, the JWT the provider's SDK
handed the phone:

- Google: the id token from Google Sign-In, whose `aud` is one of
  `GOOGLE_CLIENT_IDS` (the web client the app names as its server client,
  and the Android and iOS clients), issuer `https://accounts.google.com`.
- Apple: the identity token from Sign in with Apple, whose `aud` is one of
  `APPLE_CLIENT_IDS` (the app's bundle id), issuer `https://appleid.apple.com`.

The token is checked against the provider's published keys: signature,
issuer, audience, expiry, and a `sub`. The player is the pair (provider,
`sub`), in `identities`.

Besides who, one thing is read and kept (2026-12-01, the user's ask, so the
console's players show it): the token's `email`, trimmed and lower-cased,
cut to 254, on the pair's `identities` row (`email`, migration 00019). Left
out when the token says `email_verified: false` (a boolean, or Apple's
string `"false"`). It is only shown in the console (docs/CONSOLE.md): never to
another player, never to a game, never used to sign in or to match
accounts. Google's tokens carry it; Apple's carry none, since the app asks
Apple for the name alone (*The name*, below). The platform reads no name
from a token.

- A new pair: the signup token carries it (`idp_email`), and signup writes
  it with the pair.
- A known pair: each sign-in writes the token's address when it carries one
  and it differs from the kept one; a token without one leaves the kept one
  as it is. A failed write is logged and does not fail the sign-in.
- A player who signed up before 2026-12-01 has none until their next sign-in
  through the provider (a refreshed session reads no token).

The answer is the one `auth-otp-verify` gives:

- a pair we know: **200** `{ scope: "session", access_token, refresh_token,
  expires_in, player }`, and an audit line `signed_in` with `{provider}`;
- a pair nobody has: **200** `{ scope: "signup", access_token, expires_in }`
  and nothing written. The signup token carries the pair instead of a phone,
  for `SIGNUP_TTL`.

Refusals, in the order they are checked:

| Status | Code | When |
| --- | --- | --- |
| 501 | `not_supported` | the provider has no client ids on this deployment |
| 502 | `provider_unavailable` | the provider's keys could not be fetched; nobody is let in meanwhile |
| 401 | `invalid_provider_token` | not a good token from that provider for this app: signature, issuer, audience, expiry, no `sub` |
| 403 | `player_disabled` | the pair's player is switched off (audit `refused`, `{reason: disabled}`) |

## `POST /v1/auth/signup` with a provider's signup token

The same call as after a code: `{ nickname, avatar?, language? }`, **201**
with a session and the `player`. The player is made with no phone, and the
pair is written to `identities` in the same transaction. The audit line
`signed_up` also names the `provider`.

- **409** `identity_taken`: the pair already has a player (two signups racing
  on one account). Checked where the phone's `phone_taken` is.

A player made this way has no `phone` in `/v1/me` (the field is left out).

## The name (2026-12-06)

A new player signing in with Google or Apple is not asked for a nickname
(the user's ask: take the name from the provider). The app reads the name
the provider gives the phone and signs up with it at once:

- Google: the first name, the id token's `given_name` claim (read on the
  phone, unchecked: the platform checks the token), else the first word of
  the account's display name.
- Apple: the given name alone, asked with the scope `fullName`. Apple hands
  it to the phone, never in the identity token, and only the first time the
  person signs in to the app with that Apple ID; the person may edit or
  leave it out in Apple's sheet. The family name is never used.

Only the first name is used (the user's ask, 2026-12-06). It is the
nickname, its spaces collapsed, when it is 2 to 20 characters (signup's own
bounds); a longer given name of several words keeps its words from the
first while they fit in 20. The avatar is one of the app's twelve, picked
at random, and the language is the app's. The player changes either later
from the Me tab.

The app shows its nickname screen only when there is no name to use (none
given, one character, or a first word longer than 20) or the signup with it
is refused; the screen then holds whatever name came, for the person to
finish. Nothing changes for a known account, or on the platform: signup is
the call above, with the nickname the app sends.

## Settings

| Variable | |
| --- | --- |
| `GOOGLE_CLIENT_IDS` | Comma-separated client ids a Google token may name in `aud`. Empty: Google answers `501`. |
| `APPLE_CLIENT_IDS` | Comma-separated audiences for Apple: the bundle id, `app.gathering.jamaa`. Empty: Apple answers `501`. |

Neither is a secret. The provider's keys are fetched on the first token and
cached; a provider out of reach locks out its own players, nobody else.

## Deleting

Deleting a player deletes their identities (`ON DELETE CASCADE`), and the
email with them. An Apple
player's deletion should also revoke the app's Apple token; there is no
token to revoke today, since the app never asks Apple for one.
