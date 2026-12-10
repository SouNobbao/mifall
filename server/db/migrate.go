package db

import (
	"database/sql"
	"encoding/json"
	"log"

	"server/structs"
)

// flagged via schema_version.
func migrateLegacyBlobs() error {
	if !legacyColumnsExist() {
		return nil
	}

	rows, err := DB.Query(`
		SELECT uuid,
		       COALESCE(player_progression, ''),
		       COALESCE(wallet, ''),
		       COALESCE(inventory, ''),
		       COALESCE(unlockables, ''),
		       COALESCE(challenges, ''),
		       COALESCE(mission_progressions, ''),
		       COALESCE(mission_scores, ''),
		       COALESCE(completed_challenges, '')
		FROM Users
		WHERE schema_version IS NULL OR schema_version = 0
	`)
	if err != nil {
		return err
	}
	defer rows.Close()

	type legacyUser struct {
		uuid                                                                              string
		progression, wallet, inventory, unlockables, challenges, missions, scores, reward string
	}
	var users []legacyUser
	for rows.Next() {
		var u legacyUser
		if rows.Scan(&u.uuid, &u.progression, &u.wallet, &u.inventory, &u.unlockables,
			&u.challenges, &u.missions, &u.scores, &u.reward) == nil {
			users = append(users, u)
		}
	}
	rows.Close()

	if len(users) == 0 {
		return nil // Already migrated — nothing to do.
	}

	log.Printf("[Server DB] Starting migration. %d user(s) to migrate.", len(users))

	// Back up the untouched Users table (blobs included) before changing anything,
	// so the original data survives even if the legacy columns are dropped later.
	backupUsersTable()

	migrated, failed := 0, 0
	for _, u := range users {
		log.Printf("[Server DB] Migrating user %s ...", u.uuid)
		if err := migrateUser(u.uuid, u.progression, u.wallet, u.inventory, u.unlockables,
			u.challenges, u.missions, u.scores, u.reward); err != nil {
			failed++
			log.Printf("[Server DB] FAILED to migrate user %s: %v "+
				"(original data preserved: schema_version stays 0, Users_bak retained)", u.uuid, err)
			continue
		}
		migrated++
		log.Printf("[Server DB] Migrated user %s", u.uuid)
	}
	log.Printf("[Server DB] Migration finished: %d migrated, %d failed.", migrated, failed)
	return nil
}

// backupUsersTable copies the current Users table to Users_bak (once). A prior
// backup is never overwritten so the earliest pre-migration snapshot is kept.
func backupUsersTable() {
	var exists int
	DB.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='Users_bak'").Scan(&exists)
	if exists > 0 {
		log.Printf("[Server DB] Backup table Users_bak already exists — leaving it untouched.")
		return
	}
	if _, err := DB.Exec("CREATE TABLE Users_bak AS SELECT * FROM Users"); err != nil {
		log.Printf("[Server DB] WARNING: failed to back up Users table to Users_bak: %v", err)
		return
	}
	log.Printf("[Server DB] Backed up original Users table to Users_bak.")
}

func legacyColumnsExist() bool {
	rows, err := DB.Query("PRAGMA table_info(Users)")
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var (
			cid       int
			name      string
			ctype     string
			notnull   int
			dfltValue sql.NullString
			pk        int
		)
		if rows.Scan(&cid, &name, &ctype, &notnull, &dfltValue, &pk) == nil && name == "inventory" {
			return true
		}
	}
	return false
}

