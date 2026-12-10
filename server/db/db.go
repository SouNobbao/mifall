package db

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"server/data"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

var DB *sql.DB

func logErr(action, uuid string, err error) {
	log.Printf("[Server DB] Error (%s) for %s: %v", action, uuid, err)
}

func DataDir() string {
	if exePath, err := os.Executable(); err == nil {
		return filepath.Join(filepath.Dir(exePath), "data")
	}
	return "data"
}

func DataFile(name string) ([]byte, error) {
	if b, err := os.ReadFile(filepath.Join(DataDir(), name)); err == nil {
		return b, nil
	}
	return data.FS.ReadFile(name)
}

func InitDB() error {
	dataDir := DataDir()
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return err
	}
	if err := initDBAt(filepath.Join(dataDir, "emu.db")); err != nil {
		return err
	}
	if !UnlockAll {
		repairLeakedChallengeStates(filepath.Join(dataDir, "emu.db.before-challenge-repair"))
	}
	EnsureBaselineInventory()
	return nil
}

func initDBAt(dbPath string) error {
	db, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return err
	}

	db.SetMaxOpenConns(1)
	DB = db

	if _, err := db.Exec(`
	CREATE TABLE IF NOT EXISTS Users (
		steam_id TEXT PRIMARY KEY,
		uuid TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		xp INTEGER NOT NULL DEFAULT 0,
		level INTEGER NOT NULL DEFAULT 1,
		intel INTEGER NOT NULL DEFAULT 1000,
		active_session_id TEXT,
		active_mission_id TEXT,
		custom_profile_data TEXT,
		schema_version INTEGER NOT NULL DEFAULT 0
	);`); err != nil {
		return err
	}

	for _, col := range []string{
		"xp INTEGER NOT NULL DEFAULT 0",
		"level INTEGER NOT NULL DEFAULT 1",
		"intel INTEGER NOT NULL DEFAULT 1000",
		"active_session_id TEXT",
		"active_mission_id TEXT",
		"custom_profile_data TEXT",
		"schema_version INTEGER NOT NULL DEFAULT 0",
		"session_start_xp INTEGER",
		"session_start_intel INTEGER",
		"session_challenge_xp INTEGER NOT NULL DEFAULT 0",
		"session_challenge_intel INTEGER NOT NULL DEFAULT 0",
		"session_challenge_count INTEGER NOT NULL DEFAULT 0",
		"last_session_result TEXT",
		"challenge_leak_repaired INTEGER NOT NULL DEFAULT 0",
	} {
		db.Exec("ALTER TABLE Users ADD COLUMN " + col)
	}

	if err := createChildTables(db); err != nil {
		return err
	}
	for _, alter := range []string{
		"ALTER TABLE user_mission_progressions ADD COLUMN best_game_time REAL",
		"ALTER TABLE user_mission_progressions ADD COLUMN checkpoint_times TEXT",
		"ALTER TABLE user_mission_scores ADD COLUMN game_time REAL NOT NULL DEFAULT 0",
	} {
		db.Exec(alter) // duplicate-column errors on existing databases are expected
	}

	if _, err := db.Exec(`
	CREATE TABLE IF NOT EXISTS IngestEvents (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		event_type_hash INTEGER,
		payload TEXT,
		context TEXT,
		timestamp TEXT,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);`); err != nil {
		return err
	}

	if err := migrateLegacyBlobs(); err != nil {
		log.Printf("[Server DB] Migration warning: %v", err)
	}

	log.Printf("[Server DB] Initialized SQLite database at %s", dbPath)
	return nil
}

