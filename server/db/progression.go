package db

import (
	"encoding/json"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"server/structs"
)

var progressionMutex sync.Mutex

// completionTimeLayout matches the timestamp format the game client expects.
const completionTimeLayout = "2006-01-02T15:04:05.0000000"

var defaultXpThresholds = []int{
	3950, 7900, 11850, 15800, 19750, 23700, 27650, 31600,
	35550, 39500, 43450, 47400, 51350, 55300, 100000,
}

// XpThresholds is the same list GetMenuContent sends as PlayerLevels, so the
// level the server reports always agrees with the client's XP bar.
func XpThresholds() []int {
	if t := MenuCatalogV2().PlayerLevels.XpThresholds; len(t) > 0 {
		return t
	}
	return defaultXpThresholds
}

func LevelForXp(xp int) int {
	level := 1
	for _, threshold := range XpThresholds() {
		if xp >= threshold {
			level++
		} else {
			break
		}
	}
	return level
}

func GetProgressionSnapshot(userUUID string) (structs.ProgressionSnapshot, error) {
	var snap structs.ProgressionSnapshot
	err := DB.QueryRow("SELECT xp, level, intel FROM Users WHERE uuid = ?", userUUID).
		Scan(&snap.Xp, &snap.Level, &snap.Intel)
	if err != nil {
		return snap, err
	}

	snap.Level = LevelForXp(snap.Xp)
	return snap, nil
}

func ApplySessionRewards(userUUID string, xpGain, intelGain int, missionID string) (old, updated structs.ProgressionSnapshot, missionProgressions []structs.MissionProgression, autoCompletedTiers []string) {
	progressionMutex.Lock()
	defer progressionMutex.Unlock()

	old, _ = GetProgressionSnapshot(userUUID)

	updated = old
	updated.Xp = old.Xp + xpGain
	updated.Intel = old.Intel + intelGain
	if updated.Intel < 0 {
		updated.Intel = 0
	}
	updated.Level = LevelForXp(updated.Xp)

	if _, err := DB.Exec(
		"UPDATE Users SET xp = ?, level = ?, intel = ? WHERE uuid = ?",
		updated.Xp, updated.Level, updated.Intel, userUUID,
	); err != nil {
		log.Printf("[Server DB] Error applying session rewards for %s: %v", userUUID, err)
	}

	missionProgressions = []structs.MissionProgression{} // sent as [], never null
	if missionID != "" {
		missionProgressions, autoCompletedTiers = completeMission(userUUID, missionID)
	}
	return old, updated, missionProgressions, autoCompletedTiers
}

func GetMissionProgressions(userUUID string) []structs.MissionProgression {
	type row struct {
		missionID, progID, completionTime, next, checkpoints string
		completed                                            bool
		gameTime                                             float64
	}
	var raw []row
	done := map[string]bool{}

	rows, err := DB.Query(
		"SELECT mission_id, progression_id, completed, COALESCE(completion_time,''), COALESCE(next_mission_id,''), COALESCE(best_game_time,0), COALESCE(checkpoint_times,'') FROM user_mission_progressions WHERE uuid = ? ORDER BY rowid",
		userUUID,
	)
	if err != nil {
		return []structs.MissionProgression{}
	}
	for rows.Next() {
		var r row
		var c int
		if rows.Scan(&r.missionID, &r.progID, &c, &r.completionTime, &r.next, &r.gameTime, &r.checkpoints) == nil {
			r.completed = c != 0
			raw = append(raw, r)
			if r.completed {
				done[r.missionID] = true
			}
		}
	}
	rows.Close()

	groups := escalationGroups()
	emittedGroups := map[string]bool{}

	list := make([]structs.MissionProgression, 0, len(raw))
	for _, r := range raw {
		completed, next, completionTime := r.completed, r.next, r.completionTime

		if children, ok := groups[r.missionID]; ok {
			emittedGroups[r.missionID] = true
			nextTier, allDone := "", true
			for _, c := range children {
				if !done[c] {
					if nextTier == "" {
						nextTier = c
					}
					allDone = false
				}
			}
			if allDone && len(children) > 0 {
				nextTier = children[len(children)-1]
			}
			completed, next = allDone, nextTier

			if UnlockAll && len(children) > 0 {
				next = children[len(children)-1]
				completed = false
			}
		}

		mp := structs.MissionProgression{Id: r.progID, ProfileId: userUUID, MissionId: r.missionID}
		if completed {
			mp.Common = &structs.MissionCommon{Completed: true, CompletionTime: completionTime, GameTime: r.gameTime}
		}
		mp.Race = raceProgression(r.checkpoints)
		if next != "" {
			mp.Group = &structs.MissionProgressionGroup{NextMissionId: next}
		}
		list = append(list, mp)
	}

	if UnlockAll {
		for groupID, children := range groups {
			if emittedGroups[groupID] || len(children) == 0 {
				continue
			}
			list = append(list, structs.MissionProgression{
				Id:        uuid.NewSHA1(uuid.NameSpaceOID, []byte(groupID)).String(),
				ProfileId: userUUID,
				MissionId: groupID,
				Group:     &structs.MissionProgressionGroup{NextMissionId: children[len(children)-1]},
			})
		}
	}
	return list
}

