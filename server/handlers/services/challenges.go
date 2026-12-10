package services

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"

	"server/db"
	"server/structs"
)

var (
	challengeLinksOnce sync.Once
	challengeLinksMap  map[string][]string
)

func challengeLinks() map[string][]string {
	challengeLinksOnce.Do(func() {
		challengeLinksMap = map[string][]string{}
		data, err := readDataFile("challenge_links.json")
		if err != nil {
			return
		}
		var doc struct {
			Links map[string]struct {
				Children []struct {
					UUID string `json:"uuid"`
				} `json:"children"`
			} `json:"links"`
		}
		if json.Unmarshal(data, &doc) != nil {
			return
		}
		for k, v := range doc.Links {
			ids := make([]string, 0, len(v.Children))
			for _, c := range v.Children {
				if id := normalizeChallengeID(c.UUID); id != "" {
					ids = append(ids, id)
				}
			}
			if len(ids) > 0 {
				challengeLinksMap[normalizeChallengeID(k)] = ids
			}
		}
	})
	return challengeLinksMap
}

func HandleChallenges(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	uuid := getUserUUID(r)
	if uuid == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	var req struct {
		Query string `json:"query"`
	}
	bodyBytes, _ := io.ReadAll(r.Body)
	json.Unmarshal(bodyBytes, &req)

	challenges := db.PlayerChallenges(uuid)
	if len(challenges) == 0 {
		writeJSON(w, []byte(`[]`))
		return
	}

	// Recalculate parent challenge progress so stale DB data is corrected.
	recalcParentProgress(challenges)

	var filtered []structs.Challenge
	if req.Query != "" && !strings.EqualFold(req.Query, "all") {
		queryTags := strings.Split(req.Query, "|")
		for _, c := range challenges {
			match := false
			for _, tag := range c.KntDefinition.Tags {
				for _, q := range queryTags {
					if strings.EqualFold(tag, q) {
						match = true
						break
					}
				}
				if match {
					break
				}
			}
			if match {
				filtered = append(filtered, c)
			}
		}
	} else {
		filtered = challenges
	}

	out, _ := json.Marshal(filtered)
	writeJSON(w, out)
}

func HandleChallengeMosaic(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)

	bodyBytes, _ := io.ReadAll(r.Body)
	var req struct {
		MissionId string
		ProfileId string
	}
	var raw map[string]interface{}
	json.Unmarshal(bodyBytes, &raw)
	for k, v := range raw {
		str, ok := v.(string)
		if !ok {
			continue
		}
		if strings.EqualFold(k, "missionId") {
			req.MissionId = str
		} else if strings.EqualFold(k, "profileId") {
			req.ProfileId = str
		}
	}

	mosaic := structs.ChallengeMosaicResponse{
		MissionId:  req.MissionId,
		Challenges: []structs.Challenge{},
	}

	if req.ProfileId == "" {
		req.ProfileId = getUserUUID(r)
	}

	if req.ProfileId != "" {
		playerChallenges := db.PlayerChallenges(req.ProfileId)
		if len(playerChallenges) > 0 {
			recalcParentProgress(playerChallenges)

			// Find mission tags
			if req.MissionId == "" {
				_, req.MissionId = db.GetActiveSession(req.ProfileId)
			}
			var missionTags []string
			if m, ok := db.MissionByID(req.MissionId); ok {
				missionTags = m.Gameplay.Tags
			}

			// Find challenges matching mission tags OR online_global
			for _, pc := range playerChallenges {
				matchedTag := false
				for _, ct := range pc.KntDefinition.Tags {
					if ct == "online_global" {
						matchedTag = true
						break
					}
					for _, mt := range missionTags {
						if ct == mt {
							matchedTag = true
							break
						}
					}
					if matchedTag {
						break
					}
				}
				if matchedTag {
					mosaic.Challenges = append(mosaic.Challenges, pc)
				}
			}
		}
	}

	out, _ := json.Marshal(mosaic)
	writeJSON(w, out)
}

func HandleCompleteCachedChallenges(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	uuid := getUserUUID(r)
	if uuid == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	bodyBytes, _ := io.ReadAll(r.Body)
	log.Printf("[Server] CompleteCachedChallenges body: %s", string(bodyBytes))

	var req struct {
		ChallengeIds []string `json:"challengeIds"`
	}
	json.Unmarshal(bodyBytes, &req)
	writeChallengeResult(w, uuid, req.ChallengeIds)
}

