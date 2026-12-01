-- +goose Up

-- The email a provider's id token gave (docs/SSO.md), shown only in the
-- console's players (docs/CONSOLE.md). Empty when the token carried none:
-- Apple's, a phone player's, a Google player not seen since this column came.
ALTER TABLE identities ADD COLUMN email varchar(254) NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE identities DROP COLUMN email;
