-- +goose Up

-- A player's privacy settings (docs/FRIENDS.md, "A player's card and their
-- privacy"): who sees the bio, the games played and the scores on their card;
-- whether friends see them online; who may ask to be friends. Every player
-- starts with the defaults, which are how the platform behaved before.
ALTER TABLE players
  ADD COLUMN privacy_profile varchar(16) NOT NULL DEFAULT 'everyone',
  ADD COLUMN privacy_presence varchar(16) NOT NULL DEFAULT 'friends',
  ADD COLUMN privacy_requests varchar(24) NOT NULL DEFAULT 'everyone';

-- +goose Down
ALTER TABLE players
  DROP COLUMN privacy_profile,
  DROP COLUMN privacy_presence,
  DROP COLUMN privacy_requests;
