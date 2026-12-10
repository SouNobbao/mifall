package handlers

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"

	"server/db"
	"server/structs"
)

func HandleToken(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] OAuth Token: %s", r.URL.Path)

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		log.Printf("[Server] Error reading body: %v", err)
		http.Error(w, "Failed to read body", http.StatusBadRequest)
		return
	}

	values, err := url.ParseQuery(string(bodyBytes))
	if err != nil {
		log.Printf("[Server] Error parsing query: %v", err)
		http.Error(w, "Failed to parse body", http.StatusBadRequest)
		return
	}

	steamID := values.Get("steam_userid")
	if steamID == "" {
		log.Printf("[Server] Missing steam_userid in body: %s", string(bodyBytes))
		http.Error(w, "Missing steam_userid", http.StatusBadRequest)
		return
	}

	log.Printf("[Server] OAuth Token generated for SteamID: %s", steamID)

	now := time.Now().Unix()
	exp := now + 7200

	userUUID := db.GetOrCreateUser(steamID)

	payload := map[string]interface{}{
		"iat":         now,
		"nbf":         now,
		"exp":         exp,
		"iss":         "https://kauth.ioi-cloud.com",
		"aud":         "steam-prod_1",
		"client_id":   userUUID,
		"sub":         userUUID,
		"roles":       "user",
		"unique_name": userUUID,
		"auth:method": "external_steam",
		"platform":    "steam",
		"userid":      steamID,
	}

	payloadBytes, _ := json.Marshal(payload)
	payloadB64 := base64.RawURLEncoding.EncodeToString(payloadBytes)

	headerB64 := "eyJhbGciOiJSUzI1NiIsImtpZCI6IjQzNDY3M0NFRTE1RUM0OTA1NEYyRDA2RUEzOTExMjExRkY3Q0M4RTgiLCJ0eXAiOiJhdCtqd3QiLCJ4NXQiOiJRMFp6enVGZXhKQlU4dEJ1bzVFU0VmOTh5T2cifQ"
	signatureB64 := "nsJp-PAB7irEqvbmHSh83NEJfIO1H55xcqezQCi38XP_NYDkJudo-h_vaIVJg8z-6wXevoD5ip9KbH8g3mhSAA_QBwAHMjilwHAMUdsxZDzTh9MjDy-1MZ6jmQx9dHiv2nprM-25B-f148D4fpGQm1XNRYhdc6hjuxLoonGiqvYhCD40YE_J7i1WfOi_UVa1TamLIcMF7kD1Y0olmjcvyBshAQKMV2j9yW2ue8sUkVDlUumId27PWCE2EJl6CTwpK5E78lehrHroLEZqZ_fd-3__7LlknEYwQAM94hDlCnpV5OVgMpE0wiv-uZN9p-4tlIqXQ09aBB5tq-3g6eYUgA"

	jwtToken := fmt.Sprintf("%s.%s.%s", headerB64, payloadB64, signatureB64)

	response := structs.TokenResponse{
		AccessToken:  jwtToken,
		ExpiresIn:    7200,
		TokenType:    "bearer",
		RefreshToken: "334229d7-a60c-4b8e-8100-ed7f83a3ca36",
		Scope:        "ioi:games offline_access",
	}

	respBytes, _ := json.Marshal(response)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(respBytes)
}
