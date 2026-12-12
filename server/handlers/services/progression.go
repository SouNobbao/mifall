package services

import (
	"encoding/json"
	"log"
	"net/http"

	"server/db"
	"server/structs"
)

func HandleBlobOfflineCacheDatabaseDiff(w http.ResponseWriter, r *http.Request) {
	// Probed against the live backend (2026-11-15, appticket_server probe):
	// every product version the game sends gets 404 + "Unknown product version
	// <sent>" — the diff service is a dead end on live, and the game carries on
	// with plain per-blob downloads. Mirror that exactly, echoing the version.
	var req struct {
		ProductVersion string `json:"productVersion"`
	}
	version := ""
	if err := json.NewDecoder(r.Body).Decode(&req); err == nil {
		version = req.ProductVersion
	}
	log.Printf("[Server] Services: %s (productVersion %q)", r.URL.Path, version)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusNotFound)
	w.Write([]byte(`"Unknown product version ` + version + `"`))
}

func HandleGetIoiAccountLinkStatus(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	// need to get current session from auth
	uuid := getUserUUID(r)
	if uuid == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	resp := structs.GetIoiAccountLinkStatusResponse{
		IsConfirmed:       true,
		LinkedEmail:       "sou@nobb.ao",
		IoiAccountId:      uuid,
		IoiAccountBaseUrl: "https://account.ioi.dk",
	}
	out, _ := json.Marshal(resp)
	writeJSON(w, out)
}

func HandleMenuContent(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	uuid := getUserUUID(r)
	if uuid == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	menu := db.MenuCatalog()
	menu.MissionProgressions = db.GetMissionProgressions(uuid)
	out, _ := json.Marshal(menu)
	writeJSON(w, out)
}

func HandleMenuContentV2(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	uuid := getUserUUID(r)
	if uuid == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	menu := db.MenuCatalogV2()
	menu.MissionProgressions = db.GetMissionProgressions(uuid)
	out, _ := json.Marshal(menu)
	writeJSON(w, out)
}

// IOI account entitlements, captured from a real account. The game holds no
// list of these (none of them appears in the executable), so there is no way to
// enumerate more; it treats them as opaque IDs.
var ioiEntitlements = []string{
	"da4729a2-3c7b-4010-8d77-ae9618c93f02",
	"028f5ad9-d906-4b3b-9c4c-25c4850ca4ef",
	"223a5e7e-904a-4d19-9e2e-e5a877d6c4db",
	"c77d1bc0-00bd-41d7-b571-f59ade8a341f",
	"7750fac3-b27f-4552-be17-3ed127f8fbe8",
	"f5316aac-6791-4e4b-b244-4b4f527f72da",
	"bffd13f4-8b5c-4ba1-8b1c-71ea68348894",
	"7e965d21-3eb0-46e7-a6a5-0e8bba6ec591",
	"836bf8cb-18ab-4db3-868e-a3e5a1d9abff",
	"3d2e5fed-158b-48bc-b7f0-2d87a56fb8fb",
	"c8af5200-cc1f-4ee8-bfc7-8488999f5dee",
	"b4862149-fb3a-4217-a1eb-9eb22b048f4a",
	"225c1593-f7ba-4298-9ae9-afad098a73ef", // also the Heritage Tailoring outfit's unlockable id
	"03e62731-9f30-4496-9263-bbb4f595bfaf",
	"efc38338-2fb5-4db0-99c2-b13f2dbb897d",
	"87e39aa1-89e7-496a-8880-436a34750472",
}

var platformEntitlements = []string{
	"3768760", "5283790",

	"4626160", // 2  STANDARD
	"3950810", // 3  GADGET_GLEAMING_EARPHONES
	"3950820", // 4  GADGET_GLEAMING_LIGHTER
	"3950830", // 5  GADGET_GLEAMING_PEN
	"3950850", // 6  GADGET_GLEAMING_PHONE
	"3950870", // 9  COSTUME_DAY_OF_THE_DEAD
	"3950880", // 10 COSTUME_DESERT_EXPLORER
	"3950910", // 11 COSTUME_SILENT_ANCHOR
	"3950900", // 12 COSTUME_GENTLEMAN_OPERATOR
	"3954250", // 13 COSTUME_OBSIDIAN_SUIT
	"3954260", // 14 COSTUME_CLASSIC_TUXEDO
	"4521800", // 15 COSTUME_FIRST_CLASS
	"4521810", // 16 COSTUME_FOREST_OPERATOR
	"4521820", // 17 COSTUME_OBSERVANT_SPY
	"4521830", // 18 COSTUME_LEISURE_BEAM
	"4521840", // 19 COSTUME_ONE_MORE
	"4601250", // 21 COSTUME_DIAMOND_IN_THE_ROUGH
	"3950930", // 23 WEAPON_AGENTS_MARK
	"3954230", // 24 WEAPON_GOLDEN_GUN

	"4626150", "3905250", "3905240", "3905300", "3905280", "3905310", "3905320",
	"3905330", "3905350", "3954200", "3954210", "4517880", "4517890", "4517900",
	"4517910", "4517920", "4601240", "3905360", "3954170",

	"3986520",
}

func HandleEntitlements(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	resp := structs.EntitlementsResponse{
		IoiEntitlements:      ioiEntitlements,
		PlatformEntitlements: platformEntitlements,
	}
	out, _ := json.Marshal(resp)
	writeJSON(w, out)
}

func HandlePlayerProgression(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	uuid := getUserUUID(r)
	if uuid == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	snap, _ := db.GetProgressionSnapshot(uuid)
	pp := structs.PlayerProgressionResponse{
		PlayerProgression: structs.PlayerProgression{Xp: snap.Xp, Level: snap.Level},
	}
	out, _ := json.Marshal(pp)
	writeJSON(w, out)
}

func HandleSetClientEntitlements(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	writeJSON(w, []byte(`""`))
}
