package handlers

import (
	"crypto/md5"
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"time"

	"server/data"
)

func HandleOnlineConfig(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Files OnlineConfig: %s", r.URL.Path)
	serveEmbeddedFile(w, r, "onlineconfig.json")
}

func HandlePrivacyPolicy(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Files PrivacyPolicy: %s", r.URL.Path)
	serveEmbeddedFile(w, r, "privacypolicy.json")
}

func serveEmbeddedFile(w http.ResponseWriter, r *http.Request, filename string) {
	bytes, err := data.FS.ReadFile(filename)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	hash := md5.Sum(bytes)
	md5Base64 := base64.StdEncoding.EncodeToString(hash[:])

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(bytes)))
	w.Header().Set("Content-MD5", md5Base64)
	w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
	w.Header().Set("ETag", "0x8DEBD84329AA844")
	w.Header().Set("Server", "Windows-Azure-Blob/1.0 Microsoft-HTTPAPI/2.0")
	w.Header().Set("x-ms-blob-type", "BlockBlob")
	w.Header().Set("x-ms-lease-status", "unlocked")
	w.Header().Set("x-ms-meta-Version", "20260529")
	w.Header().Set("x-ms-request-id", "e4252ecd-001e-0014-29ad-fdafed000000")
	w.Header().Set("x-ms-version", "2009-09-19")

	w.WriteHeader(http.StatusOK)
	if r.Method != "HEAD" {
		w.Write(bytes)
	}
}
