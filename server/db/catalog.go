package db

import (
	"encoding/json"
	"log"
	"sync"

	"server/structs"
)

// This file holds the read-only game-content catalogs (parsed once, cached) and
// the helpers that rebuild full per-user response structs by overlaying the
// per-user state stored in the database onto those catalogs. The response shapes
// are therefore identical to the legacy "whole catalog copied per user" blobs;
// only the mutable state is normalized.

var (
	challengeCatalogOnce  sync.Once
	challengeCatalogData  []structs.Challenge
	unlockableCatalogOnce sync.Once
	unlockableCatalogData []structs.Unlockable
	baselineInvOnce       sync.Once
	baselineInvItems      []structs.InventoryItem
	menuCatalogOnce       sync.Once
	menuCatalogData       structs.GetMenuContentResponse
	menuCatalogV2Once     sync.Once
	menuCatalogV2Data     structs.GetMenuContentV2Response
	missionIndex          map[string]structs.Mission
	hubTemplateOnce       sync.Once
	hubTemplateData       structs.GetForPlayResponse
	mosaicCatalogOnce     sync.Once
	mosaicCatalogData     []structs.Challenge
)

// UnlockAll, when true, makes every per-user read return a fully-unlocked
// profile: all challenges complete, every unlockable owned, and the whole
// unlockable catalog present in the inventory. It is set once at startup from
// the "unlockall=true" line in server.ini. Because it is applied only when the
// catalog is overlaid at response time (nothing is written to the database),
// turning it back off restores each account's real, persisted progress.
var UnlockAll bool

// ChallengeCatalog returns the cached, parsed challenge catalog. Callers must
// not mutate the returned slice or its elements.
func ChallengeCatalog() []structs.Challenge {
	challengeCatalogOnce.Do(func() {
		if b, err := DataFile("challenges.json"); err == nil {
			_ = json.Unmarshal(b, &challengeCatalogData)
		}
		// The client looks challenges up by Definition.Id but applies state
		// updates by State.Id, so all three ids must name the same challenge.
		for i := range challengeCatalogData {
			c := &challengeCatalogData[i]
			id := c.State.Id
			if id == "" {
				id = c.Definition.Id
			}
			if id == "" {
				id = c.KntDefinition.Id
			}
			c.Definition.Id, c.State.Id, c.KntDefinition.Id = id, id, id
		}
	})
	return challengeCatalogData
}

// ChallengeByID finds a challenge definition in the catalog, falling back to the
// mosaic file for challenges that only appear there.
func ChallengeByID(id string) (structs.Challenge, bool) {
	for _, c := range ChallengeCatalog() {
		if c.State.Id == id {
			return c, true
		}
	}
	mosaicCatalogOnce.Do(func() {
		if b, err := DataFile("challenge_mosaic.json"); err == nil {
			if json.Unmarshal(b, &mosaicCatalogData) != nil {
				var m structs.ChallengeMosaicResponse
				if json.Unmarshal(b, &m) == nil {
					mosaicCatalogData = m.Challenges
				}
			}
		}
	})
	for _, c := range mosaicCatalogData {
		if c.State.Id == id || c.Definition.Id == id {
			return c, true
		}
	}
	return structs.Challenge{}, false
}

func MenuCatalog() structs.GetMenuContentResponse {
	menuCatalogOnce.Do(func() {
		if b, err := DataFile("menucontent.json"); err == nil {
			if err := json.Unmarshal(b, &menuCatalogData); err != nil {
				log.Printf("[Server DB] menucontent.json does not match the mission schema: %v", err)
			}
		}
		menuCatalogData.MissionProgressions = nil
		menuCatalogData.PlayerLevels.XpThresholds = XpThresholds()
	})
	return menuCatalogData
}

func MenuCatalogV2() structs.GetMenuContentV2Response {
	menuCatalogV2Once.Do(func() {
		if b, err := DataFile("menucontent_v2.json"); err == nil {
			if err := json.Unmarshal(b, &menuCatalogV2Data); err != nil {
				log.Printf("[Server DB] menucontent_v2.json does not match the mission schema: %v", err)
			}
		}
		menuCatalogV2Data.MissionProgressions = nil
		missionIndex = make(map[string]structs.Mission, len(menuCatalogV2Data.Missions))
		for i := range menuCatalogV2Data.Missions {
			m := &menuCatalogV2Data.Missions[i]
			m.Mission.Gameplay.Entitlements = []interface{}{}
			m.PlatformEntitlements = []string{}
			m.IoiAccountEntitlements = []string{}
			missionIndex[m.Mission.Id] = m.Mission
		}
	})
	return menuCatalogV2Data
}