func HandleCompleteActiveChallenge(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	uuid := getUserUUID(r)
	if uuid == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	bodyBytes, _ := io.ReadAll(r.Body)
	log.Printf("[Server] CompleteActiveChallenge body: %s", string(bodyBytes))

	var ids []string
	if challengeID := challengeIDFromBody(bodyBytes); challengeID != "" {
		ids = []string{challengeID}
	}
	writeChallengeResult(w, uuid, ids)
}

func writeChallengeResult(w http.ResponseWriter, uuid string, ids []string) {
	completedIDs, updatedStates := completeChallenges(uuid, normalizeChallengeIDs(ids))
	out, _ := json.Marshal(structs.CompleteChallengeResponse{
		CompletedChallengeIds:  completedIDs,
		UpdatedChallengeStates: updatedStates,
	})
	writeJSON(w, out)
}

// Catalog ids are lowercase; the game's ZGuid may be formatted either way.
func normalizeChallengeID(id string) string {
	return strings.ToLower(strings.TrimSpace(id))
}

// The offline queue can repeat an id; dedupe so it isn't rewarded twice.
func normalizeChallengeIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		id = normalizeChallengeID(id)
		if id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func challengeIDFromBody(body []byte) string {
	var req structs.CompleteChallengeRequest
	if json.Unmarshal(body, &req) == nil {
		if req.ChallengeId != "" {
			return req.ChallengeId
		}
		if req.Id != "" {
			return req.Id
		}
	}

	var generic map[string]interface{}
	if json.Unmarshal(body, &generic) == nil {
		for k, v := range generic {
			if strings.Contains(strings.ToLower(k), "id") && k != "profileId" && k != "ProfileId" {
				if strVal, ok := v.(string); ok {
					return strVal
				}
			}
		}
	}
	return ""
}

func completeChallenges(uuid string, ids []string) ([]string, []structs.ChallengeState) {
	completedIDs := []string{}
	updatedStates := []structs.ChallengeState{}
	if len(ids) == 0 {
		return completedIDs, updatedStates
	}

	rewarded := db.GetRewardedChallenges(uuid)

	// Stored states, not PlayerChallenges: in unlock-all mode that reports
	// everything complete, and saving it would make it permanent.
	playerChallenges := db.StoredPlayerChallenges(uuid)

	totalXp, totalIntel := 0, 0
	playerModified := false

	for _, id := range ids {
		if id == "" || rewarded[id] {
			continue // unknown or already rewarded
		}
		def, ok := challengeByID(id, playerChallenges)
		if !ok {
			continue
		}

		// Update the player's own challenge entry when present.
		for i := range playerChallenges {
			if playerChallenges[i].State.Id == id {
				playerChallenges[i].State.CompletionState = 2
				playerChallenges[i].State.ProgressCurrent = playerChallenges[i].State.ProgressMax
				playerChallenges[i].KntState.NewlyCompleted = true
				updatedStates = append(updatedStates, playerChallenges[i].State)
				playerModified = true
				break
			}
		}

		totalXp += def.KntDefinition.Rewards.Xp
		totalIntel += def.KntDefinition.Rewards.Intel
		completedIDs = append(completedIDs, id)

		for _, u := range def.KntDefinition.Rewards.Unlockables {
			if unlockID, ok := u.(string); ok {
				itemType := unlockableType(unlockID)
				grantUnlockable(uuid, unlockID, itemType, 0)
				markUnlockableOwned(uuid, unlockID)
			}
		}
	}

	// Complete challenges from parent
	if len(completedIDs) > 0 {
		parentIDs, parentStates := recalcParentProgress(playerChallenges)
		for _, ps := range parentStates {
			updatedStates = append(updatedStates, ps)
		}
		playerModified = playerModified || len(parentIDs) > 0

		for _, pid := range parentIDs {
			if rewarded[pid] {
				continue
			}
			// Find the parent challenge and grant its rewards.
			for _, pc := range playerChallenges {
				if pc.State.Id == pid && pc.State.CompletionState == 2 {
					totalXp += pc.KntDefinition.Rewards.Xp
					totalIntel += pc.KntDefinition.Rewards.Intel
					completedIDs = append(completedIDs, pid)

					for _, u := range pc.KntDefinition.Rewards.Unlockables {
						if unlockID, ok := u.(string); ok {
							itemType := unlockableType(unlockID)
							grantUnlockable(uuid, unlockID, itemType, 0)
							markUnlockableOwned(uuid, unlockID)
						}
					}
					log.Printf("[Server] Auto-completed parent challenge %s (%s) for %s",
						pc.Definition.Name, pc.State.Id, uuid)
					break
				}
			}
		}
	}

	if playerModified {
		db.SaveChallengeStates(uuid, playerChallenges)
	}
	if len(completedIDs) > 0 {
		db.MarkChallengesRewarded(uuid, completedIDs)
		if totalXp > 0 || totalIntel > 0 {
			db.ApplySessionRewards(uuid, totalXp, totalIntel, "")
			// Already applied; also credited to the running session so StopSession
			// can show it in TotalRewards and between Old and New.
			db.AddSessionChallengeRewards(uuid, totalXp, totalIntel, len(completedIDs))
			log.Printf("[Server] Granted challenge rewards to %s: +%d XP, +%d Intel", uuid, totalXp, totalIntel)
		}
		log.Printf("[Server] Completed %d challenge(s) for %s", len(completedIDs), uuid)
	}
	return completedIDs, updatedStates
}

