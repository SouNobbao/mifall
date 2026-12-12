package services

import (
	"encoding/json"
	"io"
	"log"
	"net/http"

	"server/db"
	"server/structs"
)

func HandleInventory(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	uuid := getUserUUID(r)
	if uuid == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	out, _ := json.Marshal(db.GetInventoryResponse(uuid))
	writeJSON(w, out)
}

func HandleUnlockables(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	uuid := getUserUUID(r)
	if uuid == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	list := db.PlayerUnlockables(uuid)
	snap, _ := db.GetProgressionSnapshot(uuid)
	intel := db.GetIntel(uuid)
	level := snap.Level

	for i := range list {
		if db.UnlockAll {
			list[i].RequiredLevel = 0
			list[i].PriceValue = 0
		}
		list[i].LevelOk = level >= list[i].RequiredLevel
		list[i].PriceOk = intel >= list[i].PriceValue
		list[i].CanBuy = list[i].UnlockableState.State == 0 && list[i].LevelOk && list[i].PriceOk
	}

	out, err := json.Marshal(list)
	if err != nil {
		out = []byte(`[]`)
	}
	writeJSON(w, out)
}

func HandleAcquireUnlockable(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	uuid := getUserUUID(r)
	if uuid == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	bodyBytes, _ := io.ReadAll(r.Body)
	log.Printf("[Server] AcquireUnlockable body: %s", string(bodyBytes))

	var req structs.AcquireUnlockableRequest
	if json.Unmarshal(bodyBytes, &req) == nil {
		itemID := req.UnlockableId
		if itemID == "" {
			itemID = req.Id
		}

		if itemID != "" {
			itemType := unlockableType(itemID)
			if grantUnlockable(uuid, itemID, itemType, int(req.PriceAmount)) {
				markUnlockableOwned(uuid, itemID)
				grantLinkedUnlocks(uuid, itemID)
			}
			writeJSON(w, []byte(`{}`))
			return
		}
	}

	writeJSON(w, []byte(`{}`))
}

func unlockableType(itemID string) string {
	for _, u := range db.UnlockableCatalog() {
		if u.UnlockableState.Id == itemID {
			return u.Type
		}
	}
	return "Weapon"
}

func grantUnlockable(uuid, itemID, itemType string, cost int) bool {
	if cost > 0 {
		intel := db.GetIntel(uuid)
		if intel < cost {
			log.Printf("[Server] Blocked purchase of %s: insufficient Intel (has %d, needs %d)", itemID, intel, cost)
			return false
		}
		db.SetIntel(uuid, intel-cost)
		log.Printf("[Server] Deducted %d Intel for %s, new balance: %d", cost, itemID, intel-cost)
	}

	db.AddInventoryItem(uuid, structs.InventoryItem{
		Id:     itemID,
		Amount: 1,
		IsNew:  true,
		Type:   itemType,
	})
	log.Printf("[Server] Added %s to inventory for %s with type %s", itemID, uuid, itemType)
	return true
}

// markUnlockableOwned flips the matching unlockable's State to 1 (owned).
// Some store entries only point at the real item through Unlocks (the store's
// Forest Operative unlocks the outfit), so buying one must grant those too.
func grantLinkedUnlocks(uuid, itemID string) {
	owned := map[string]bool{}
	for _, it := range db.GetInventoryResponse(uuid).UnlockableItems {
		owned[it.Id] = true
	}
	for _, u := range db.UnlockableCatalog() {
		if u.UnlockableState.Id != itemID {
			continue
		}
		for _, v := range u.Unlocks {
			if id, ok := v.(string); ok && !owned[id] {
				grantUnlockable(uuid, id, unlockableType(id), 0)
				markUnlockableOwned(uuid, id)
			}
		}
	}
}

func markUnlockableOwned(uuid, itemID string) {
	db.SetUnlockableState(uuid, itemID, 1)
	log.Printf("[Server] Marked %s as State:1 in unlockables for %s", itemID, uuid)
}
