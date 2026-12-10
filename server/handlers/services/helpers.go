package services

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"

	"server/db"
)

func readDataFile(name string) ([]byte, error) {
	return db.DataFile(name)
}

func writeJSON(w http.ResponseWriter, body []byte) {
	if string(body) == "null" {
		body = []byte(`[]`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(body)
}

func getUserUUID(r *http.Request) string {
	authHeader := r.Header.Get("Authorization")
	if !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		return ""
	}
	token := strings.TrimSpace(authHeader[7:])
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(payloadBytes, &payload); err == nil {
		if sub, ok := payload["sub"].(string); ok {
			return sub
		}
	}
	return ""
}