// createChildTables creates the normalized per-user collection tables.
func createChildTables(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS user_inventory_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			uuid TEXT NOT NULL,
			item_id TEXT NOT NULL,
			amount INTEGER NOT NULL DEFAULT 1,
			type TEXT NOT NULL DEFAULT '',
			is_new INTEGER NOT NULL DEFAULT 0
		);`,
		`CREATE INDEX IF NOT EXISTS idx_inventory_uuid ON user_inventory_items(uuid);`,

		`CREATE TABLE IF NOT EXISTS user_unlockables (
			uuid TEXT NOT NULL,
			unlockable_id TEXT NOT NULL,
			state INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (uuid, unlockable_id)
		);`,

		`CREATE TABLE IF NOT EXISTS user_challenges (
			uuid TEXT NOT NULL,
			challenge_id TEXT NOT NULL,
			completion_state INTEGER NOT NULL DEFAULT 0,
			progress_current REAL NOT NULL DEFAULT 0,
			progress_max REAL NOT NULL DEFAULT 0,
			newly_completed INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY (uuid, challenge_id)
		);`,

		`CREATE TABLE IF NOT EXISTS user_rewarded_challenges (
			uuid TEXT NOT NULL,
			challenge_id TEXT NOT NULL,
			PRIMARY KEY (uuid, challenge_id)
		);`,

		`CREATE TABLE IF NOT EXISTS user_mission_progressions (
			uuid TEXT NOT NULL,
			mission_id TEXT NOT NULL,
			progression_id TEXT NOT NULL,
			completed INTEGER NOT NULL DEFAULT 0,
			completion_time TEXT,
			next_mission_id TEXT,
			PRIMARY KEY (uuid, mission_id)
		);`,

		`CREATE TABLE IF NOT EXISTS user_mission_scores (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			uuid TEXT NOT NULL,
			mission_id TEXT NOT NULL,
			score INTEGER NOT NULL DEFAULT 0,
			time INTEGER NOT NULL DEFAULT 0,
			precision INTEGER NOT NULL DEFAULT 0,
			flair INTEGER NOT NULL DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE INDEX IF NOT EXISTS idx_scores_uuid_mission ON user_mission_scores(uuid, mission_id);`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			return err
		}
	}
	return nil
}

func GetSteamID(uuid string) string {
	var steamID string
	err := DB.QueryRow("SELECT steam_id FROM Users WHERE uuid = ?", uuid).Scan(&steamID)
	if err != nil {
		return ""
	}
	return steamID
}

func GetOrCreateUser(steamID string) string {
	var userUUID string

	err := DB.QueryRow("SELECT uuid FROM Users WHERE steam_id = ?", steamID).Scan(&userUUID)
	if err == sql.ErrNoRows {
		userUUID = uuid.New().String()

		_, err := DB.Exec(`
			INSERT INTO Users (steam_id, uuid, xp, level, intel, schema_version)
			VALUES (?, ?, 0, 1, 1000, 1)
		`, steamID, userUUID)
		if err != nil {
			log.Printf("[Server DB] Error creating user %s: %v", steamID, err)
			return userUUID // Return the generated one anyway so login doesn't fail completely.
		}
		seedBaselineInventory(userUUID)
		log.Printf("[Server DB] Created new user profile for SteamID %s with UUID %s", steamID, userUUID)
		return userUUID
	} else if err != nil {
		log.Printf("[Server DB] Error querying user %s: %v", steamID, err)
		return uuid.New().String() // Fallback
	}

	log.Printf("[Server DB] Found existing user for SteamID %s: %s", steamID, userUUID)
	return userUUID
}

// maxIngestEvents caps how many telemetry events are retained, so the table
// stays small regardless of how much the client sends.
const maxIngestEvents = 100

// InsertIngestEvent saves a telemetry event into the database.
func InsertIngestEvent(name string, hash int64, payload, context []byte, timestamp string) error {
	_, err := DB.Exec(`
		INSERT INTO IngestEvents (name, event_type_hash, payload, context, timestamp)
		VALUES (?, ?, ?, ?, ?)
	`, name, hash, string(payload), string(context), timestamp)

	if err != nil {
		log.Printf("[Server DB] Error inserting ingest event %s: %v", name, err)
		return err
	}

	if _, err := DB.Exec(
		`DELETE FROM IngestEvents WHERE id <= (SELECT MAX(id) FROM IngestEvents) - ?`,
		maxIngestEvents,
	); err != nil {
		log.Printf("[Server DB] Error trimming ingest events: %v", err)
	}
	return nil
}

func UpdateCustomProfileData(uuid string, data []byte) error {
	_, err := DB.Exec("UPDATE Users SET custom_profile_data = ? WHERE uuid = ?", string(data), uuid)
	if err != nil {
		log.Printf("[Server DB] Error updating custom profile data for %s: %v", uuid, err)
		return err
	}
	return nil
}

func GetCustomProfileData(uuid string) ([]byte, error) {
	return getColumnData("custom_profile_data", uuid)
}

func getColumnData(column string, uuid string) ([]byte, error) {
	var data sql.NullString
	query := fmt.Sprintf("SELECT %s FROM Users WHERE uuid = ?", column)
	err := DB.QueryRow(query, uuid).Scan(&data)
	if err != nil {
		return nil, err
	}
	if data.Valid && data.String != "" {
		return []byte(data.String), nil
	}
	return nil, nil
}