// MissionByID returns a mission definition from the catalog.
func MissionByID(id string) (structs.Mission, bool) {
	MenuCatalogV2()
	m, ok := missionIndex[id]
	return m, ok
}

// HubTemplate returns the cached getforplay.json, whose Static.Mission is the
// hub served when GetForPlay names no catalog mission.
func HubTemplate() structs.GetForPlayResponse {
	hubTemplateOnce.Do(func() {
		if b, err := DataFile("getforplay.json"); err == nil {
			_ = json.Unmarshal(b, &hubTemplateData)
		}
	})
	return hubTemplateData
}

// UnlockableCatalog returns the cached, parsed unlockable catalog. Callers must
// not mutate the returned slice or its elements.
func UnlockableCatalog() []structs.Unlockable {
	unlockableCatalogOnce.Do(func() {
		if b, err := DataFile("unlockables.json"); err == nil {
			_ = json.Unmarshal(b, &unlockableCatalogData)
		}
	})
	return unlockableCatalogData
}

func loadBaselineInventory() {
	baselineInvOnce.Do(func() {
		if b, err := DataFile("inventory.json"); err == nil {
			var inv structs.InventoryResponse
			if json.Unmarshal(b, &inv) == nil {
				baselineInvItems = inv.UnlockableItems
			}
		}
	})
}

type challengeStateRow struct {
	completionState int
	progressCurrent float64
	progressMax     float64
	newlyCompleted  bool
}

func challengeStateRows(uuid string) map[string]challengeStateRow {
	out := map[string]challengeStateRow{}
	rows, err := DB.Query(
		"SELECT challenge_id, completion_state, progress_current, progress_max, newly_completed\nFROM user_challenges WHERE uuid = ?",
		uuid,
	)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var st challengeStateRow
		var newly int
		if rows.Scan(&id, &st.completionState, &st.progressCurrent, &st.progressMax, &newly) == nil {
			st.newlyCompleted = newly != 0
			out[id] = st
		}
	}
	if err := rows.Err(); err != nil {
		return out
	}
	return out
}

// PlayerChallenges returns the full challenge list for a user: the catalog with
// per-user state overlaid. Safe to mutate by the caller (it is a fresh slice of
// value copies; the catalog itself is never modified).
// PlayerChallenges is what the client sees: stored progress, or everything
// complete in unlock-all mode. Never save it back; use StoredPlayerChallenges.
func PlayerChallenges(uuid string) []structs.Challenge {
	out := StoredPlayerChallenges(uuid)
	if UnlockAll {
		for i := range out {
			out[i].State.CompletionState = 2
			out[i].State.ProgressCurrent = out[i].State.ProgressMax
			out[i].KntState.NewlyCompleted = false
		}
	}
	return out
}

// StoredPlayerChallenges is the player's persisted challenge progress, without
// the unlock-all overlay. Anything that saves challenge states must start here.
func StoredPlayerChallenges(uuid string) []structs.Challenge {
	cat := ChallengeCatalog()
	out := make([]structs.Challenge, len(cat))
	copy(out, cat)

	states := challengeStateRows(uuid)
	for i := range out {
		if st, ok := states[out[i].State.Id]; ok {
			out[i].State.CompletionState = st.completionState
			out[i].State.ProgressCurrent = st.progressCurrent
			out[i].State.ProgressMax = st.progressMax
			out[i].KntState.NewlyCompleted = st.newlyCompleted
		}
	}
	return out
}

// SaveChallengeStates persists only the challenges whose state differs from the
// catalog default; defaults are removed so reconstruction stays catalog-driven.
func SaveChallengeStates(uuid string, challenges []structs.Challenge) {
	cat := ChallengeCatalog()
	defaults := make(map[string]structs.ChallengeState, len(cat))
	for _, c := range cat {
		defaults[c.State.Id] = c.State
	}

	tx, err := DB.Begin()
	if err != nil {
		logErr("save challenge states", uuid, err)
		return
	}
	for _, c := range challenges {
		def, ok := defaults[c.State.Id]
		isDefault := ok &&
			c.State.CompletionState == def.CompletionState &&
			c.State.ProgressCurrent == def.ProgressCurrent &&
			c.State.ProgressMax == def.ProgressMax &&
			!c.KntState.NewlyCompleted
		if isDefault {
			tx.Exec("DELETE FROM user_challenges WHERE uuid = ? AND challenge_id = ?", uuid, c.State.Id)
			continue
		}
		newly := 0
		if c.KntState.NewlyCompleted {
			newly = 1
		}
		tx.Exec(`
			INSERT INTO user_challenges (uuid, challenge_id, completion_state, progress_current, progress_max, newly_completed)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(uuid, challenge_id) DO UPDATE SET
				completion_state = excluded.completion_state,
				progress_current = excluded.progress_current,
				progress_max = excluded.progress_max,
				newly_completed = excluded.newly_completed
		`, uuid, c.State.Id, c.State.CompletionState, c.State.ProgressCurrent, c.State.ProgressMax, newly)
	}
	if err := tx.Commit(); err != nil {
		logErr("save challenge states commit", uuid, err)
	}
}

