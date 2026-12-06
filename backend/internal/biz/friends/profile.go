package friends

// A player's card beyond the M1 card: the games they played, their bests
// alone, and what their privacy settings let the viewer see
// (docs/FRIENDS.md, "A player's card and their privacy").

import (
	"cmp"
	"context"
	"slices"
	"time"

	"gorm.io/gorm"

	"github.com/jamaa/gathering/backend/internal/biz/games"
	"github.com/jamaa/gathering/backend/internal/data"
	"github.com/jamaa/gathering/backend/internal/data/enum"
	"github.com/jamaa/gathering/backend/internal/data/model"
	"github.com/jamaa/gathering/backend/internal/pkg/errors"
)

// cardListMax is how many games, and how many bests, a card lists.
const cardListMax = 6

// CardStats is every round a player has a result in: how many, how many
// they won (ranked 1, ties count), in how many games.
type CardStats struct {
	Rounds int `json:"rounds" doc:"Rounds of rooms with a result for them, any game, any time."`
	Wins   int `json:"wins" doc:"Those they were ranked 1 in; a tie for first counts."`
	Games  int `json:"games" doc:"How many games those rounds were in."`
}

// CardGame is one game a player played, summed up.
type CardGame struct {
	Game         games.Tile `json:"game"`
	Rounds       int        `json:"rounds"`
	Wins         int        `json:"wins"`
	LastPlayedAt string     `json:"last_played_at" doc:"Their latest round of it."`
}

// CardScore is a player's best on one board of a game played alone
// (docs/SCORES.md).
type CardScore struct {
	Game  games.Tile `json:"game"`
	Board string     `json:"board" doc:"The board's id in the game's manifest."`
	Best  float64    `json:"best"`
	Plays int        `json:"plays" doc:"Scores they have sent to that board."`
}

// profileShown is whether the viewer sees the player's bio, games and
// scores: the player's own card, or their setting lets the viewer in.
func profileShown(p *model.Player, viewerID, friendship string) bool {
	if p.ID == viewerID {
		return true
	}
	switch p.ProfileFor() {
	case enum.ProfileEveryone:
		return true
	case enum.ProfileFriends:
		return friendship == Friends
	default:
		return false
	}
}

// requestsOpen is whether a new request from the caller to p would be
// taken by p's setting.
func requestsOpen(ctx context.Context, db *gorm.DB, callerID string, p *model.Player) (bool, error) {
	switch p.RequestsFor() {
	case enum.RequestsEveryone:
		return true, nil
	case enum.RequestsFriendsOfFriends:
		n, err := mutual(ctx, db, callerID, p.ID)
		return n > 0, err
	default:
		return false, nil
	}
}

// playedRow is one game a player has results in, summed up.
type playedRow struct {
	GameID       string
	Rounds       int
	Wins         int
	LastPlayedAt time.Time
}

// fillProfile puts the player's games and bests on the card.
func (s *Service) fillProfile(ctx context.Context, out *PlayerCard, playerID string) error {
	db := data.Conn(ctx, s.db)
	var played []playedRow
	err := db.Raw(`
		SELECT game_id, count(*) AS rounds, count(*) FILTER (WHERE rank = 1) AS wins,
		       max(finished_at) AS last_played_at
		FROM results WHERE player_id = ? GROUP BY game_id`, playerID).Scan(&played).Error
	if err != nil {
		return errors.Internal(err)
	}
	var bests []model.BestScore
	if err := db.Where("player_id = ?", playerID).Order("best_at DESC, game_id, board").Find(&bests).Error; err != nil {
		return errors.Internal(err)
	}

	// The store's games among them, for the two lists.
	ids := make([]string, 0, len(played)+len(bests))
	for _, r := range played {
		ids = append(ids, r.GameID)
	}
	for _, b := range bests {
		ids = append(ids, b.GameID)
	}
	live := map[string]*model.Game{}
	if len(ids) > 0 {
		var rows []model.Game
		if err := db.Where("id IN ? AND listing = ?", ids, enum.Published).Find(&rows).Error; err != nil {
			return errors.Internal(err)
		}
		for i := range rows {
			live[rows[i].ID] = &rows[i]
		}
	}

	stats := CardStats{Games: len(played)}
	for _, r := range played {
		stats.Rounds += r.Rounds
		stats.Wins += r.Wins
	}
	out.Stats = &stats

	slices.SortFunc(played, func(a, b playedRow) int {
		if c := cmp.Compare(b.Rounds, a.Rounds); c != 0 {
			return c
		}
		if c := b.LastPlayedAt.Compare(a.LastPlayedAt); c != 0 {
			return c
		}
		return cmp.Compare(a.GameID, b.GameID)
	})
	for _, r := range played {
		g := live[r.GameID]
		if g == nil {
			continue
		}
		out.Games = append(out.Games, CardGame{
			Game: games.TileOf(ctx, s.Files, g.ID, g), Rounds: r.Rounds, Wins: r.Wins,
			LastPlayedAt: stamp(r.LastPlayedAt),
		})
		if len(out.Games) == cardListMax {
			break
		}
	}
	for _, b := range bests {
		g := live[b.GameID]
		if g == nil {
			continue
		}
		out.Scores = append(out.Scores, CardScore{
			Game: games.TileOf(ctx, s.Files, g.ID, g), Board: b.Board, Best: b.Best, Plays: b.Plays,
		})
		if len(out.Scores) == cardListMax {
			break
		}
	}
	return nil
}

// presenceHidden is which of the players tell their friends nothing of
// where they are (their presence setting is nobody).
func presenceHidden(ctx context.Context, db *gorm.DB, who []string) (map[string]bool, error) {
	var hidden []string
	err := data.Conn(ctx, db).Model(&model.Player{}).
		Where("id IN ? AND privacy_presence = ?", who, enum.PresenceNobody).
		Pluck("id", &hidden).Error
	out := make(map[string]bool, len(hidden))
	for _, id := range hidden {
		out[id] = true
	}
	return out, err
}
