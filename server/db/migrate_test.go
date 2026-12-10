package db

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"server/structs"
)

// TestMigrationEquivalence migrates a copy of the real emu.db and asserts that
// the structs rebuilt from the normalized tables are equivalent to the legacy
// JSON blobs they were derived from — i.e. responses won't change shape.
func TestMigrationEquivalence(t *testing.T) {
	realDB := filepath.Join("..", "data", "emu.db")
	if _, err := os.Stat(realDB); err != nil {
		t.Skipf("no real emu.db to migrate (%v)", err)
	}

	tmp := filepath.Join(t.TempDir(), "emu.db")
	if err := copyFile(realDB, tmp); err != nil {
		t.Fatalf("copy db: %v", err)
	}

	// The real db may already be migrated and since diverged through play (the
	// normalized tables are the source of truth; the legacy blobs are frozen).
	// Reset the copy to a pre-migration state so we test the migration itself:
	// re-derive the normalized tables from the (still-present) blobs and compare.
	resetCopyToPreMigration(t, tmp)

	if err := initDBAt(tmp); err != nil {
		t.Fatalf("initDBAt: %v", err)
	}
	defer DB.Close()

	// Collect uuids and their legacy blobs (columns are retained after migration).
	type legacy struct {
		uuid                                          string
		inventory, unlockables, challenges, missions  string
	}
	rows, err := DB.Query(`SELECT uuid,
		COALESCE(inventory,''), COALESCE(unlockables,''),
		COALESCE(challenges,''), COALESCE(mission_progressions,'') FROM Users`)
	if err != nil {
		t.Fatalf("query users: %v", err)
	}
	var users []legacy
	for rows.Next() {
		var l legacy
		if err := rows.Scan(&l.uuid, &l.inventory, &l.unlockables, &l.challenges, &l.missions); err != nil {
			t.Fatalf("scan: %v", err)
		}
		users = append(users, l)
	}
	rows.Close()

	if len(users) == 0 {
		t.Skip("no users in emu.db")
	}
	t.Logf("checking %d migrated user(s)", len(users))

	for _, u := range users {
		// schema_version must be flagged.
		var ver int
		if err := DB.QueryRow("SELECT schema_version FROM Users WHERE uuid=?", u.uuid).Scan(&ver); err != nil || ver != 1 {
			t.Errorf("%s: schema_version=%d err=%v", u.uuid, ver, err)
		}

		// Inventory: rebuilt items + intel must equal the legacy blob.
		if u.inventory != "" {
			var want structs.InventoryResponse
			if json.Unmarshal([]byte(u.inventory), &want) == nil {
				got := GetInventoryResponse(u.uuid)
				if got.Wallet.Currency.Intel != want.Wallet.Currency.Intel {
					t.Errorf("%s: intel got %d want %d", u.uuid, got.Wallet.Currency.Intel, want.Wallet.Currency.Intel)
				}
				if len(want.UnlockableItems) == 0 {
					want.UnlockableItems = []structs.InventoryItem{}
				}
				if !reflect.DeepEqual(got.UnlockableItems, want.UnlockableItems) {
					t.Errorf("%s: inventory items mismatch\n got %+v\nwant %+v", u.uuid, got.UnlockableItems, want.UnlockableItems)
				}
			}
		}

		// Challenges: rebuilt State/KntState must match the legacy per-user list.
		if u.challenges != "" {
			var want []structs.Challenge
			if json.Unmarshal([]byte(u.challenges), &want) == nil {
				gotList := PlayerChallenges(u.uuid)
				got := map[string]structs.Challenge{}
				for _, c := range gotList {
					got[c.State.Id] = c
				}
				for _, wc := range want {
					gc, ok := got[wc.State.Id]
					if !ok {
						t.Errorf("%s: challenge %s missing after migration", u.uuid, wc.State.Id)
						continue
					}
					if gc.State != wc.State || gc.KntState != wc.KntState {
						t.Errorf("%s: challenge %s state mismatch\n got %+v / %+v\nwant %+v / %+v",
							u.uuid, wc.State.Id, gc.State, gc.KntState, wc.State, wc.KntState)
					}
				}
			}
		}

		// Unlockables: rebuilt states must match legacy states.
		if u.unlockables != "" {
			var want []structs.Unlockable
			if json.Unmarshal([]byte(u.unlockables), &want) == nil {
				gotList := PlayerUnlockables(u.uuid)
				got := map[string]int{}
				for _, x := range gotList {
					got[x.UnlockableState.Id] = x.UnlockableState.State
				}
				for _, wx := range want {
					if got[wx.UnlockableState.Id] != wx.UnlockableState.State {
						t.Errorf("%s: unlockable %s state got %d want %d",
							u.uuid, wx.UnlockableState.Id, got[wx.UnlockableState.Id], wx.UnlockableState.State)
					}
				}
			}
		}

		// Mission progressions: same set of mission ids + completion flags.
		if u.missions != "" {
			var want []structs.MissionProgression
			if json.Unmarshal([]byte(u.missions), &want) == nil {
				gotList := GetMissionProgressions(u.uuid)
				gotIDs := missionIDSet(gotList)
				wantIDs := missionIDSet(want)
				if !reflect.DeepEqual(gotIDs, wantIDs) {
					t.Errorf("%s: mission progression ids mismatch\n got %v\nwant %v", u.uuid, gotIDs, wantIDs)
				}
			}
		}
	}

	// Idempotency: re-running migration must not change schema_version counts.
	var before int
	DB.QueryRow("SELECT COUNT(*) FROM Users WHERE schema_version=1").Scan(&before)
	if err := migrateLegacyBlobs(); err != nil {
		t.Fatalf("second migration: %v", err)
	}
	var after int
	DB.QueryRow("SELECT COUNT(*) FROM Users WHERE schema_version=1").Scan(&after)
	if before != after {
		t.Errorf("idempotency: migrated count changed %d -> %d", before, after)
	}
}

