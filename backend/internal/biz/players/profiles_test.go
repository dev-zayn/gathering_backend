package players

import (
	"context"
	stderrors "errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/jamaa/gathering/backend/internal/biz/biztest"
	"github.com/jamaa/gathering/backend/internal/biz/identity"
	"github.com/jamaa/gathering/backend/internal/data"
	"github.com/jamaa/gathering/backend/internal/data/model"
	"github.com/jamaa/gathering/backend/internal/pkg/errors"
)

func profiles(t *testing.T) (*Profiles, *gorm.DB, *biztest.Audit) {
	t.Helper()
	db := biztest.DB(t)
	log := &biztest.Audit{}
	return &Profiles{
		Players: identity.NewPlayerStore(db), Audit: log, Tx: data.NewTx(db),
		HandleCooldown: 7 * 24 * time.Hour,
	}, db, log
}

func ptr(s string) *string { return &s }

func wantCode(t *testing.T, what string, err error, status int, code string) {
	t.Helper()
	var e *errors.Error
	if !stderrors.As(err, &e) || e.Status != status || e.Code != code {
		t.Fatalf("%s: got %v, want %d %s", what, err, status, code)
	}
}

// An admin's edit (docs/CONSOLE.md, "Editing a player") follows the player's
// own rules, but spends no cooldown and leaves the player's clock alone, may
// set the default picture, and writes one line naming each change both ways.
func TestAnAdminEditsAPlayer(t *testing.T) {
	p, db, log := profiles(t)
	ctx := context.Background()

	sara := biztest.SeedPlayer(t, db, "+9647700000001", "Sara")
	changedAt := data.Now().Add(-time.Hour) // her own change, an hour ago: still cooling down
	if err := db.Exec(`UPDATE players SET handle_changed_at = ?, avatar_key = 'a03', bio = 'hi', disabled = true
	                   WHERE id = ?`, changedAt, sara.ID).Error; err != nil {
		t.Fatal(err)
	}

	err := p.Moderate(ctx, "adm_1", sara.ID, Update{
		Nickname: ptr("  Sara K  "), Handle: ptr(" Sara_New "), Bio: ptr(""),
		Avatar: ptr(""), Language: ptr("en"),
	})
	if err != nil {
		t.Fatal(err)
	}
	row, err := p.Players.ByID(ctx, sara.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Nickname != "Sara K" || row.Handle != "sara_new" || row.Bio != "" || row.AvatarKey != "" ||
		row.Language != "en" || !row.Disabled {
		t.Fatalf("the row: %+v", row)
	}
	if row.HandleChangedAt == nil || !row.HandleChangedAt.Equal(changedAt) {
		t.Errorf("her cooldown moved: %v, was %v", row.HandleChangedAt, changedAt)
	}

	lines := log.Written()
	if len(lines) != 1 {
		t.Fatalf("lines %+v", lines)
	}
	l := lines[0]
	if l.Action != model.ActionPlayerEdited || l.Actor != "adm_1" || l.Subject != sara.ID || len(l.Detail) != 5 {
		t.Fatalf("the line: %+v", l)
	}
	if h, _ := l.Detail["handle"].(map[string]any); h["from"] != sara.Handle || h["to"] != "sara_new" {
		t.Errorf("handle in the line: %v", l.Detail["handle"])
	}
	if b, _ := l.Detail["bio"].(map[string]any); b["from"] != "hi" || b["to"] != "" {
		t.Errorf("bio in the line: %v", l.Detail["bio"])
	}

	// The same values again, the handle in capitals: no change, no line.
	err = p.Moderate(ctx, "adm_1", sara.ID, Update{Nickname: ptr("Sara K"), Handle: ptr("SARA_NEW"), Language: ptr("en")})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(log.Written()); n != 1 {
		t.Errorf("%d lines after a no-op", n)
	}
	// Nothing at all is no change either.
	if err := p.Moderate(ctx, "adm_1", sara.ID, Update{}); err != nil {
		t.Fatal(err)
	}

	// A bundled picture, alone: the other columns are left as they are.
	if err := p.Moderate(ctx, "adm_1", sara.ID, Update{Avatar: ptr("a07")}); err != nil {
		t.Fatal(err)
	}
	row, _ = p.Players.ByID(ctx, sara.ID)
	if row.AvatarKey != "a07" || row.Nickname != "Sara K" || row.Language != "en" {
		t.Errorf("after the picture: %+v", row)
	}
}

// Refused in the documented order: nobody or a deleted account, then every
// field at once, then a handle somebody else has.
func TestAnAdminsEditIsRefused(t *testing.T) {
	p, db, log := profiles(t)
	ctx := context.Background()

	sara := biztest.SeedPlayer(t, db, "+9647700000001", "Sara")
	ali := biztest.SeedPlayer(t, db, "+9647700000002", "Ali")
	gone := biztest.SeedPlayer(t, db, "+9647700000003", "Gone")
	if err := db.Exec(`UPDATE players SET deleted_at = now() WHERE id = ?`, gone.ID).Error; err != nil {
		t.Fatal(err)
	}

	bad := Update{Nickname: ptr("S"), Handle: ptr("no spaces"), Bio: ptr(strings.Repeat("x", 121)),
		Avatar: ptr("../x"), Language: ptr("fr")}
	wantCode(t, "nobody", p.Moderate(ctx, "adm_1", "ply_nobody", bad), http.StatusNotFound, "not_found")
	wantCode(t, "deleted", p.Moderate(ctx, "adm_1", gone.ID, Update{Nickname: ptr("Back")}), http.StatusNotFound, "not_found")

	err := p.Moderate(ctx, "adm_1", sara.ID, bad)
	wantCode(t, "every field", err, http.StatusUnprocessableEntity, "invalid_fields")
	var e *errors.Error
	stderrors.As(err, &e)
	want := map[string]string{
		"nickname": "2_to_20", "handle": "letters_digits_underscore_3_to_20", "bio": "too_long",
		"avatar": "unknown", "language": "unknown",
	}
	for k, v := range want {
		if e.Fields[k] != v {
			t.Errorf("%s: %q, want %q", k, e.Fields[k], v)
		}
	}

	err = p.Moderate(ctx, "adm_1", sara.ID, Update{Nickname: ptr("Sara K"), Handle: ptr(ali.Handle)})
	wantCode(t, "Ali's handle", err, http.StatusConflict, "handle_taken")
	row, _ := p.Players.ByID(ctx, sara.ID)
	if row.Nickname != "Sara" || row.Handle != sara.Handle {
		t.Errorf("a refused edit wrote: %+v", row)
	}
	if n := len(log.Written()); n != 0 {
		t.Errorf("%d lines for refusals", n)
	}
}

// The player's own edit keeps its rules after sharing them with the
// console's: no default picture, and a changed handle starts a cooldown that
// refuses the next change before any other problem is named.
func TestAPlayersOwnEditKeepsItsRules(t *testing.T) {
	p, db, log := profiles(t)
	ctx := context.Background()
	sara := biztest.SeedPlayer(t, db, "+9647700000001", "Sara")

	_, err := p.Edit(ctx, sara.ID, Update{Avatar: ptr("")})
	wantCode(t, "empty picture", err, http.StatusUnprocessableEntity, "invalid_fields")

	pl, err := p.Edit(ctx, sara.ID, Update{Nickname: ptr(" Sara K "), Handle: ptr("Sara_New"), Avatar: ptr("a02")})
	if err != nil {
		t.Fatal(err)
	}
	if pl.Nickname != "Sara K" || pl.Handle != "sara_new" || pl.AvatarKey != "a02" || pl.HandleChangedAt == nil {
		t.Fatalf("after her edit: %+v", pl)
	}
	lines := log.Written()
	if len(lines) != 1 || lines[0].Action != model.ActionProfileEdited || lines[0].Actor != sara.ID {
		t.Fatalf("lines %+v", lines)
	}

	_, err = p.Edit(ctx, sara.ID, Update{Nickname: ptr("S"), Handle: ptr("sara_again")})
	wantCode(t, "cooldown", err, http.StatusConflict, "handle_cooldown")

	// Her own handle again is no change, and no cooldown spent.
	if _, err := p.Edit(ctx, sara.ID, Update{Handle: ptr("SARA_NEW")}); err != nil {
		t.Fatal(err)
	}
}
