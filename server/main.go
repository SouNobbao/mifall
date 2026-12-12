package main

import "C"

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"

	"server/db"
	"server/handlers"
	"server/handlers/services"
)

func init() {
	log.Println("[Server] init() called automatically on DLL load, starting HTTP server...")
	go startServer()
}

func startServer() {
	initConfig()

	if err := db.InitDB(); err != nil {
		log.Fatalf("[Server] Failed to initialize database: %v", err)
	}

	mux := http.NewServeMux()

	if !isPassthroughMode {
		// Authentication & Config
		mux.HandleFunc("GET /authentication/api/configuration/Init", handlers.HandleInit)
		mux.HandleFunc("GET /config/pc-prod/{server_version...}", handlers.HandleConfig)
		mux.HandleFunc("/files/onlineconfig.json", handlers.HandleOnlineConfig)
		mux.HandleFunc("/files/privacypolicy/knt/{filename}", handlers.HandlePrivacyPolicy)
		mux.HandleFunc("POST /oauth/token", handlers.HandleToken)
		mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(""))
		})

		// Blob storage
		mux.HandleFunc("GET /resources-1-0/{blob...}", handlers.HandleBlob)
		mux.HandleFunc("GET /resources-1-1/{blob...}", handlers.HandleBlob)
		mux.HandleFunc("GET /resources-1-2/{blob...}", handlers.HandleBlob)

		// Metrics / Ingest
		mux.HandleFunc("POST /ingest", handlers.HandleIngest)

		// Services
		mux.HandleFunc("POST /services/AuthenticationService/GetBlobOfflineCacheDatabaseDiff", services.HandleBlobOfflineCacheDatabaseDiff)
		mux.HandleFunc("POST /services/CustomProfileDataService/ReadAll", services.HandleCustomProfileReadAll)
		mux.HandleFunc("POST /services/CustomProfileDataService/Write", services.HandleCustomProfileWrite)
		mux.HandleFunc("POST /services/KntAggregateService/GetMenuContent", services.HandleMenuContent)
		mux.HandleFunc("POST /services/KntAggregateService/GetMenuContentV2", services.HandleMenuContentV2)
		mux.HandleFunc("POST /services/KntInventoryService/GetInventory", services.HandleInventory)
		mux.HandleFunc("POST /services/KntInventoryService/GetUnlockables", services.HandleUnlockables)
		mux.HandleFunc("POST /services/KntInventoryService/AcquireUnlockable", services.HandleAcquireUnlockable)
		mux.HandleFunc("POST /services/KntProfileService/GetIoiAccountLinkStatus", services.HandleGetIoiAccountLinkStatus)
		mux.HandleFunc("POST /services/KntProfileService/GetEntitlements", services.HandleEntitlements)
		mux.HandleFunc("POST /services/KntProfileService/GetPlayerProgression", services.HandlePlayerProgression)
		mux.HandleFunc("POST /services/KntProfileService/SetClientEntitlements", services.HandleSetClientEntitlements)
		mux.HandleFunc("POST /services/KntProgressionService/GetChallenges", services.HandleChallenges)
		mux.HandleFunc("POST /services/KntProgressionService/GetChallengeMosaic", services.HandleChallengeMosaic)
		mux.HandleFunc("POST /services/KntLeaderboardService/GetLeaderboards", services.HandleLeaderboards)
		mux.HandleFunc("POST /services/KntLeaderboardService/GetFriendLeaderboards", services.HandleFriendLeaderboards)
		mux.HandleFunc("POST /services/KntSessionService/GetForPlay", services.HandleGetForPlay)
		mux.HandleFunc("POST /services/KntSessionService/StopSession", services.HandleStopSession)
		mux.HandleFunc("POST /services/KntSessionService/CompleteActiveChallenge", services.HandleCompleteActiveChallenge)
		mux.HandleFunc("POST /services/KntSessionService/CompleteCachedChallenges", services.HandleCompleteCachedChallenges)
		mux.HandleFunc("POST /services/SharedProfileService/GetFriendsCount", services.HandleFriendsCount)
		mux.HandleFunc("POST /services/SharedProfileService/ResolveProfiles", services.HandleResolveProfiles)
		mux.HandleFunc("POST /services/SharedProfileService/ResolveGamerTags", services.HandleResolveGamerTags)
	}

	// Fallback/Catch-all
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		handlers.HandleProxyFallback(w, r)
	})

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("Failed to bind port: %v", err)
	}

	port := listener.Addr().(*net.TCPAddr).Port
	log.Printf("[Server] Server listening on port %d", port)

	exePath, err := os.Executable()
	portFile := "port.txt"
	if err == nil {
		portFile = filepath.Join(filepath.Dir(exePath), "port.txt")
	}

	if err := os.WriteFile(portFile, []byte(fmt.Sprintf("%d", port)), 0644); err != nil {
		log.Printf("[Server] Warning: failed to write port.txt: %v", err)
	}

	loggingMux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqBody := []byte{}
		if r.Body != nil {
			reqBody, _ = io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewBuffer(reqBody))
		}

		query := ""
		if r.URL.RawQuery != "" {
			query = "?" + r.URL.RawQuery
		}

		if isConsoleMode {
			log.Printf("\n[%s] %s%s\n%s", r.Method, r.URL.Path, query, string(reqBody))
		}

		rec := &responseRecorder{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
			body:           &bytes.Buffer{},
		}

		mux.ServeHTTP(rec, r)

		if isConsoleMode {
			log.Printf("[HTTP %d] Server response to %s%s", rec.statusCode, r.URL.Path, query)
		}

		if isRecordMode {
			resHeader := rec.Header().Clone()
			go saveRecording(r, reqBody, rec.statusCode, resHeader, rec.body.Bytes())
		}
	})

	go func() {
		if err := http.Serve(listener, loggingMux); err != nil {
			log.Fatalf("Server failed: %v", err)
		}
	}()
}

func main() {
	log.Println("[Server] main() called. Blocking to keep server alive...")
	select {}
}

type responseRecorder struct {
	http.ResponseWriter
	statusCode int
	body       *bytes.Buffer
}

func (rw *responseRecorder) WriteHeader(code int) {
	rw.statusCode = code
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *responseRecorder) Write(b []byte) (int, error) {
	rw.body.Write(b)
	return rw.ResponseWriter.Write(b)
}