var (
	escGroupsOnce sync.Once
	escGroupsData map[string][]string
)

func escalationGroups() map[string][]string {
	escGroupsOnce.Do(func() {
		escGroupsData = map[string][]string{}
		for _, m := range MenuCatalogV2().Missions {
			if tiers := m.Mission.Tiers(); len(tiers) > 0 {
				escGroupsData[m.Mission.Id] = tiers
			}
		}
	})
	return escGroupsData
}

type rowScanner interface {
	Scan(dest ...interface{}) error
}

func scanMissionProgression(rows rowScanner, userUUID string) (structs.MissionProgression, bool) {
	var (
		missionID, progID           string
		completed                   int
		completionTime, nextMission *string
		gameTime                    float64
		checkpoints                 string
	)
	if rows.Scan(&missionID, &progID, &completed, &completionTime, &nextMission, &gameTime, &checkpoints) != nil {
		return structs.MissionProgression{}, false
	}
	mp := structs.MissionProgression{Id: progID, ProfileId: userUUID, MissionId: missionID}
	if completed != 0 {
		ct := ""
		if completionTime != nil {
			ct = *completionTime
		}
		mp.Common = &structs.MissionCommon{Completed: true, CompletionTime: ct, GameTime: gameTime}
	}
	mp.Race = raceProgression(checkpoints)
	if nextMission != nil && *nextMission != "" {
		mp.Group = &structs.MissionProgressionGroup{NextMissionId: *nextMission}
	}
	return mp, true
}

func IsMissionCompleted(userUUID, missionID string) bool {
	var completed int
	err := DB.QueryRow(
		"SELECT completed FROM user_mission_progressions WHERE uuid = ? AND mission_id = ?",
		userUUID, missionID,
	).Scan(&completed)
	return err == nil && completed != 0
}

// completeMission returns the rows it changed. Like IOI, a replay of a finished
// mission changes nothing and keeps the original completion date.
func completeMission(userUUID, missionID string) (changed []structs.MissionProgression, autoCompleted []string) {
	now := time.Now().UTC().Format(completionTimeLayout)
	changedIDs := []string{}

	markTier := func(mid string) bool {
		if IsMissionCompleted(userUUID, mid) {
			return false
		}
		ensureMissionRow(userUUID, mid)
		DB.Exec(
			"UPDATE user_mission_progressions SET completed = 1, completion_time = ? WHERE uuid = ? AND mission_id = ?",
			now, userUUID, mid,
		)
		changedIDs = appendUnique(changedIDs, mid)
		return true
	}

	markTier(missionID)

	groupID, children, index, isTier := escalationContext(missionID)
	for i := 0; i < index; i++ {
		if markTier(children[i]) {
			autoCompleted = append(autoCompleted, children[i])
		}
	}
	if len(changedIDs) == 0 {
		return []structs.MissionProgression{}, nil
	}

	if isTier {
		nextTier, allDone := firstIncompleteTier(userUUID, children)
		ensureMissionRow(userUUID, groupID)
		if allDone {
			DB.Exec(
				"UPDATE user_mission_progressions SET completed = 1, completion_time = ?, next_mission_id = ? WHERE uuid = ? AND mission_id = ?",
				now, nextTier, userUUID, groupID,
			)
		} else {
			DB.Exec(
				"UPDATE user_mission_progressions SET completed = 0, completion_time = NULL, next_mission_id = ? WHERE uuid = ? AND mission_id = ?",
				nextTier, userUUID, groupID,
			)
		}
		changedIDs = appendUnique(changedIDs, groupID)
	}

	for _, unlock := range sequentialUnlocks(missionID) {
		ensureMissionRow(userUUID, unlock.MissionID)
		DB.Exec(
			"UPDATE user_mission_progressions SET completed = 1, completion_time = ?, next_mission_id = ? WHERE uuid = ? AND mission_id = ?",
			now, unlock.NextMissionID, userUUID, unlock.MissionID,
		)
		changedIDs = appendUnique(changedIDs, unlock.MissionID)
	}

	changed = make([]structs.MissionProgression, 0, len(changedIDs))
	for _, mid := range changedIDs {
		if mp, ok := getMissionProgression(userUUID, mid); ok {
			changed = append(changed, mp)
		}
	}
	return changed, autoCompleted
}