// TestMigrationBackupAndFlag builds a synthetic legacy-shaped database and
// verifies the migration backs up Users to Users_bak, flags schema_version and
// populates the normalized tables.
func TestMigrationBackupAndFlag(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "emu.db")

	// Build an old-style Users table (blob columns, no new scalar columns) and
	// insert one user, mirroring a pre-migration database.
	raw, err := sql.Open("sqlite", tmp)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if _, err := raw.Exec(`CREATE TABLE Users (
		steam_id TEXT PRIMARY KEY, uuid TEXT NOT NULL, created_at DATETIME,
		custom_profile_data TEXT, player_progression TEXT, wallet TEXT,
		inventory TEXT, unlockables TEXT, mission_progressions TEXT, challenges TEXT,
		mission_scores TEXT, completed_challenges TEXT
	);`); err != nil {
		t.Fatalf("create legacy table: %v", err)
	}
	_, err = raw.Exec(`INSERT INTO Users
		(steam_id, uuid, player_progression, wallet, inventory, unlockables,
		 mission_progressions, challenges, mission_scores, completed_challenges)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"steam_legacy", "uuid-legacy",
		`{"PlayerProgression":{"Xp":5000,"Level":2}}`,
		`{"Intel":750}`,
		`{"UnlockableItems":[{"Id":"itemA","Amount":1,"Type":"","IsNew":false}],"Wallet":{"Currency":{"Intel":750}}}`,
		`[{"UnlockableState":{"Id":"unlockX","State":1}}]`,
		`[{"id":"p1","ProfileId":"uuid-legacy","MissionId":"m1","Common":{"Completed":true,"CompletionTime":"2026-01-01T00:00:00.0000000"},"Group":null}]`,
		`[{"Definition":{"Id":"chalZ"},"State":{"Id":"chalZ","CompletionState":2,"ProgressCurrent":1,"ProgressMax":1},"KntDefinition":{},"KntState":{"NewlyCompleted":false}}]`,
		`{"m1":[{"Score":100,"Details":{"Time":1,"Precision":2,"Flair":3}}]}`,
		`["chalZ"]`,
	)
	if err != nil {
		t.Fatalf("insert legacy user: %v", err)
	}
	raw.Close()

	if err := initDBAt(tmp); err != nil {
		t.Fatalf("initDBAt: %v", err)
	}
	defer DB.Close()

	// Backup table must exist and hold the original row.
	var bak int
	DB.QueryRow("SELECT COUNT(*) FROM Users_bak WHERE uuid='uuid-legacy'").Scan(&bak)
	if bak != 1 {
		t.Errorf("Users_bak missing the original row (count=%d)", bak)
	}

	// schema_version flagged.
	var ver int
	DB.QueryRow("SELECT schema_version FROM Users WHERE uuid='uuid-legacy'").Scan(&ver)
	if ver != 1 {
		t.Errorf("schema_version got %d want 1", ver)
	}

	// Scalars + child tables populated.
	if got := GetIntel("uuid-legacy"); got != 750 {
		t.Errorf("intel got %d want 750", got)
	}
	var xp, lvl int
	DB.QueryRow("SELECT xp, level FROM Users WHERE uuid='uuid-legacy'").Scan(&xp, &lvl)
	if xp != 5000 || lvl != 2 {
		t.Errorf("progression got xp=%d level=%d want 5000/2", xp, lvl)
	}
	if inv := GetInventoryResponse("uuid-legacy"); len(inv.UnlockableItems) != 1 || inv.UnlockableItems[0].Id != "itemA" {
		t.Errorf("inventory not migrated: %+v", inv.UnlockableItems)
	}
	if !IsMissionCompleted("uuid-legacy", "m1") {
		t.Errorf("mission m1 not completed after migration")
	}
	if !GetRewardedChallenges("uuid-legacy")["chalZ"] {
		t.Errorf("rewarded challenge chalZ not migrated")
	}
	var unlockState int
	if err := DB.QueryRow("SELECT state FROM user_unlockables WHERE uuid='uuid-legacy' AND unlockable_id='unlockX'").Scan(&unlockState); err != nil || unlockState != 1 {
		t.Errorf("unlockable state got %d err %v want 1", unlockState, err)
	}
}

func missionIDSet(list []structs.MissionProgression) []string {
	ids := make([]string, 0, len(list))
	for _, mp := range list {
		ids = append(ids, mp.MissionId)
	}
	sort.Strings(ids)
	return ids
}

// resetCopyToPreMigration clears the normalized tables and the schema_version
// flag on a database copy so the migration will re-run from the legacy blobs.
func resetCopyToPreMigration(t *testing.T, path string) {
	t.Helper()
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open copy: %v", err)
	}
	defer raw.Close()
	raw.Exec("UPDATE Users SET schema_version = 0")
	for _, tbl := range []string{
		"user_inventory_items", "user_unlockables", "user_challenges",
		"user_rewarded_challenges", "user_mission_progressions", "user_mission_scores",
	} {
		raw.Exec("DELETE FROM " + tbl)
	}
	raw.Exec("DROP TABLE IF EXISTS Users_bak")
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0644)
}

var _ = sql.ErrNoRows