func migrateUser(uuid, progression, wallet, inventory, unlockables, challenges, missions, scores, reward string) error {
	tx, err := DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// --- Progression (xp / level) ---
	xp, level := 0, 1
	if progression != "" {
		var pp structs.PlayerProgressionResponse
		if json.Unmarshal([]byte(progression), &pp) == nil {
			xp = pp.PlayerProgression.Xp
			if pp.PlayerProgression.Level > 0 {
				level = pp.PlayerProgression.Level
			}
		}
	}

	// --- Inventory items + Intel ---
	intel := 1000
	intelSet := false
	if inventory != "" {
		var inv structs.InventoryResponse
		if json.Unmarshal([]byte(inventory), &inv) == nil {
			for _, it := range inv.UnlockableItems {
				isNew := 0
				if it.IsNew {
					isNew = 1
				}
				tx.Exec("INSERT INTO user_inventory_items (uuid, item_id, amount, type, is_new) VALUES (?, ?, ?, ?, ?)",
					uuid, it.Id, it.Amount, it.Type, isNew)
			}
			intel = inv.Wallet.Currency.Intel
			intelSet = true
			log.Printf("[Server DB]   migrating %d inventory item(s)", len(inv.UnlockableItems))
		}
	}
	if !intelSet && wallet != "" {
		var w struct{ Intel int }
		if json.Unmarshal([]byte(wallet), &w) == nil {
			intel = w.Intel
		}
	}

	log.Printf("[Server DB]   migrating progression (xp=%d level=%d intel=%d)", xp, level, intel)
	tx.Exec("UPDATE Users SET xp = ?, level = ?, intel = ?, schema_version = 1 WHERE uuid = ?",
		xp, level, intel, uuid)

	// --- Unlockables (store only non-default states) ---
	if unlockables != "" {
		defaults := unlockableDefaultStates()
		var list []structs.Unlockable
		if json.Unmarshal([]byte(unlockables), &list) == nil {
			count := 0
			for _, u := range list {
				id := u.UnlockableState.Id
				if def, ok := defaults[id]; ok && def == u.UnlockableState.State {
					continue
				}
				tx.Exec("INSERT OR REPLACE INTO user_unlockables (uuid, unlockable_id, state) VALUES (?, ?, ?)",
					uuid, id, u.UnlockableState.State)
				count++
			}
			log.Printf("[Server DB]   migrating %d unlockable state(s) (of %d in catalog)", count, len(list))
		}
	}

	// --- Challenges (store only non-default states) ---
	if challenges != "" {
		defaults := challengeDefaultStates()
		var list []structs.Challenge
		if json.Unmarshal([]byte(challenges), &list) == nil {
			count := 0
			for _, c := range list {
				def, ok := defaults[c.State.Id]
				if ok &&
					c.State.CompletionState == def.CompletionState &&
					c.State.ProgressCurrent == def.ProgressCurrent &&
					c.State.ProgressMax == def.ProgressMax &&
					!c.KntState.NewlyCompleted {
					continue
				}
				newly := 0
				if c.KntState.NewlyCompleted {
					newly = 1
				}
				tx.Exec(`INSERT OR REPLACE INTO user_challenges
					(uuid, challenge_id, completion_state, progress_current, progress_max, newly_completed)
					VALUES (?, ?, ?, ?, ?, ?)`,
					uuid, c.State.Id, c.State.CompletionState, c.State.ProgressCurrent, c.State.ProgressMax, newly)
				count++
			}
			log.Printf("[Server DB]   migrating %d challenge state(s) (of %d in catalog)", count, len(list))
		}
	}

	// --- Mission progressions ---
	if missions != "" {
		var list []structs.MissionProgression
		if json.Unmarshal([]byte(missions), &list) == nil {
			log.Printf("[Server DB]   migrating %d mission progression(s)", len(list))
			for _, mp := range list {
				completed := 0
				completionTime := ""
				if mp.Common != nil {
					if mp.Common.Completed {
						completed = 1
					}
					completionTime = mp.Common.CompletionTime
				}
				next := ""
				if mp.Group != nil {
					next = mp.Group.NextMissionId
				}
				progID := mp.Id
				if progID == "" {
					progID = mp.MissionId
				}
				tx.Exec(`INSERT OR REPLACE INTO user_mission_progressions
					(uuid, mission_id, progression_id, completed, completion_time, next_mission_id)
					VALUES (?, ?, ?, ?, ?, ?)`,
					uuid, mp.MissionId, progID, completed, completionTime, next)
			}
		}
	}

	// --- Mission scores (map[missionID][]MissionScore, with legacy single-object fallback) ---
	if scores != "" {
		parsed := map[string][]MissionScore{}
		if json.Unmarshal([]byte(scores), &parsed) != nil {
			legacy := map[string]MissionScore{}
			if json.Unmarshal([]byte(scores), &legacy) == nil {
				for k, v := range legacy {
					parsed[k] = []MissionScore{v}
				}
			}
		}
		scoreCount := 0
		for missionID, msList := range parsed {
			for _, ms := range msList {
				tx.Exec("INSERT INTO user_mission_scores (uuid, mission_id, score, time, precision, flair) VALUES (?, ?, ?, ?, ?, ?)",
					uuid, missionID, ms.Score, ms.Details.Time, ms.Details.Precision, ms.Details.Flair)
				scoreCount++
			}
		}
		log.Printf("[Server DB]   migrating %d mission score(s) across %d mission(s)", scoreCount, len(parsed))
	}

	if reward != "" {
		var ids []string
		if json.Unmarshal([]byte(reward), &ids) == nil {
			log.Printf("[Server DB]   migrating %d rewarded challenge(s)", len(ids))
			for _, id := range ids {
				tx.Exec("INSERT OR IGNORE INTO user_rewarded_challenges (uuid, challenge_id) VALUES (?, ?)", uuid, id)
			}
		}
	}

	return tx.Commit()
}

func unlockableDefaultStates() map[string]int {
	defaults := map[string]int{}
	for _, u := range UnlockableCatalog() {
		defaults[u.UnlockableState.Id] = u.UnlockableState.State
	}
	return defaults
}

func challengeDefaultStates() map[string]structs.ChallengeState {
	defaults := map[string]structs.ChallengeState{}
	for _, c := range ChallengeCatalog() {
		defaults[c.State.Id] = c.State
	}
	return defaults
}
