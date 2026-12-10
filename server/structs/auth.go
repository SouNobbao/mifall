package structs

type InitResponse struct {
	Blobconfig    InitResponseBlobconfigStruct  `json:"blobconfig"`
	Profileid     string                        `json:"profileid"`
	Profileinit   InitResponseProfileinitStruct `json:"profileinit"`
	Servertimeutc string                        `json:"servertimeutc"`
	Serverversion string                        `json:"serverversion"`
	Token         string                        `json:"token"`
}

type InitResponseBlobconfigStruct struct {
	Blobsig         string  `json:"blobsig"`
	Blobsigduration float64 `json:"blobsigduration"`
	Bloburl         string  `json:"bloburl"`
}

type InitResponseProfileinitStruct struct {
	Baseurl string `json:"baseurl"`
	Email   string `json:"email"`
	Ias     int    `json:"ias"`
}