func firstIncompleteTier(userUUID string, children []string) (nextTier string, allDone bool) {
	allDone = true
	for _, c := range children {
		if !IsMissionCompleted(userUUID, c) {
			if nextTier == "" {
				nextTier = c
			}
			allDone = false
		}
	}
	if allDone && len(children) > 0 {
		nextTier = children[len(children)-1]
	}
	return nextTier, allDone
}

func ensureMissionRow(userUUID, missionID string) {
	DB.Exec(
		"INSERT OR IGNORE INTO user_mission_progressions (uuid, mission_id, progression_id, completed) VALUES (?, ?, ?, 0)",
		userUUID, missionID, uuid.New().String(),
	)
}

func getMissionProgression(userUUID, missionID string) (structs.MissionProgression, bool) {
	row := DB.QueryRow(
		"SELECT mission_id, progression_id, completed, completion_time, next_mission_id, COALESCE(best_game_time,0), COALESCE(checkpoint_times,'') FROM user_mission_progressions WHERE uuid = ? AND mission_id = ?",
		userUUID, missionID,
	)
	return scanMissionProgression(row, userUUID)
}

func appendUnique(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

type missionUnlock struct {
	MissionID     string
	NextMissionID string
	Complete      bool
}

func escalationContext(missionID string) (groupID string, children []string, index int, ok bool) {
	for _, m := range MenuCatalogV2().Missions {
		ch := m.Mission.Tiers()
		for i, cid := range ch {
			if cid == missionID {
				return m.Mission.Id, ch, i, true
			}
		}
	}
	return "", nil, 0, false
}

func sequentialUnlocks(missionID string) []missionUnlock {
	var unlocks []missionUnlock
	for _, list := range MenuCatalogV2().MissionLists {
		if len(list.Missions) < 2 {
			continue
		}
		for i, id := range list.Missions {
			if id == missionID && i+1 < len(list.Missions) {
				unlocks = append(unlocks, missionUnlock{
					MissionID:     missionID,
					NextMissionID: list.Missions[i+1],
				})
				break
			}
		}
	}
	return unlocks
}

func raceProgression(stored string) *structs.MissionRace {
	if stored == "" {
		return nil
	}
	var times []float64
	if json.Unmarshal([]byte(stored), &times) != nil || len(times) == 0 {
		return nil
	}
	return &structs.MissionRace{CheckpointTimes: times}
}

func RecordMissionTime(userUUID, missionID string, gameTime float64, checkpoints []float64) {
	if missionID == "" || gameTime <= 0 {
		return
	}
	ensureMissionRow(userUUID, missionID)
	cp := ""
	if len(checkpoints) > 0 {
		b, _ := json.Marshal(checkpoints)
		cp = string(b)
	}
	if _, err := DB.Exec(
		`UPDATE user_mission_progressions SET best_game_time = ?, checkpoint_times = ?
		 WHERE uuid = ? AND mission_id = ? AND (best_game_time IS NULL OR best_game_time <= 0 OR best_game_time > ?)`,
		gameTime, cp, userUUID, missionID, gameTime,
	); err != nil {
		logErr("record mission time", userUUID, err)
	}
}

func EscalationTier(userUUID, missionID string) (tier, unlocked, max int, ok bool) {
	_, tiers, index, isTier := escalationContext(missionID)
	if !isTier {
		m, _ := MissionByID(missionID)
		tiers = m.Tiers()
	}
	if len(tiers) == 0 {
		return 0, 0, 0, false
	}
	next, _ := firstIncompleteTier(userUUID, tiers)
	unlocked = slices.Index(tiers, next) + 1
	if UnlockAll {
		unlocked = len(tiers)
	}
	if isTier {
		return index + 1, unlocked, len(tiers), true
	}
	return unlocked, unlocked, len(tiers), true
}
