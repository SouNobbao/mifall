package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"server/structs"
)

func HandleConfig(w http.ResponseWriter, r *http.Request) {
	log.Printf("[Server] Config: %s", r.URL.Path)
	w.Header().Set("Content-Type", "application/json")

	response := structs.Num117Response{
		Versions: []structs.Num117ResponseVersionsStruct{
			{
				Name:    "pc-prod",
				GameVer: "1.1.6",
				ServerVer: structs.Num117ResponseVersionsStructServerVerStruct{
					Metrics: structs.Num117ResponseVersionsStructServerVerStructMetricsStruct{
						Metricsserverhost:        "https://knteventsprod.ioi-cloud.com/ingest",
						Metricsserverservicepath: "",
						Metricsrouterbaseurl:     "https://knteventsprod.ioi-cloud.com/ingest",
						Metricsrouternamespace:   "knt",
					},
					Authentication: structs.Num117ResponseVersionsStructServerVerStructAuthenticationStruct{
						Authenticationhost:                     "https://iokntprod01.ioi-cloud.com",
						Authenticationservicepathconfiguration: "authentication/api/configuration",
						Userchannelservicepath:                 "services",
						Pingpath:                               "/ping",
					},
					Configuration: structs.Num117ResponseVersionsStructServerVerStructConfigurationStruct{
						Url:          "https://iokntprod01storage.blob.core.windows.net/files/onlineconfig.json",
						Agreementurl: "https://kntprodconfigstorage.blob.core.windows.net/files/privacypolicy/knt/privacypolicy.json",
					},
					Resources: structs.Num117ResponseVersionsStructServerVerStructResourcesStruct{
						Resourcesservicepath: "https://iokntprod01storage.blob.core.windows.net/resources-1-0",
					},
					Globalauthentication: structs.Num117ResponseVersionsStructServerVerStructGlobalauthenticationStruct{
						Authenticationhost: "https://kauth.ioi-cloud.com",
						Oauthpath:          "oauth/token",
						Requestedaudience:  "default_1",
					},
				},
				IssuerId: "*",
			},
		},
	}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("[Server] Error encoding JSON: %v", err)
	}
}