func recalcParentProgress(challenges []structs.Challenge) (autoCompletedIDs []string, updatedStates []structs.ChallengeState) {
	isTier := func(c *structs.Challenge) bool {
		return strings.Contains(strings.ToUpper(c.Definition.Name), "COMPLETETIER")
	}
	grantsUnlockable := func(c *structs.Challenge) bool {
		return len(c.KntDefinition.Rewards.Unlockables) > 0
	}

	links := challengeLinks()

	changed := map[string]bool{}
	for {
		progressed := false

		completed := make(map[string]bool, len(challenges))
		for j := range challenges {
			if challenges[j].State.CompletionState == 2 {
				completed[challenges[j].State.Id] = true
			}
		}

		for i := range challenges {
			pc := &challenges[i]
			if pc.State.ProgressMax <= 1 || pc.State.CompletionState == 2 {
				continue
			}

			if children, ok := links[pc.State.Id]; ok {
				var done float64
				for _, cid := range children {
					if completed[cid] {
						done++
					}
				}
				target := float64(len(children))
				if target > pc.State.ProgressMax {
					target = pc.State.ProgressMax
				}
				if done > pc.State.ProgressMax {
					done = pc.State.ProgressMax
				}
				if done != pc.State.ProgressCurrent {
					pc.State.ProgressCurrent = done
					changed[pc.State.Id] = true
					progressed = true
					if done >= target {
						pc.State.CompletionState = 2
						pc.State.ProgressCurrent = pc.State.ProgressMax
						pc.KntState.NewlyCompleted = true
					}
				}
				continue
			}

			if len(pc.KntDefinition.Tags) == 0 {
				continue
			}
			primaryTag := pc.KntDefinition.Tags[0]

			escalation := false
			for j := range challenges {
				s := &challenges[j]
				if len(s.KntDefinition.Tags) > 0 && s.KntDefinition.Tags[0] == primaryTag && isTier(s) {
					escalation = true
					break
				}
			}

			if !escalation && !grantsUnlockable(pc) {
				continue
			}

			var done float64
			for j := range challenges {
				s := &challenges[j]
				if s.State.Id == pc.State.Id || s.State.CompletionState != 2 {
					continue
				}
				if len(s.KntDefinition.Tags) == 0 || s.KntDefinition.Tags[0] != primaryTag {
					continue
				}
				if escalation && !isTier(s) {
					continue
				}
				done++
			}
			if done > pc.State.ProgressMax {
				done = pc.State.ProgressMax
			}
			if done == pc.State.ProgressCurrent {
				continue
			}
			pc.State.ProgressCurrent = done
			changed[pc.State.Id] = true
			progressed = true
			if done >= pc.State.ProgressMax {
				pc.State.CompletionState = 2
				pc.State.ProgressCurrent = pc.State.ProgressMax
				pc.KntState.NewlyCompleted = true
			}
		}
		if !progressed {
			break
		}
	}

	for i := range challenges {
		pc := &challenges[i]
		if !changed[pc.State.Id] {
			continue
		}
		updatedStates = append(updatedStates, pc.State)
		if pc.State.CompletionState == 2 {
			autoCompletedIDs = append(autoCompletedIDs, pc.State.Id)
		}
	}
	return autoCompletedIDs, updatedStates
}

func challengeByID(id string, player []structs.Challenge) (structs.Challenge, bool) {
	for _, c := range player {
		if c.State.Id == id || c.Definition.Id == id {
			return c, true
		}
	}
	return db.ChallengeByID(id)
}