// ClearNewlyCompletedChallenges resets the NewlyCompleted flag so the client
// doesn't endlessly loop completion animations.
func ClearNewlyCompletedChallenges(uuid string) {
	if _, err := DB.Exec(
		"UPDATE user_challenges SET newly_completed = 0 WHERE uuid = ? AND newly_completed = 1",
		uuid,
	); err != nil {
		logErr("clear newly completed", uuid, err)
	}
}

// ---- Unlockables ----

// unlockableStateRows counts anything in the player's inventory as owned, so the
// store never sells an item they already have.
func unlockableStateRows(uuid string) map[string]int {
	out := map[string]int{}
	rows, err := DB.Query(`
		SELECT unlockable_id, state FROM user_unlockables WHERE uuid = ?
		UNION SELECT item_id, 1 FROM user_inventory_items WHERE uuid = ?
	`, uuid, uuid)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var state int
		if rows.Scan(&id, &state) == nil {
			out[id] = max(out[id], state)
		}
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		logErr("unlockable state rows", uuid, err)
		return nil
	}

	return out
}

// ownsAll reports whether every item a store copy unlocks is already owned, so
// the copy shows as claimed instead of being sold again.
func ownsAll(states map[string]int, ids []interface{}) bool {
	for _, v := range ids {
		if id, ok := v.(string); !ok || states[id] == 0 {
			return false
		}
	}
	return len(ids) > 0
}

// PlayerUnlockables returns the unlockable catalog with per-user state overlaid.
// The computed LevelOk/PriceOk/CanBuy flags are left to the handler, exactly as
// before. Safe for the caller to mutate.
func PlayerUnlockables(uuid string) []structs.Unlockable {
	cat := UnlockableCatalog()
	out := make([]structs.Unlockable, len(cat))
	copy(out, cat)

	states := unlockableStateRows(uuid)
	for i := range out {
		if state, ok := states[out[i].UnlockableState.Id]; ok {
			out[i].UnlockableState.State = state
		}
		if out[i].IntelShop && ownsAll(states, out[i].Unlocks) {
			out[i].UnlockableState.State = 1
		}
	}

	if UnlockAll {
		for i := range out {
			out[i].UnlockableState.State = 1 // owned
		}
	}
	return out
}

// SetUnlockableState records a per-user unlockable state, removing the row when
// it matches the catalog default.
func SetUnlockableState(uuid, itemID string, state int) {
	for _, u := range UnlockableCatalog() {
		if u.UnlockableState.Id == itemID {
			if u.UnlockableState.State == state {
				DB.Exec("DELETE FROM user_unlockables WHERE uuid = ? AND unlockable_id = ?", uuid, itemID)
				return
			}
			break
		}
	}
	if _, err := DB.Exec(`
		INSERT INTO user_unlockables (uuid, unlockable_id, state) VALUES (?, ?, ?)
		ON CONFLICT(uuid, unlockable_id) DO UPDATE SET state = excluded.state
	`, uuid, itemID, state); err != nil {
		logErr("set unlockable state", uuid, err)
	}
}

// ---- Inventory ----

// seedBaselineInventory inserts the default starter items for a brand-new user.
func seedBaselineInventory(uuid string) {
	loadBaselineInventory()
	tx, err := DB.Begin()
	if err != nil {
		logErr("seed inventory", uuid, err)
		return
	}
	for _, it := range baselineInvItems {
		isNew := 0
		if it.IsNew {
			isNew = 1
		}
		tx.Exec(
			"INSERT INTO user_inventory_items (uuid, item_id, amount, type, is_new) VALUES (?, ?, ?, ?, ?)",
			uuid, it.Id, it.Amount, it.Type, isNew,
		)
	}
	if err := tx.Commit(); err != nil {
		logErr("seed inventory commit", uuid, err)
	}
}

