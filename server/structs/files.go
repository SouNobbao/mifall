package structs

type OnlineconfigJsonResponse struct {
	Online OnlineconfigJsonResponseOnlineStruct `json:"Online"`
}

type OnlineconfigJsonResponseOnlineStruct struct {
	Blobsignaturerenewalcooldownseconds float64 `json:"BlobSignatureRenewalCooldownSeconds"`
	Blobsignaturerenewalminutes         float64 `json:"BlobSignatureRenewalMinutes"`
	Defaulthttptimeout                  float64 `json:"DefaultHttpTimeout"`
	Defaultwebsockettimeout             float64 `json:"DefaultWebSocketTimeout"`
	Gpstokenrenewalcooldownseconds      float64 `json:"GPSTokenRenewalCooldownSeconds"`
	Gpstokenrenewalminutes              float64 `json:"GPSTokenRenewalMinutes"`
	Websocketsenabled                   bool    `json:"WebSocketsEnabled"`
	Websocketsroute                     string  `json:"WebSocketsRoute"`
}
