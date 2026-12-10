package db

import (
	"path/filepath"
	"testing"

	"server/structs"
)

// TestNewUserAndMutations exercises the typed DAL end-to-end on a fresh database:
// new-user baseline, inventory/wallet mutations, unlockable ownership, challenge
// completion persistence and mission-score top-10 trimming.
func TestNewUserAndMutations(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "emu.db")
	if err := initDBAt(tmp); err != nil {
		t.Fatalf("initDBAt: %v", err)
	}
	defer DB.Close()

	uuid := GetOrCreateUser("steam_test_1")
	if uuid == "" {
		t.Fatal("empty uuid")
	}

	// New users start with baseline inventory + 1000 Intel.
	loadBaselineInventory()
	inv := GetInventoryResponse(uuid)
	if got, want := len(inv.UnlockableItems), len(baselineInvItems); got != want {
		t.Fatalf("baseline item count got %d want %d", got, want)
	}
	if inv.Wallet.Currency.Intel != 1000 {
		t.Fatalf("baseline intel got %d want 1000", inv.Wallet.Currency.Intel)
	}

	// Purchase: deduct Intel + append a new item.
	before := len(inv.UnlockableItems)
	SetIntel(uuid, GetIntel(uuid)-250)
	AddInventoryItem(uuid, structs.InventoryItem{Id: "bought-1", Amount: 1, IsNew: true, Type: "Weapon"})
	inv = GetInventoryResponse(uuid)
	if inv.Wallet.Currency.Intel != 750 {
		t.Errorf("intel after purchase got %d want 750", inv.Wallet.Currency.Intel)
	}
	if len(inv.UnlockableItems) != before+1 {
		t.Errorf("item count after purchase got %d want %d", len(inv.UnlockableItems), before+1)
	}
	last := inv.UnlockableItems[len(inv.UnlockableItems)-1]
	if last.Id != "bought-1" || !last.IsNew || last.Type != "Weapon" {
		t.Errorf("appended item wrong: %+v", last)
	}

	// Unlockable ownership: default state comes from catalog; override persists.
	cat := UnlockableCatalog()
	if len(cat) == 0 {
		t.Fatal("empty unlockable catalog")
	}
	target := cat[0].UnlockableState.Id
	SetUnlockableState(uuid, target, 1)
	for _, u := range PlayerUnlockables(uuid) {
		if u.UnlockableState.Id == target && u.UnlockableState.State != 1 {
			t.Errorf("unlockable %s state got %d want 1", target, u.UnlockableState.State)
		}
	}

	// Challenge completion: mutate one, persist deltas, reload.
	challenges := PlayerChallenges(uuid)
	if len(challenges) == 0 {
		t.Fatal("empty challenge catalog")
	}
	cid := challenges[0].State.Id
	challenges[0].State.CompletionState = 2
	challenges[0].State.ProgressCurrent = challenges[0].State.ProgressMax
	challenges[0].KntState.NewlyCompleted = true
	SaveChallengeStates(uuid, challenges)

	reload := PlayerChallenges(uuid)
	var stored, deltaRows int
	DB.QueryRow("SELECT COUNT(*) FROM user_challenges WHERE uuid=?", uuid).Scan(&deltaRows)
	for _, c := range reload {
		if c.State.Id == cid {
			stored++
			if c.State.CompletionState != 2 || !c.KntState.NewlyCompleted {
				t.Errorf("challenge %s not persisted: %+v / %+v", cid, c.State, c.KntState)
			}
		}
	}
	if stored != 1 {
		t.Errorf("completed challenge not found on reload")
	}
	if deltaRows != 1 {
		t.Errorf("expected exactly 1 delta row, got %d (only non-default state should be stored)", deltaRows)
	}

	// ClearNewlyCompleted resets the flag but keeps the completion.
	ClearNewlyCompletedChallenges(uuid)
	for _, c := range PlayerChallenges(uuid) {
		if c.State.Id == cid && (c.KntState.NewlyCompleted || c.State.CompletionState != 2) {
			t.Errorf("after clear, challenge %s = %+v / %+v", cid, c.State, c.KntState)
		}
	}

	// Rewarded set.
	MarkChallengesRewarded(uuid, []string{cid})
	if !GetRewardedChallenges(uuid)[cid] {
		t.Errorf("challenge %s not marked rewarded", cid)
	}

	// Session rewards: xp/level/intel update + mission progression created.
	old, updated, mps, _ := ApplySessionRewards(uuid, 5000, 100, "mission-xyz")
	if updated.Xp != old.Xp+5000 {
		t.Errorf("xp got %d want %d", updated.Xp, old.Xp+5000)
	}
	if updated.Level != LevelForXp(updated.Xp) {
		t.Errorf("level got %d want %d", updated.Level, LevelForXp(updated.Xp))
	}
	if !IsMissionCompleted(uuid, "mission-xyz") {
		t.Errorf("mission-xyz not marked completed")
	}
	if len(mps) == 0 {
		t.Errorf("no mission progressions returned")
	}

	// Mission scores: keep only top 10, best first.
	for i := 0; i < 15; i++ {
		SetMissionScore(uuid, "mission-xyz", i*100, structs.ScoreDetails{Time: i}, float64(100+i))
	}
	var kept int
	DB.QueryRow("SELECT COUNT(*) FROM user_mission_scores WHERE uuid = ? AND mission_id = ?", uuid, "mission-xyz").Scan(&kept)
	if kept != 10 {
		t.Errorf("kept %d scores want 10", kept)
	}
	if lb := MissionLeaderboard("mission-xyz"); len(lb) != 1 || lb[0].Score != 1400 || lb[0].GameTime != 114 {
		t.Errorf("leaderboard got %+v want one row: score 1400, game time 114", lb)
	}
	if best := GetMissionScore(uuid, "mission-xyz"); best.Score != 1400 {
		t.Errorf("best score got %d want 1400", best.Score)
	}
}
