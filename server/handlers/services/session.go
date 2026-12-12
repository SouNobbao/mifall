package services

import (
	"encoding/json"
	"io"
	"log"
	"net/http"

	"server/db"
	"server/structs"

	"github.com/google/uuid"
)

// missionTypeHub is the Gameplay.Type of the online hub; the client reads
// MissionType as an enum and the hub has no type of its own.
const missionTypeHub = 3

func HandleGetForPlay(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)

	bodyBytes, _ := io.ReadAll(r.Body)
	var req structs.GetForPlayRequest
	json.Unmarshal(bodyBytes, &req)
	log.Printf("[Server] GetForPlay missionId: %s", req.MissionId)

	var resp structs.GetForPlayResponse
	resp.Static.Mission = db.HubTemplate().Static.Mission
	if m, ok := db.MissionByID(req.MissionId); ok {
		resp.Static.Mission = m
	}
	sessionID := uuid.New().String()
	resp.Dynamic.NewSessionId = sessionID

	if userUUID := getUserUUID(r); userUUID != "" {
		// Clear newly completed flags on challenges so animations don't loop endlessly.
		db.ClearNewlyCompletedChallenges(userUUID)
		db.SetActiveSession(userUUID, sessionID, req.MissionId)

		if req.MissionId == "" || resp.Static.Mission.Gameplay.Type == missionTypeHub {
			// The hub replays the last session: its recap reads SessionResult and
			// the Intel/rank animation runs from Previous to Current.
			snap, _ := db.GetProgressionSnapshot(userUUID)
			now := structs.HubSnapshot{Intel: snap.Intel, Rank: snap.Level, Level: snap.Level}
			resp.Dynamic.Progression.Hub = structs.HubProgression{Previous: now, Current: now}
			if last := db.TakeLastSessionResult(userUUID); last != nil {
				old := last.SessionProgression.Old
				resp.Dynamic.Progression.Hub.Previous = structs.HubSnapshot{Intel: old.Intel, Rank: old.Level, Level: old.Level}
				resp.Dynamic.SessionResult = last
			}
		} else if _, unlocked, max, ok := db.EscalationTier(userUUID, req.MissionId); ok {
			resp.Dynamic.Progression.Group = &structs.TierProgression{CurrentTier: unlocked, MaxTier: max}
		}
	}

	out, _ := json.Marshal(resp)
	writeJSON(w, out)
}

func HandleStopSession(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	uuid := getUserUUID(r)
	if uuid == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	bodyBytes, _ := io.ReadAll(r.Body)
	log.Printf("[Server] StopSession body: %s", string(bodyBytes))

	var req structs.StopSessionRequest
	json.Unmarshal(bodyBytes, &req)

	// The request carries no mission id; resolve the active session GetForPlay set.
	sessionID, missionID := db.GetActiveSession(uuid)
	if sessionID == "" {
		sessionID = req.SessionId
	}
	mission, _ := db.MissionByID(missionID)
	var missionType interface{}
	if missionID != "" && mission.Gameplay.Type != missionTypeHub {
		missionType = mission.Gameplay.Type
	}

	completed := req.Score > 0 || mission.Gameplay.Type == 2
	alreadyCompleted := missionID != "" && db.IsMissionCompleted(uuid, missionID)
	rewardXp, rewardIntel := sessionRewards(mission.Gameplay.Rewards.Xp, mission.Gameplay.Rewards.Intel, completed, alreadyCompleted)

	// Old = where the session started, so challenge rewards earned during it
	// show up between Old and New on the results screen.
	totals := db.EndSession(uuid)
	missionProgressions := []structs.MissionProgression{}
	tier := 1
	if missionID != "" {
		completedMissionID := ""
		if completed {
			completedMissionID = missionID
			db.RecordMissionTime(uuid, missionID, req.GameTime, req.SessionDetails.CheckpointTimes)
		}
		var autoTiers []string
		_, _, missionProgressions, autoTiers = db.ApplySessionRewards(uuid, rewardXp, rewardIntel, completedMissionID)

		// Out-of-order escalation play: an earlier tier was auto-completed because
		// a later one was finished first. Grant the earlier tier(s) their
		// first-clear rewards so the player isn't shorted.
		extraXp, extraIntel := 0, 0
		for _, tierID := range autoTiers {
			t, _ := db.MissionByID(tierID)
			txp, tintel := sessionRewards(t.Gameplay.Rewards.Xp, t.Gameplay.Rewards.Intel, true, false)
			extraXp += txp
			extraIntel += tintel
		}
		if extraXp > 0 || extraIntel > 0 {
			db.ApplySessionRewards(uuid, extraXp, extraIntel, "")
			rewardXp += extraXp
			rewardIntel += extraIntel
			log.Printf("[Server] Auto-completed %d earlier tier(s) for %s: +%d XP, +%d Intel", len(autoTiers), uuid, extraXp, extraIntel)
		}
		if t, _, _, ok := db.EscalationTier(uuid, missionID); ok {
			tier = t
		}
	}
	updated, _ := db.GetProgressionSnapshot(uuid)

	prev := db.GetMissionScore(uuid, missionID)
	cur := req.ScoreDetails
	diff := structs.ScoreDetails{
		Time:      cur.Time - prev.Details.Time,
		Precision: cur.Precision - prev.Details.Precision,
		Flair:     cur.Flair - prev.Details.Flair,
	}
	if missionID != "" && req.Score > prev.Score {
		db.SetMissionScore(uuid, missionID, req.Score, cur, req.GameTime)
	}

	stopReason := 1 // aborted / hub
	if completed {
		stopReason = 0 // completed
	}

	rewards := structs.Rewards{Xp: rewardXp, Intel: rewardIntel, Unlockables: []interface{}{}}
	total := structs.Rewards{Xp: rewardXp + totals.ChallengeXp, Intel: rewardIntel + totals.ChallengeIntel, Unlockables: []interface{}{}}
	result := structs.SessionResult{
		SessionId:              sessionID,
		MissionId:              missionID,
		MissionType:            missionType,
		MissionTier:            tier,
		MissionProgressions:    missionProgressions,
		Rewards:                rewards,
		TotalRewards:           total,
		SessionProgression:     structs.SessionProgression{Old: totals.Start, New: updated},
		AnyChallengesCompleted: totals.ChallengesCompleted > 0,
		GameTime:               req.GameTime,
		StopReason:             stopReason,
		Score:                  req.Score,
		ScoreDetails:           &cur,
		ScoreDetailsDiff:       &diff,
		PreviousScore:          prev.Score,
	}

	log.Printf("[Server] StopSession mission=%s score=%d (+%d XP, +%d Intel, %d challenge(s)) Lvl %d->%d Intel %d->%d",
		missionID, req.Score, total.Xp, total.Intel, totals.ChallengesCompleted, totals.Start.Level, updated.Level, totals.Start.Intel, updated.Intel)

	db.SaveLastSessionResult(uuid, result)

	out, _ := json.Marshal(result)
	writeJSON(w, out)
}

// sessionRewards applies the catalog rewards of a mission: XP on the first
// clear, Intel on every clear, nothing for an unfinished session.
func sessionRewards(baseXp, baseIntel int, completed, alreadyCompleted bool) (xp, intel int) {
	if !completed {
		return 0, 0
	}
	if alreadyCompleted {
		return 0, baseIntel
	}
	return baseXp, baseIntel
}