func EnsureBaselineInventory() {
	loadBaselineInventory()
	if len(baselineInvItems) == 0 {
		return
	}

	rows, err := DB.Query("SELECT uuid FROM Users")
	if err != nil {
		logErr("ensure baseline inventory: list users", "", err)
		return
	}
	var uuids []string
	for rows.Next() {
		var u string
		if rows.Scan(&u) == nil {
			uuids = append(uuids, u)
		}
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		logErr("ensure baseline inventory: list users", "", err)
		return
	}

	rows.Close()

	totalAdded, usersAffected := 0, 0
	for _, uuid := range uuids {
		have := map[string]bool{}
		ir, err := DB.Query("SELECT item_id FROM user_inventory_items WHERE uuid = ?", uuid)
		if err != nil {
			continue
		}
		for ir.Next() {
			var id string
			if ir.Scan(&id) == nil {
				have[id] = true
			}
		}

		if err := ir.Err(); err != nil {
			ir.Close()
			continue
		}

		ir.Close()

		var missing []structs.InventoryItem
		for _, it := range baselineInvItems {
			if !have[it.Id] {
				missing = append(missing, it)
			}
		}
		if len(missing) == 0 {
			continue
		}

		tx, err := DB.Begin()
		if err != nil {
			continue
		}
		for _, it := range missing {
			isNew := 0
			if it.IsNew {
				isNew = 1
			}
			tx.Exec("INSERT INTO user_inventory_items (uuid, item_id, amount, type, is_new) VALUES (?, ?, ?, ?, ?)",
				uuid, it.Id, it.Amount, it.Type, isNew)
		}
		if tx.Commit() == nil {
			totalAdded += len(missing)
			usersAffected++
		}
	}

	if totalAdded > 0 {
		log.Printf("[Server DB] Granted %d missing item(s) across %d user(s).", totalAdded, usersAffected)
	}
}

// GetInventoryResponse rebuilds the InventoryResponse from the user's inventory
// rows and Intel balance.
func GetInventoryResponse(uuid string) structs.InventoryResponse {
	resp := structs.InventoryResponse{UnlockableItems: []structs.InventoryItem{}}
	resp.Wallet.Currency.Intel = GetIntel(uuid)

	rows, err := DB.Query(
		"SELECT item_id, amount, type, is_new FROM user_inventory_items WHERE uuid = ? ORDER BY id",
		uuid,
	)
	if err != nil {
		return resp
	}
	defer rows.Close()
	for rows.Next() {
		var it structs.InventoryItem
		var isNew int
		if rows.Scan(&it.Id, &it.Amount, &it.Type, &isNew) == nil {
			it.IsNew = isNew != 0
			resp.UnlockableItems = append(resp.UnlockableItems, it)
		}
	}
	if err := rows.Err(); err != nil {
		return resp
	}

	if UnlockAll {
		// Grant every catalog unlockable the player doesn't already own an
		// inventory entry for (deduped by id so baseline items aren't doubled),
		// covering all outfits, weapons, gadgets and slots.
		seen := make(map[string]bool, len(resp.UnlockableItems))
		for _, it := range resp.UnlockableItems {
			seen[it.Id] = true
		}
		for _, u := range UnlockableCatalog() {
			id := u.UnlockableState.Id
			if id == "" || seen[id] {
				continue
			}
			resp.UnlockableItems = append(resp.UnlockableItems, structs.InventoryItem{
				Id:     id,
				Amount: 1,
				Type:   u.Type,
			})
			seen[id] = true
		}
	}
	return resp
}

// AddInventoryItem appends an item to the user's inventory (duplicates allowed,
// mirroring the legacy JSON-array append behavior).
func AddInventoryItem(uuid string, item structs.InventoryItem) {
	isNew := 0
	if item.IsNew {
		isNew = 1
	}
	if _, err := DB.Exec(
		"INSERT INTO user_inventory_items (uuid, item_id, amount, type, is_new) VALUES (?, ?, ?, ?, ?)",
		uuid, item.Id, item.Amount, item.Type, isNew,
	); err != nil {
		logErr("add inventory item", uuid, err)
	}
}

// ---- Wallet ----

func GetIntel(uuid string) int {
	var intel int
	if err := DB.QueryRow("SELECT intel FROM Users WHERE uuid = ?", uuid).Scan(&intel); err != nil {
		return 0
	}
	return intel
}

func SetIntel(uuid string, intel int) {
	if intel < 0 {
		intel = 0
	}
	if _, err := DB.Exec("UPDATE Users SET intel = ? WHERE uuid = ?", intel, uuid); err != nil {
		logErr("set intel", uuid, err)
	}
}
