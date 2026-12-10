package db

import (
	"path/filepath"
	"testing"
)

func itemCount(t *testing.T, uuid string) int {
	t.Helper()
	var n int
	DB.QueryRow("SELECT COUNT(*) FROM user_inventory_items WHERE uuid = ?", uuid).Scan(&n)
	return n
}

func hasItem(t *testing.T, uuid, itemID string) bool {
	t.Helper()
	var n int
	DB.QueryRow("SELECT COUNT(*) FROM user_inventory_items WHERE uuid = ? AND item_id = ?", uuid, itemID).Scan(&n)
	return n > 0
}

func TestEnsureBaselineInventory(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "emu.db")
	if err := initDBAt(tmp); err != nil {
		t.Fatalf("initDBAt: %v", err)
	}
	defer DB.Close()

	loadBaselineInventory()
	baseN := len(baselineInvItems)
	if baseN == 0 {
		t.Skip("no baseline inventory items embedded")
	}

	// Simulate an existing account created before some baseline items existed:
	// insert the user but only the first baseline item.
	uuid := "legacy-acct"
	DB.Exec("INSERT INTO Users (steam_id, uuid, xp, level, intel, schema_version) VALUES (?,?,0,1,1000,1)", "steamX", uuid)
	first := baselineInvItems[0]
	DB.Exec("INSERT INTO user_inventory_items (uuid, item_id, amount, type, is_new) VALUES (?,?,1,?,0)", uuid, first.Id, first.Type)

	if got := itemCount(t, uuid); got != 1 {
		t.Fatalf("precondition: item count %d want 1", got)
	}

	// Top-up should add every other baseline item exactly once.
	EnsureBaselineInventory()
	if got := itemCount(t, uuid); got != baseN {
		t.Errorf("after top-up: item count %d want %d", got, baseN)
	}
	for _, it := range baselineInvItems {
		if !hasItem(t, uuid, it.Id) {
			t.Errorf("missing baseline item after top-up: %s", it.Id)
		}
	}

	// Idempotent: a second run must not duplicate anything.
	EnsureBaselineInventory()
	if got := itemCount(t, uuid); got != baseN {
		t.Errorf("after second top-up: item count %d want %d (no duplicates)", got, baseN)
	}

	// A brand-new account (seeded with the full baseline) is unaffected.
	newUUID := GetOrCreateUser("steamNew")
	before := itemCount(t, newUUID)
	EnsureBaselineInventory()
	if after := itemCount(t, newUUID); after != before {
		t.Errorf("new account changed by top-up: %d -> %d", before, after)
	}
}
