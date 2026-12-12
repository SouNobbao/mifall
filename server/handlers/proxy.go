package handlers

import (
	"io"
	"log"
	"net/http"
	"strings"
)

func HandleProxyFallback(w http.ResponseWriter, r *http.Request) {
	requestedHost := r.Header.Get("X-Forwarded-Host")
	if requestedHost == "" {
		requestedHost = r.Host
	}
	if strings.Contains(requestedHost, ":") {
		requestedHost = strings.Split(requestedHost, ":")[0]
	}
	if requestedHost == "" || requestedHost == "127.0.0.1" || requestedHost == "localhost" {
		http.Error(w, "Invalid Host", http.StatusBadRequest)
		return
	}

	fetchUrl := "https://" + requestedHost + r.URL.Path
	if r.URL.RawQuery != "" {
		fetchUrl += "?" + r.URL.RawQuery
	}

	proxyReq, err := http.NewRequest(r.Method, fetchUrl, r.Body)
	if err != nil {
		http.Error(w, "Failed to create proxy request", http.StatusInternalServerError)
		return
	}

	for key, values := range r.Header {
		if strings.EqualFold(key, "Host") || strings.EqualFold(key, "Accept-Encoding") {
			continue
		}
		for _, value := range values {
			proxyReq.Header.Add(key, value)
		}
	}

	resp, err := http.DefaultClient.Do(proxyReq)
	if err != nil {
		log.Printf("[Proxy] request to %s failed: %v", fetchUrl, err)
		http.Error(w, "Proxy request failed", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	for key, values := range resp.Header {
		if strings.EqualFold(key, "Transfer-Encoding") {
			continue
		}
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}

	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}
