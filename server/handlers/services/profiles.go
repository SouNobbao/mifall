package services

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"

	"server/db"
	"server/structs"
)

func HandleCustomProfileReadAll(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)

	uuid := getUserUUID(r)
	if uuid == "" {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	data, err := db.GetCustomProfileData(uuid)
	if err != nil || data == nil {
		data = []byte(`{"Data":{}}`) // empty default
	}
	writeJSON(w, data)
}

func HandleCustomProfileWrite(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)

	bodyBytes, err := io.ReadAll(r.Body)
	if err == nil {
		uuid := getUserUUID(r)
		if uuid != "" {
			db.UpdateCustomProfileData(uuid, bodyBytes)
		}
	}

	writeJSON(w, []byte(`{}`))
}

func HandleFriendsCount(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	writeJSON(w, []byte(`0`))
}

func HandleResolveProfiles(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)

	bodyBytes, _ := io.ReadAll(r.Body)
	var req structs.ResolveProfilesRequest
	json.Unmarshal(bodyBytes, &req)

	self := getUserUUID(r)
	profiles := resolveProfiles(req.ProfileIDs, self)

	out, _ := json.Marshal(profiles)
	writeJSON(w, out)
}

func profileCatalog() map[string]structs.ProfileSummary {
	catalog := map[string]structs.ProfileSummary{}
	data, err := readDataFile("profiles.json")
	if err != nil {
		return catalog
	}
	var list []structs.ProfileSummary
	if json.Unmarshal(data, &list) == nil {
		for _, p := range list {
			if p.LinkedAccounts == nil {
				p.LinkedAccounts = map[string]string{}
			}
			catalog[p.Id] = p
		}
	}
	return catalog
}

func resolveProfiles(ids []string, self string) []structs.ProfileSummary {
	catalog := profileCatalog()
	out := make([]structs.ProfileSummary, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if p, ok := catalog[id]; ok {
			out = append(out, p)
			continue
		}

		linkedAccounts := map[string]string{}
		if steamID := db.GetSteamID(id); steamID != "" {
			linkedAccounts["steam"] = steamID
		}

		out = append(out, structs.ProfileSummary{
			Id:             id,
			LinkedAccounts: linkedAccounts,
			Gamertag:       fallbackGamertag(id, self),
		})
	}
	return out
}

func fallbackGamertag(id, self string) string {
	if id == self {
		return "Agent"
	}
	short := strings.ReplaceAll(id, "-", "")
	if len(short) > 4 {
		short = short[:4]
	}
	return "Agent-" + strings.ToUpper(short)
}

func HandleResolveGamerTags(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)

	bodyBytes, _ := io.ReadAll(r.Body)
	var req structs.ResolveProfilesRequest
	json.Unmarshal(bodyBytes, &req)

	self := getUserUUID(r)
	profiles := resolveProfiles(req.ProfileIDs, self)

	resp := struct {
		Steam map[string]string `json:"steam"`
		Epic  map[string]string `json:"epic"`
		Dev   map[string]string `json:"dev"`
	}{
		Steam: make(map[string]string),
		Epic:  make(map[string]string),
		Dev:   make(map[string]string),
	}

	for _, p := range profiles {
		// Just map everything to Steam for the emulator, or check LinkedAccounts if present
		if _, ok := p.LinkedAccounts["epic"]; ok {
			resp.Epic[p.Id] = p.Gamertag
		} else if _, ok := p.LinkedAccounts["dev"]; ok {
			resp.Dev[p.Id] = ""
		} else {
			resp.Steam[p.Id] = p.Gamertag
		}
	}

	out, _ := json.Marshal(resp)
	writeJSON(w, out)
}
