package handlers

import (
	"crypto/md5"
	"encoding/base64"
	"encoding/hex"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"server/db"
)

var (
	blobDiskDir = func() string { return filepath.Join(db.DataDir(), "blobs") }
	blobModTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
)

func HandleBlob(w http.ResponseWriter, r *http.Request) {
	_, blob, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if !filepath.IsLocal(filepath.FromSlash(blob)) {
		http.NotFound(w, r)
		return
	}

	body, ok := readBlob(blob)
	if !ok {
		log.Printf("[Blob] %s is not in %s", blob, blobDiskDir())
		http.NotFound(w, r)
		return
	}

	sum := md5.Sum(body)
	etag := "0x" + strings.ToUpper(hex.EncodeToString(sum[:8]))
	contentType := mime.TypeByExtension(path.Ext(blob))
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	h.Set("Content-MD5", base64.StdEncoding.EncodeToString(sum[:]))
	h.Set("ETag", `"`+etag+`"`)
	h.Set("Last-Modified", blobModTime.Format(http.TimeFormat))
	h.Set("Accept-Ranges", "bytes")
	h.Set("Server", "Windows-Azure-Blob/1.0 Microsoft-HTTPAPI/2.0")
	h.Set("x-ms-blob-type", "BlockBlob")
	h.Set("x-ms-version", "2025-01-05")
	w.WriteHeader(http.StatusOK)

	if r.Method != http.MethodHead {
		w.Write(body)
	}
}

func readBlob(rel string) ([]byte, bool) {
	try := func(name string) ([]byte, bool) {
		b, err := os.ReadFile(filepath.Join(blobDiskDir(), filepath.FromSlash(name)))
		return b, err == nil
	}

	if b, ok := try(rel); ok {
		return b, true
	}

	dir, name := path.Split(rel)
	if name == "" {
		return nil, false
	}
	var alt string
	if strings.HasPrefix(name, "s_") {
		alt = dir + name[2:]
	} else {
		alt = dir + "s_" + name
	}

	if b, ok := try(alt); ok {
		log.Printf("[Blob] %s is missing; serving its variant %s instead", rel, alt)
		return b, true
	}
	return nil, false
}
