package db

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnlockAllOverlayIsNotStored(t *testing.T) {
	if err := initDBAt(filepath.Join(t.TempDir(), "emu.db")); err != nil {
		t.Fatal(err)
	}
	defer DB.Close()
	uuid := GetOrCreateUser("steam_overlay")

	UnlockAll = true
	defer func() { UnlockAll = false }()

	shown, stored := PlayerChallenges(uuid), StoredPlayerChallenges(uuid)
	if len(shown) == 0 || len(shown) != len(stored) {
		t.Fatalf("catalog sizes %d / %d", len(shown), len(stored))
	}
	for i := range shown {
		if shown[i].State.CompletionState != 2 {
			t.Fatalf("unlock-all should show %s complete", shown[i].State.Id)
		}
	}
	SaveChallengeStates(uuid, stored)
	var n int
	DB.QueryRow("SELECT COUNT(*) FROM user_challenges WHERE uuid = ?", uuid).Scan(&n)
	if n != 0 {
		t.Fatalf("saving stored states wrote %d rows, want 0", n)
	}
}

func TestRepairLeakedChallengeStates(t *testing.T) {
	dir := t.TempDir()
	if err := initDBAt(filepath.Join(dir, "emu.db")); err != nil {
		t.Fatal(err)
	}
	defer DB.Close()
	uuid := GetOrCreateUser("steam_leak")

	for _, r := range []struct {
		id    string
		state int
	}{{"leaked", 2}, {"earned", 2}, {"partial", 1}} {
		DB.Exec("INSERT INTO user_challenges (uuid, challenge_id, completion_state, progress_current, progress_max, newly_completed) VALUES (?, ?, ?, 1, 3, 0)", uuid, r.id, r.state)
	}
	MarkChallengesRewarded(uuid, []string{"earned"})

	backup := filepath.Join(dir, "backup")
	repairLeakedChallengeStates(backup)

	left := map[string]bool{}
	rows, _ := DB.Query("SELECT challenge_id FROM user_challenges WHERE uuid = ?", uuid)
	for rows.Next() {
		var id string
		rows.Scan(&id)
		left[id] = true
	}
	rows.Close()
	if left["leaked"] || !left["earned"] || !left["partial"] {
		t.Fatalf("after repair: %v, want earned + partial", left)
	}
	if m, _ := filepath.Glob(backup + "-*.db"); len(m) != 1 {
		t.Fatalf("backups %v, want 1", m)
	} else if st, err := os.Stat(m[0]); err != nil || st.Size() == 0 {
		t.Fatalf("backup unreadable: %v", err)
	}

	// Runs once: a later unrewarded completed row is left alone.
	DB.Exec("INSERT INTO user_challenges (uuid, challenge_id, completion_state, progress_current, progress_max, newly_completed) VALUES (?, 'later', 2, 1, 1, 0)", uuid)
	repairLeakedChallengeStates(backup)
	var n int
	DB.QueryRow("SELECT COUNT(*) FROM user_challenges WHERE uuid = ? AND challenge_id = 'later'", uuid).Scan(&n)
	if n != 1 {
		t.Fatal("repair ran a second time")
	}
}
