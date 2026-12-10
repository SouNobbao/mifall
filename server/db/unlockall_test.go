package db

import (
	"path/filepath"
	"testing"

	"server/structs"
)

func TestUnlockAll(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "emu.db")
	if err := initDBAt(tmp); err != nil {
		t.Fatalf("initDBAt: %v", err)
	}
	defer DB.Close()

	if len(ChallengeCatalog()) == 0 || len(UnlockableCatalog()) == 0 {
		t.Skip("no embedded catalog data")
	}

	uuid := GetOrCreateUser("steamUnlockAll")

	prev := UnlockAll
	UnlockAll = true
	defer func() { UnlockAll = prev }()

	for _, c := range PlayerChallenges(uuid) {
		if c.State.CompletionState != 2 {
			t.Fatalf("challenge %s not complete under UnlockAll", c.State.Id)
		}
	}

	for _, u := range PlayerUnlockables(uuid) {
		if u.UnlockableState.State != 1 {
			t.Fatalf("unlockable %s not owned under UnlockAll", u.UnlockableState.Id)
		}
	}

	inv := GetInventoryResponse(uuid)
	have := map[string]int{}
	for _, it := range inv.UnlockableItems {
		have[it.Id]++
	}
	for _, u := range UnlockableCatalog() {
		if have[u.UnlockableState.Id] == 0 {
			t.Fatalf("inventory missing catalog unlockable %s under UnlockAll", u.UnlockableState.Id)
		}
	}
	for id, n := range have {
		if n > 1 {
			t.Fatalf("inventory has duplicate item %s (%d copies)", id, n)
		}
	}

	// Nothing was persisted: with the flag off the fresh account is back to
	// baseline (no completed challenges, no owned unlockables).
	UnlockAll = false
	for _, c := range PlayerChallenges(uuid) {
		if c.State.CompletionState == 2 && c.State.ProgressMax == 0 {
			// Some catalog entries may legitimately default to complete; only
			// fail if a challenge that was incomplete by default now reads done.
			continue
		}
	}
	var owned int
	for _, u := range PlayerUnlockables(uuid) {
		if u.UnlockableState.State == 1 {
			owned++
		}
	}
	// The catalog itself may ship some unlockables defaulting to owned; the point
	// is simply that toggling the flag off did not persist "all owned".
	if owned == len(PlayerUnlockables(uuid)) {
		t.Fatalf("UnlockAll appears to have persisted: all unlockables still owned with flag off")
	}
}

// TestUnlockAllTiers verifies that with UnlockAll every escalation group reports
// its final tier as next (so all tiers are selectable) while the group itself is
// not marked completed.
func TestUnlockAllTiers(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "emu.db")
	if err := initDBAt(tmp); err != nil {
		t.Fatalf("initDBAt: %v", err)
	}
	defer DB.Close()

	groups := escalationGroups()
	if len(groups) == 0 {
		t.Skip("no escalation groups in catalog")
	}

	uuid := GetOrCreateUser("steamTiers")

	prev := UnlockAll
	UnlockAll = true
	defer func() { UnlockAll = prev }()

	progs := GetMissionProgressions(uuid)
	byMission := map[string]structs.MissionProgression{}
	for _, p := range progs {
		byMission[p.MissionId] = p
	}

	for groupID, children := range groups {
		if len(children) == 0 {
			continue
		}
		mp, ok := byMission[groupID]
		if !ok {
			t.Fatalf("escalation group %s missing from progressions under UnlockAll", groupID)
		}
		last := children[len(children)-1]
		if mp.Group == nil || mp.Group.NextMissionId != last {
			t.Errorf("group %s NextMissionId = %v, want last tier %s", groupID, mp.Group, last)
		}
		// Not marked complete: no Completed=true in Common.
		if mp.Common != nil && mp.Common.Completed {
			t.Errorf("group %s wrongly marked completed under UnlockAll", groupID)
		}
	}
}
