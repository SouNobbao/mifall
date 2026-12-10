package db

import (
	"database/sql"
	"encoding/json"

	"server/structs"
)

type MissionScore struct {
	Score    int                  `json:"Score"`
	Details  structs.ScoreDetails `json:"Details"`
	GameTime float64              `json:"GameTime"`
}

func SetActiveSession(uuid, sessionID, missionID string) {
	snap, _ := GetProgressionSnapshot(uuid)
	_, err := DB.Exec(
		`UPDATE Users SET active_session_id = ?, active_mission_id = ?,
			session_start_xp = ?, session_start_intel = ?,
			session_challenge_xp = 0, session_challenge_intel = 0, session_challenge_count = 0
		 WHERE uuid = ?`,
		sessionID, missionID, snap.Xp, snap.Intel, uuid,
	)
	if err != nil {
		logErr("set active session", uuid, err)
	}
}

func AddSessionChallengeRewards(uuid string, xp, intel, count int) {
	if _, err := DB.Exec(
		`UPDATE Users SET session_challenge_xp = session_challenge_xp + ?,
			session_challenge_intel = session_challenge_intel + ?,
			session_challenge_count = session_challenge_count + ?
		 WHERE uuid = ?`, xp, intel, count, uuid,
	); err != nil {
		logErr("add session challenge rewards", uuid, err)
	}
}

type SessionTotals struct {
	Start                       structs.ProgressionSnapshot
	ChallengeXp, ChallengeIntel int
	ChallengesCompleted         int
}

func EndSession(uuid string) SessionTotals {
	var t SessionTotals
	var startXp, startIntel sql.NullInt64
	if err := DB.QueryRow(
		`SELECT session_start_xp, session_start_intel, session_challenge_xp, session_challenge_intel, session_challenge_count
		 FROM Users WHERE uuid = ?`, uuid,
	).Scan(&startXp, &startIntel, &t.ChallengeXp, &t.ChallengeIntel, &t.ChallengesCompleted); err != nil {
		logErr("end session", uuid, err)
	}
	if startXp.Valid {
		t.Start = structs.ProgressionSnapshot{Xp: int(startXp.Int64), Intel: int(startIntel.Int64)}
		t.Start.Level = LevelForXp(t.Start.Xp)
	} else {
		t.Start, _ = GetProgressionSnapshot(uuid)
	}
	DB.Exec(`UPDATE Users SET session_start_xp = NULL, session_start_intel = NULL,
		session_challenge_xp = 0, session_challenge_intel = 0, session_challenge_count = 0 WHERE uuid = ?`, uuid)
	return t
}

func SaveLastSessionResult(uuid string, result structs.SessionResult) {
	b, _ := json.Marshal(result)
	if _, err := DB.Exec("UPDATE Users SET last_session_result = ? WHERE uuid = ?", string(b), uuid); err != nil {
		logErr("save last session result", uuid, err)
	}
}

func TakeLastSessionResult(uuid string) *structs.SessionResult {
	data, err := getColumnData("last_session_result", uuid)
	if err != nil || data == nil {
		return nil
	}
	DB.Exec("UPDATE Users SET last_session_result = NULL WHERE uuid = ?", uuid)
	var r structs.SessionResult
	if json.Unmarshal(data, &r) != nil {
		return nil
	}
	return &r
}

func GetActiveSession(uuid string) (sessionID, missionID string) {
	if data, err := getColumnData("active_session_id", uuid); err == nil && data != nil {
		sessionID = string(data)
	}
	if data, err := getColumnData("active_mission_id", uuid); err == nil && data != nil {
		missionID = string(data)
	}
	return sessionID, missionID
}

func GetMissionScore(uuid, missionID string) MissionScore {
	row := DB.QueryRow(
		"SELECT score, time, precision, flair, game_time FROM user_mission_scores WHERE uuid = ? AND mission_id = ? ORDER BY score DESC, id ASC LIMIT 1",
		uuid, missionID,
	)
	var ms MissionScore
	if row.Scan(&ms.Score, &ms.Details.Time, &ms.Details.Precision, &ms.Details.Flair, &ms.GameTime) != nil {
		return MissionScore{}
	}
	return ms
}

type LeaderboardRow struct {
	ProfileId string
	MissionScore
}

func MissionLeaderboard(missionID string) []LeaderboardRow {
	rows, err := DB.Query(`
		SELECT s.uuid, s.score, s.time, s.precision, s.flair, s.game_time
		FROM user_mission_scores s
		WHERE s.mission_id = ? AND s.id = (
			SELECT b.id FROM user_mission_scores b
			WHERE b.uuid = s.uuid AND b.mission_id = s.mission_id
			ORDER BY b.score DESC, b.id ASC LIMIT 1)
		ORDER BY s.score DESC, s.game_time ASC, s.id ASC`, missionID)
	if err != nil {
		logErr("mission leaderboard", missionID, err)
		return nil
	}
	defer rows.Close()
	var out []LeaderboardRow
	for rows.Next() {
		var r LeaderboardRow
		if rows.Scan(&r.ProfileId, &r.Score, &r.Details.Time, &r.Details.Precision, &r.Details.Flair, &r.GameTime) == nil {
			out = append(out, r)
		}
	}
	return out
}

func SetMissionScore(uuid, missionID string, score int, details structs.ScoreDetails, gameTime float64) {
	if _, err := DB.Exec(
		"INSERT INTO user_mission_scores (uuid, mission_id, score, time, precision, flair, game_time) VALUES (?, ?, ?, ?, ?, ?, ?)",
		uuid, missionID, score, details.Time, details.Precision, details.Flair, gameTime,
	); err != nil {
		logErr("set mission score", uuid, err)
		return
	}
	if _, err := DB.Exec(`
		DELETE FROM user_mission_scores
		WHERE uuid = ? AND mission_id = ? AND id NOT IN (
			SELECT id FROM user_mission_scores
			WHERE uuid = ? AND mission_id = ?
			ORDER BY score DESC, id ASC LIMIT 10
		)`, uuid, missionID, uuid, missionID); err != nil {
		logErr("trim mission scores", uuid, err)
	}
}

func GetRewardedChallenges(uuid string) map[string]bool {
	set := map[string]bool{}
	rows, err := DB.Query("SELECT challenge_id FROM user_rewarded_challenges WHERE uuid = ?", uuid)
	if err != nil {
		return set
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			set[id] = true
		}
	}
	return set
}

func MarkChallengesRewarded(uuid string, ids []string) {
	if len(ids) == 0 {
		return
	}
	tx, err := DB.Begin()
	if err != nil {
		logErr("mark challenges rewarded", uuid, err)
		return
	}
	for _, id := range ids {
		tx.Exec(
			"INSERT OR IGNORE INTO user_rewarded_challenges (uuid, challenge_id) VALUES (?, ?)",
			uuid, id,
		)
	}
	if err := tx.Commit(); err != nil {
		logErr("mark challenges rewarded commit", uuid, err)
	}
}
