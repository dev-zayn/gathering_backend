package rooms

// Changing a room's game between rounds (docs/ROOMS.md, "Changing the game"):
// a room plays one game at a time, and each round is the game the room had
// when that round started.

import (
	"context"
	"strconv"

	"gorm.io/gorm"

	"github.com/jamaa/gathering/backend/internal/biz/games"
	"github.com/jamaa/gathering/backend/internal/data"
	"github.com/jamaa/gathering/backend/internal/data/enum"
	"github.com/jamaa/gathering/backend/internal/data/model"
	"github.com/jamaa/gathering/backend/internal/pkg/errors"
)

var (
	// errTestRoom is a test room asked to play another game: it plays the
	// build it was made with (docs/PUBLISHERS.md).
	errTestRoom = errors.Conflict("test_room")

	// errTooMany is a game that seats fewer than the room holds now.
	errTooMany = errors.Conflict("too_many_players")

	// errNotRoomGame is a game whose room block seats fewer than two.
	errNotRoomGame = errors.Invalid(map[string]string{"game": "not_a_room_game"})
)

// ChangeGame is the host's, in the lobby: the next round is played in
// gameID. The code, the members, their seats and the sockets stay; the
// room's config becomes the game's block, and a Wi-Fi relay stays asked for
// only when the new game allows one. The room's own game changes nothing.
// A room changes only to a live game: never to a build under test.
func (s *Service) ChangeGame(ctx context.Context, playerID, roomID, gameID string) (*Room, error) {
	var changed *GameChanged
	err := s.tx.Do(ctx, func(ctx context.Context) error {
		r, err := s.lockAsHost(ctx, roomID, playerID)
		if err != nil {
			return err
		}
		switch {
		case r.Status == enum.RoomPlaying:
			return errRoomStarted
		case r.MatchID != nil:
			return errTournamentRoom
		case r.BuildID != nil:
			return errTestRoom
		case gameID == r.GameID:
			return nil
		}

		seen, _, err := games.SeenIn(ctx, s.db, playerID, gameID, "")
		if err != nil {
			return err
		}
		if seen == nil {
			return errNotFound
		}
		g := &seen.Game
		if g.Room.Players.Max < 2 {
			return errNotRoomGame
		}
		config := s.configFor(g.Room)
		rows, err := currentMembers(ctx, s.db, r.ID)
		if err != nil {
			return err
		}
		if len(rows) > config.Players.Max {
			return errTooMany
		}

		now, lan, from := data.Now(), r.LAN && config.LAN, r.GameID
		err = updateRoom(ctx, s.db, r.ID, map[string]any{
			"game_id": g.ID, "config": config, "lan": lan, "active_at": now,
		})
		if err != nil {
			return err
		}
		r.GameID, r.Config, r.LAN = g.ID, config, lan
		if err := event(ctx, s.db, r, playerID, enum.EventGame, map[string]any{"from": from, "round": r.Round}); err != nil {
			return err
		}
		changed = &GameChanged{
			T: FrameGame, At: stamp(now), By: playerID,
			Game: s.gameCard(ctx, g, g.ID), Config: configOf(config), LAN: lan,
		}
		return nil
	})
	if err != nil {
		return nil, asError(err)
	}
	if changed != nil {
		s.publish(ctx, roomID, *changed)
	}
	return s.Get(ctx, playerID, roomID)
}

// roundGame is the game that played the room's round: the one its started
// event names, else the room's game now (a round from before rooms changed
// games, or none yet).
func roundGame(ctx context.Context, db *gorm.DB, r *model.Room, round int) (string, error) {
	var ids []string
	err := data.Conn(ctx, db).Raw(`SELECT game_id FROM logs.room_events
		WHERE room_id = ? AND event = ? AND detail->>'round' = ?
		ORDER BY at DESC, id DESC LIMIT 1`,
		r.ID, enum.EventStarted, strconv.Itoa(round)).Scan(&ids).Error
	if err != nil {
		return "", err
	}
	if len(ids) == 0 || ids[0] == "" {
		return r.GameID, nil
	}
	return ids[0], nil
}
