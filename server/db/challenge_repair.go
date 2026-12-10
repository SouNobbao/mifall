package db

import (
	"log"
	"os"
	"time"
)

func repairLeakedChallengeStates(backupPath string) {
	rows, err := DB.Query(`
		SELECT u.uuid, COUNT(c.challenge_id) FROM Users u
		LEFT JOIN user_challenges c ON c.uuid = u.uuid AND c.completion_state = 2
			AND c.challenge_id NOT IN (SELECT challenge_id FROM user_rewarded_challenges r WHERE r.uuid = u.uuid)
		WHERE u.challenge_leak_repaired = 0
		GROUP BY u.uuid`)
	if err != nil {
		logErr("find leaked challenge states", "", err)
		return
	}
	leaked := map[string]int{}
	for rows.Next() {
		var uuid string
		var n int
		if rows.Scan(&uuid, &n) == nil {
			leaked[uuid] = n
		}
	}
	rows.Close()

	total := 0
	for _, n := range leaked {
		total += n
	}
	if total > 0 && backupPath != "" {
		path := backupPath + "-" + time.Now().Format("20060102-150405") + ".db"
		if _, err := os.Stat(path); err == nil {
			os.Remove(path)
		}
		if _, err := DB.Exec("VACUUM INTO ?", path); err != nil {
			logErr("back up database before challenge repair", "", err)
			return // don't touch progress without a backup
		}
		log.Printf("[Server DB] Backed up database to %s before repairing challenge states", path)
	}

	for uuid, n := range leaked {
		if n > 0 {
			if _, err := DB.Exec(`
				DELETE FROM user_challenges WHERE uuid = ? AND completion_state = 2
					AND challenge_id NOT IN (SELECT challenge_id FROM user_rewarded_challenges WHERE uuid = ?)`,
				uuid, uuid); err != nil {
				logErr("repair leaked challenge states", uuid, err)
				continue
			}
			log.Printf("[Server DB] Reset %d challenge(s) stored as completed by unlock-all for %s", n, uuid)
		}
		DB.Exec("UPDATE Users SET challenge_leak_repaired = 1 WHERE uuid = ?", uuid)
	}
}
