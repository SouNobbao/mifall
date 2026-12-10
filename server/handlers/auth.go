package handlers

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"server/structs"
)

func HandleInit(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Auth Init: %s", r.URL.Path)

	authHeader := r.Header.Get("Authorization")
	if !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		log.Printf("[Server] Missing or invalid Authorization header: %s", authHeader)
		http.Error(w, "Missing or invalid Authorization header", http.StatusUnauthorized)
		return
	}

	token := strings.TrimSpace(authHeader[7:])
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		log.Printf("[Server] Malformed JWT token, parts: %d", len(parts))
		http.Error(w, "Malformed JWT token", http.StatusUnauthorized)
		return
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		log.Printf("[Server] Failed to decode JWT payload: %v", err)
		http.Error(w, "Failed to decode JWT payload", http.StatusUnauthorized)
		return
	}

	var payload map[string]interface{}
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		log.Printf("[Server] Failed to parse JWT payload: %v", err)
		http.Error(w, "Failed to parse JWT payload", http.StatusUnauthorized)
		return
	}

	profileID, ok := payload["sub"].(string)
	if !ok || profileID == "" {
		log.Printf("[Server] Missing sub (profileid) in JWT")
		http.Error(w, "Missing sub (profileid) in JWT", http.StatusUnauthorized)
		return
	}

	userID, ok := payload["userid"].(string)
	if !ok || userID == "" {
		log.Printf("[Server] Missing userid in JWT")
		http.Error(w, "Missing userid in JWT", http.StatusUnauthorized)
		return
	}

	expFloat, ok := payload["exp"].(float64)
	if !ok {
		log.Printf("[Server] Missing exp in JWT")
		http.Error(w, "Missing exp in JWT", http.StatusUnauthorized)
		return
	}
	exp := int64(expFloat)

	iatFloat, ok := payload["iat"].(float64)
	if !ok {
		log.Printf("[Server] Missing iat in JWT")
		http.Error(w, "Missing iat in JWT", http.StatusUnauthorized)
		return
	}
	iat := int64(iatFloat)

	response := structs.InitResponse{
		Token: fmt.Sprintf("%d-%d-steam-%s", exp, iat, userID),
		Blobconfig: structs.InitResponseBlobconfigStruct{
			Bloburl:         "https://iokntprod01storage.blob.core.windows.net/resources-1-1/",
			Blobsig:         "?sv=2025-01-05&se=2026-06-16T16%3A10%3A44Z&sr=c&sp=r&sig=VphS%2FNpg%2ByCOeItSq8dEvmfbqsnxvGaukAn0Z7IzYRk%3D",
			Blobsigduration: 7200000.0,
		},
		Profileid:     profileID,
		Serverversion: "1.0.0",
		Servertimeutc: time.Now().UTC().Format(time.RFC3339Nano),
		Profileinit: structs.InitResponseProfileinitStruct{
			Ias:     2,
			Email:   "sou@nobb.ao",
			Baseurl: "https://account.ioi.dk",
		},
	}

	respBytes, _ := json.Marshal(response)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(respBytes)
}
