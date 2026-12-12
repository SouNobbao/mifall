package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type recordedReq struct {
	Path            string      `json:"path"`
	StatusCode      int         `json:"status_code"`
	RequestHeaders  http.Header `json:"request_headers"`
	ResponseHeaders http.Header `json:"response_headers"`
	GameState       interface{} `json:"game_state"`
	ServerReturn    interface{} `json:"server_return"`
}

func saveRecording(r *http.Request, reqBody []byte, statusCode int, resHeader http.Header, resBody []byte) {
	if !isRecordMode {
		return
	}

	_ = os.MkdirAll("recordings", 0755)

	// Go only formats fractional seconds after a "." or ",".
	t := strings.ReplaceAll(time.Now().UTC().Format("2006-01-02-15-04-05.000"), ".", "-")
	safePath := strings.ReplaceAll(strings.ReplaceAll(r.URL.Path, "/", "_"), ".", "_")
	if safePath == "" {
		safePath = "_"
	}
	filename := fmt.Sprintf("req_%s%s_%s.json", r.Method, safePath, t)
	outPath := filepath.Join("recordings", filename)

	rec := recordedReq{
		Path:            r.URL.Path,
		StatusCode:      statusCode,
		RequestHeaders:  r.Header.Clone(),
		ResponseHeaders: resHeader,
	}

	if len(reqBody) > 0 {
		var js map[string]interface{}
		if err := json.Unmarshal(reqBody, &js); err == nil {
			rec.GameState = js
		} else {
			rec.GameState = string(reqBody)
		}
	} else {
		rec.GameState = ""
	}

	if len(resBody) > 0 {
		var js map[string]interface{}
		if err := json.Unmarshal(resBody, &js); err == nil {
			rec.ServerReturn = js
		} else {
			var jsArr []interface{}
			if err := json.Unmarshal(resBody, &jsArr); err == nil {
				rec.ServerReturn = jsArr
			} else {
				rec.ServerReturn = string(resBody)
			}
		}
	} else {
		rec.ServerReturn = ""
	}

	b, _ := json.MarshalIndent(rec, "", "  ")
	_ = os.WriteFile(outPath, b, 0644)
}
