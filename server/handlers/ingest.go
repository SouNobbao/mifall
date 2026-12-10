package handlers

import (
	"encoding/json"
	"io"
	"net/http"

	"server/db"
	"server/structs"
)

type IngestEvent struct {
	Name          string          `json:"Name"`
	EventTypeHash int64           `json:"EventTypeHash"`
	Payload       json.RawMessage `json:"Payload"`
	Context       json.RawMessage `json:"Context"`
	Timestamp     string          `json:"Timestamp"`
}

func HandleIngest(w http.ResponseWriter, r *http.Request) {
	if bodyBytes, err := io.ReadAll(r.Body); err == nil {
		var event IngestEvent
		if json.Unmarshal(bodyBytes, &event) == nil && event.Name != "" {
			db.InsertIngestEvent(event.Name, event.EventTypeHash, event.Payload, event.Context, event.Timestamp)
		}
	}

	out, _ := json.Marshal(structs.IngestResponse{Status: "accepted"})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(out)
}
