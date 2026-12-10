package db

import "testing"

func TestSequentialUnlocksOperationNextMission(t *testing.T) {
	unlocks := sequentialUnlocks("11ba6d05-0a5c-42a8-a53b-766e845d2404")
	assertUnlock(t, unlocks, "11ba6d05-0a5c-42a8-a53b-766e845d2404", "bab91fc6-6ce2-42eb-ba38-7d938da6179c", false)
}

func TestSequentialUnlocksStoryTrainingNextMission(t *testing.T) {
	unlocks := sequentialUnlocks("4d77a793-ebac-4082-9fa8-ca1fcae9809e")
	assertUnlock(t, unlocks, "4d77a793-ebac-4082-9fa8-ca1fcae9809e", "dac96d88-d7a7-44e5-8360-348a995fef61", false)
}

func TestEscalationContextResolvesParentAndTiers(t *testing.T) {
	group, children, index, ok := escalationContext("fbf521ae-4d12-47ab-af54-e3426f6e17bf")
	if !ok {
		t.Fatal("expected fbf521ae to resolve as an escalation tier")
	}
	if group != "dc428da4-ff92-46a8-b841-e9f0b5458dac" {
		t.Errorf("group got %s want dc428da4", group)
	}
	if index != 0 {
		t.Errorf("index got %d want 0", index)
	}
	if len(children) < 2 || children[1] != "a5147c00-1cc0-4bc4-a1ea-1d81d1d3ab00" {
		t.Errorf("children[1] (next tier) got %v want a5147c00", children)
	}
}

func assertUnlock(t *testing.T, unlocks []missionUnlock, missionID, nextMissionID string, complete bool) {
	t.Helper()
	for _, unlock := range unlocks {
		if unlock.MissionID == missionID && unlock.NextMissionID == nextMissionID && unlock.Complete == complete {
			return
		}
	}
	t.Fatalf("missing unlock mission=%s next=%s complete=%v in %#v", missionID, nextMissionID, complete, unlocks)
}
