package db

import (
	"path/filepath"
	"testing"

	"server/structs"
)

// Real escalation group from the embedded menucontent.json catalog.
const (
	escGroup = "4c269040-27f4-4f22-b733-5cdafc051bce"
	escTier1 = "41a5a0bc-f9bb-48ec-b820-7e6052833439"
	escTier2 = "f813e25d-1ce7-4023-a380-401ae7097872"
	escTier3 = "41d82fb9-ce4b-4779-a70c-4ee2f833049b"
)

func groupNext(t *testing.T, uuid, group string) string {
	t.Helper()
	var next string
	DB.QueryRow("SELECT COALESCE(next_mission_id,'') FROM user_mission_progressions WHERE uuid=? AND mission_id=?", uuid, group).Scan(&next)
	return next
}

// TestEscalationReadHealsStaleGroup verifies that a group flagged completed with
// a wrong next pointer (as produced by the old buggy logic / migrated as-is) is
// corrected on read, without any replay.
func TestEscalationReadHealsStaleGroup(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "emu.db")
	if err := initDBAt(tmp); err != nil {
		t.Fatalf("initDBAt: %v", err)
	}
	defer DB.Close()
	uuid := GetOrCreateUser("steam_stale")

	// Stale state: group flagged completed, next pointing back at tier2, only
	// tiers 1 & 2 actually done.
	DB.Exec("INSERT INTO user_mission_progressions (uuid, mission_id, progression_id, completed, next_mission_id) VALUES (?,?,?,1,?)", uuid, escGroup, "g", escTier2)
	DB.Exec("INSERT INTO user_mission_progressions (uuid, mission_id, progression_id, completed) VALUES (?,?,?,1)", uuid, escTier1, "p1")
	DB.Exec("INSERT INTO user_mission_progressions (uuid, mission_id, progression_id, completed) VALUES (?,?,?,1)", uuid, escTier2, "p2")

	group := findProgression(t, uuid, escGroup)
	if group.Common != nil {
		t.Errorf("group should NOT read as completed (only 2/3 tiers), Common=%v", group.Common)
	}
	if group.Group == nil || group.Group.NextMissionId != escTier3 {
		t.Errorf("group next got %+v want tier3 (first incomplete)", group.Group)
	}

	// Completing the final tier flips the derived group state to completed.
	DB.Exec("INSERT INTO user_mission_progressions (uuid, mission_id, progression_id, completed) VALUES (?,?,?,1)", uuid, escTier3, "p3")
	group = findProgression(t, uuid, escGroup)
	if group.Common == nil {
		t.Errorf("group should read as completed once all tiers are done")
	}
}

func findProgression(t *testing.T, uuid, missionID string) structs.MissionProgression {
	t.Helper()
	for _, mp := range GetMissionProgressions(uuid) {
		if mp.MissionId == missionID {
			return mp
		}
	}
	t.Fatalf("progression for %s not found", missionID)
	return structs.MissionProgression{}
}

func TestEscalationOutOfOrder(t *testing.T) {
	tmp := filepath.Join(t.TempDir(), "emu.db")
	if err := initDBAt(tmp); err != nil {
		t.Fatalf("initDBAt: %v", err)
	}
	defer DB.Close()

	// Sanity: the catalog resolves this escalation group.
	gid, children, idx, ok := escalationContext(escTier2)
	if !ok || gid != escGroup || idx != 1 || len(children) != 3 {
		t.Fatalf("escalationContext(tier2) = group=%s children=%v idx=%d ok=%v", gid, children, idx, ok)
	}

	// --- Scenario A: complete tier 2 first (out of order) ---
	uuidA := GetOrCreateUser("steam_escA")
	_, auto := completeMission(uuidA, escTier2)

	if len(auto) != 1 || auto[0] != escTier1 {
		t.Errorf("tier2 first: auto-completed got %v want [tier1]", auto)
	}
	if !IsMissionCompleted(uuidA, escTier1) {
		t.Error("tier1 should be auto-completed")
	}
	if !IsMissionCompleted(uuidA, escTier2) {
		t.Error("tier2 should be completed")
	}
	if IsMissionCompleted(uuidA, escTier3) {
		t.Error("tier3 should NOT be completed")
	}
	if IsMissionCompleted(uuidA, escGroup) {
		t.Error("group should NOT be marked completed with a tier remaining")
	}
	if next := groupNext(t, uuidA, escGroup); next != escTier3 {
		t.Errorf("group next got %s want tier3 (first incomplete)", next)
	}

	// Finishing the last tier completes the group.
	_, auto2 := completeMission(uuidA, escTier3)
	if len(auto2) != 0 {
		t.Errorf("tier3: expected no auto-completes, got %v", auto2)
	}
	if !IsMissionCompleted(uuidA, escGroup) {
		t.Error("group should be completed once all tiers are done")
	}

	// --- Scenario B: jump straight to tier 3 ---
	uuidB := GetOrCreateUser("steam_escB")
	_, autoB := completeMission(uuidB, escTier3)
	if len(autoB) != 2 {
		t.Errorf("tier3 first: expected 2 auto-completed tiers, got %v", autoB)
	}
	if !IsMissionCompleted(uuidB, escTier1) || !IsMissionCompleted(uuidB, escTier2) {
		t.Error("tiers 1 and 2 should be auto-completed when finishing tier 3 first")
	}
	if !IsMissionCompleted(uuidB, escGroup) {
		t.Error("group should be completed when all tiers done via tier-3 jump")
	}
}
