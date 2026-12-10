package services

import (
	"encoding/json"
	"io"
	"log"
	"net/http"

	"server/db"
	"server/structs"
)

func HandleLeaderboards(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	writeLeaderboard(w, r)
}

// shortcut: there is no friends list (SetPlatformFriends isn't routed), so the
// friend board ranks every player on this server; filter here once friends are stored.
func HandleFriendLeaderboards(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Services: %s", r.URL.Path)
	writeLeaderboard(w, r)
}

// writeLeaderboard answers {missionId, profileId, page, pageSize} with one page
// of every player's best run on the mission.
func writeLeaderboard(w http.ResponseWriter, r *http.Request) {
	bodyBytes, _ := io.ReadAll(r.Body)
	var req structs.GetLeaderboardsRequest
	json.Unmarshal(bodyBytes, &req)
	self := getUserUUID(r)
	if self == "" {
		self = req.ProfileId
	}
	out, _ := json.Marshal(buildLeaderboard(db.MissionLeaderboard(req.MissionId), self, req.Page, req.PageSize))
	writeJSON(w, out)
}

func buildLeaderboard(rows []db.LeaderboardRow, self string, page, pageSize int) structs.GetLeaderboardsResponse {
	resp := structs.GetLeaderboardsResponse{Entries: []structs.LeaderboardEntry{}, PercentileSpread: []float64{}}
	if pageSize <= 0 {
		pageSize = 10
	}
	// shortcut: page is treated as 0-based; the client's page numbers come from
	// its menu scripts, so shift by one here if the second page repeats ranks.
	start := page * pageSize
	if start < 0 {
		start = 0
	}
	n := len(rows)
	for i, row := range rows {
		e := structs.LeaderboardEntry{
			Rank:            i + 1,
			Score:           row.Score,
			ProfileId:       row.ProfileId,
			PercentileIndex: i * 10 / n, // decile 0 (top) to 9
			ScoreDetails:    row.Details,
			GameTime:        row.GameTime,
		}
		if row.ProfileId == self {
			cp := e
			resp.CurrentPlayer = &cp
		}
		if i >= start && i < start+pageSize {
			resp.Entries = append(resp.Entries, e)
		}
	}
	// One boundary score per decile, best first.
	for k := 0; n > 0 && k < 10; k++ {
		resp.PercentileSpread = append(resp.PercentileSpread, float64(rows[k*n/10].Score))
	}
	resp.HasMore = start+pageSize < n
	return resp
}
