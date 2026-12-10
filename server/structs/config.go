package structs

type Num117Response struct {
	Versions []Num117ResponseVersionsStruct `json:"Versions"`
}

type Num117ResponseVersionsStruct struct {
	GameVer   string                                      `json:"GAME_VER"`
	IssuerId  string                                      `json:"ISSUER_ID"`
	Name      string                                      `json:"Name"`
	ServerVer Num117ResponseVersionsStructServerVerStruct `json:"SERVER_VER"`
}

type Num117ResponseVersionsStructServerVerStruct struct {
	Authentication       Num117ResponseVersionsStructServerVerStructAuthenticationStruct       `json:"Authentication"`
	Configuration        Num117ResponseVersionsStructServerVerStructConfigurationStruct        `json:"Configuration"`
	Globalauthentication Num117ResponseVersionsStructServerVerStructGlobalauthenticationStruct `json:"GlobalAuthentication"`
	Metrics              Num117ResponseVersionsStructServerVerStructMetricsStruct              `json:"Metrics"`
	Resources            Num117ResponseVersionsStructServerVerStructResourcesStruct            `json:"Resources"`
}

type Num117ResponseVersionsStructServerVerStructAuthenticationStruct struct {
	Authenticationhost                     string `json:"AuthenticationHost"`
	Authenticationservicepathconfiguration string `json:"AuthenticationServicePathConfiguration"`
	Pingpath                               string `json:"PingPath"`
	Userchannelservicepath                 string `json:"UserChannelServicePath"`
}

type Num117ResponseVersionsStructServerVerStructConfigurationStruct struct {
	Agreementurl string `json:"AgreementUrl"`
	Url          string `json:"Url"`
}

type Num117ResponseVersionsStructServerVerStructGlobalauthenticationStruct struct {
	Authenticationhost string `json:"AuthenticationHost"`
	Oauthpath          string `json:"OAuthPath"`
	Requestedaudience  string `json:"RequestedAudience"`
}

type Num117ResponseVersionsStructServerVerStructMetricsStruct struct {
	Metricsrouterbaseurl     string `json:"MetricsRouterBaseUrl"`
	Metricsrouternamespace   string `json:"MetricsRouterNamespace"`
	Metricsserverhost        string `json:"MetricsServerHost"`
	Metricsserverservicepath string `json:"MetricsServerServicePath"`
}

type Num117ResponseVersionsStructServerVerStructResourcesStruct struct {
	Resourcesservicepath string `json:"ResourcesServicePath"`
}
