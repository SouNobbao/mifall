package structs

// This file models the JSON payloads exchanged with the KNT online services.
// JSON tags must match the game client exactly; Go field/type names are free to
// be readable. Shared shapes (Rewards, progression snapshots, missions) are
// declared once and reused instead of being regenerated per endpoint.

// ---- Shared building blocks ----

// Rewards is the Xp/Intel/Unlockables bundle granted by missions, challenges and
// sessions. Unlockables entries are either plain IDs (challenges) or objects
// (missions), so they stay untyped.
type Rewards struct {
	Xp          int           `json:"Xp"`
	Intel       int           `json:"Intel"`
	Unlockables []interface{} `json:"Unlockables"`
}

// ProgressionSnapshot is the player's XP/Level/Intel at a point in time.
type ProgressionSnapshot struct {
	Xp    int `json:"Xp"`
	Level int `json:"Level"`
	Intel int `json:"Intel"`
}

// SessionProgression captures the before/after of a play session.
type SessionProgression struct {
	Old ProgressionSnapshot `json:"Old"`
	New ProgressionSnapshot `json:"New"`
}

// HubSnapshot is the online-hub view of currency and rank.
type HubSnapshot struct {
	Intel int `json:"Intel"`
	Rank  int `json:"Rank"`
	Level int `json:"Level"`
}

// ---- Mission definitions (shared by GetMenuContent and GetForPlay) ----

type MissionGameplay struct {
	Checkpoint         string        `json:"Checkpoint"`
	Tags               []string      `json:"Tags"`
	Type               int           `json:"Type"`
	Rewards            Rewards       `json:"Rewards"`
	RequirementTags    string        `json:"RequirementTags"`
	RequiredCheckpoint string        `json:"RequiredCheckpoint"`
	Entitlements       []interface{} `json:"Entitlements"`
	HasCheckpointTimes bool          `json:"HasCheckpointTimes"`
}

type MissionUI struct {
	Title            string        `json:"Title"`
	Image            string        `json:"Image"`
	HighResImage     string        `json:"HighResImage"`
	Description      string        `json:"Description"`
	Location         string        `json:"Location"`
	Goal             string        `json:"Goal"`
	Objectives       []interface{} `json:"Objectives"`
	Requirements     []interface{} `json:"Requirements"`
	ShortDescription string        `json:"ShortDescription"`
	ShowGameTime     bool          `json:"ShowGameTime"`
}

// MissionUGC: the client reads only Objectives; Parent/Children are catalog
// data the server uses for escalation tiers.
type MissionUGC struct {
	Objectives []interface{} `json:"Objectives"`
	Parent     string        `json:"Parent,omitempty"`
	Children   []string      `json:"Children,omitempty"`
}

// MissionGroup links escalation tiers: a group lists its Children, a tier names
// its Parent.
type MissionGroup struct {
	Parent   string   `json:"Parent,omitempty"`
	Children []string `json:"Children,omitempty"`
}

type Mission struct {
	Id       string          `json:"id"`
	Gameplay MissionGameplay `json:"Gameplay"`
	Ui       MissionUI       `json:"Ui"`
	Ugc      MissionUGC      `json:"Ugc"`
	Group    *MissionGroup   `json:"Group"`

	MinimalOnlineVersion *OnlineVersion `json:"MinimalOnlineVersion"`
}

// OnlineVersion is the lowest game version that may see an entry; null means any.
type OnlineVersion struct {
	Major    int `json:"Major"`
	Minor    int `json:"Minor"`
	Build    int `json:"Build"`
	Revision int `json:"Revision"`
}

// Tiers returns the ordered escalation tiers when this mission is a group.
func (m Mission) Tiers() []string {
	if m.Group != nil && len(m.Group.Children) > 0 {
		return m.Group.Children
	}
	return m.Ugc.Children
}

// ---- Mission progression ----

type MissionProgressionGroup struct {
	NextMissionId string `json:"NextMissionId"`
}

// MissionCommon is present once a mission is completed. GameTime is the best
// completion time in seconds.
type MissionCommon struct {
	Completed      bool    `json:"Completed"`
	CompletionTime string  `json:"CompletionTime"`
	GameTime       float64 `json:"GameTime"`
}

// MissionRace holds the checkpoint splits of the best run of a race mission.
type MissionRace struct {
	CheckpointTimes []float64 `json:"CheckpointTimes"`
}

type MissionProgression struct {
	Id        string                   `json:"id"`
	ProfileId string                   `json:"ProfileId"`
	MissionId string                   `json:"MissionId"`
	Common    *MissionCommon           `json:"Common"`
	Group     *MissionProgressionGroup `json:"Group"`
	Race      *MissionRace             `json:"Race,omitempty"`
}

// ---- Session result ----

// ScoreDetails is the per-category score breakdown shown on the results screen.
type ScoreDetails struct {
	Time      int `json:"Time"`
	Precision int `json:"Precision"`
	Flair     int `json:"Flair"`
}

// SessionResult is the outcome of a completed play session. It is returned by
// StopSession and echoed inside GetForPlay's Dynamic block.
type SessionResult struct {
	SessionId              string               `json:"SessionId"`
	MissionId              string               `json:"MissionId"`
	MissionType            interface{}          `json:"MissionType"`
	MissionTier            int                  `json:"MissionTier"`
	MissionProgressions    []MissionProgression `json:"MissionProgressions"`
	Rewards                Rewards              `json:"Rewards"`
	TotalRewards           Rewards              `json:"TotalRewards"`
	SessionProgression     SessionProgression   `json:"SessionProgression"`
	AnyChallengesCompleted bool                 `json:"AnyChallengesCompleted"`
	GameTime               float64              `json:"GameTime"`
	StopReason             int                  `json:"StopReason"`
	Score                  int                  `json:"Score"`
	PreviousScore          int                  `json:"PreviousScore"`
	ScoreDetails           *ScoreDetails        `json:"ScoreDetails"`
	ScoreDetailsDiff       *ScoreDetails        `json:"ScoreDetailsDiff"`
}

// StopSessionRequest is the body the client posts when ending a session. The
// client does not send the mission id — the server resolves it from the active
// session that GetForPlay created.
type StopSessionRequest struct {
	SessionId      string       `json:"sessionId"`
	GameTime       float64      `json:"gameTime"`
	Score          int          `json:"score"`
	ScoreDetails   ScoreDetails `json:"scoreDetails"`
	SessionDetails struct {
		CheckpointTimes []float64 `json:"CheckpointTimes"`
	} `json:"sessionDetails"`
}

// GetForPlayRequest is the body the client posts to start a session; it names
// the mission the player selected.
type GetForPlayRequest struct {
	MissionId string `json:"missionId"`
}

// ---- GetForPlay ----

type GetForPlayResponse struct {
	Static  GetForPlayStatic  `json:"Static"`
	Dynamic GetForPlayDynamic `json:"Dynamic"`
}

type GetForPlayStatic struct {
	Mission Mission `json:"Mission"`
}

type GetForPlayDynamic struct {
	NewSessionId  string                `json:"NewSessionId"`
	SessionResult *SessionResult        `json:"SessionResult"`
	Progression   GetForPlayProgression `json:"Progression"`
}

type GetForPlayProgression struct {
	Group *TierProgression `json:"Group"`
	Hub   HubProgression   `json:"Hub"`
}

// TierProgression drives the escalation "tier X / N" counter.
type TierProgression struct {
	CurrentTier int `json:"CurrentTier"`
	MaxTier     int `json:"MaxTier"`
}

type HubProgression struct {
	Previous HubSnapshot `json:"Previous"`
	Current  HubSnapshot `json:"Current"`
}

// ---- GetMenuContent ----

type GetMenuContentResponse struct {
	MissionLists        []MissionList        `json:"MissionLists"`
	Missions            []Mission            `json:"Missions"`
	MissionProgressions []MissionProgression `json:"MissionProgressions"`
	PlayerLevels        PlayerLevels         `json:"PlayerLevels"`
}

type MissionList struct {
	Name                 string         `json:"Name"`
	Missions             []string       `json:"Missions"`
	MinimalOnlineVersion *OnlineVersion `json:"MinimalOnlineVersion"`
}

// ---- GetMenuContentV2 ----

type GetMenuContentV2Response struct {
	MissionLists        []MissionList        `json:"MissionLists"`
	Missions            []MissionV2          `json:"Missions"`
	MissionProgressions []MissionProgression `json:"MissionProgressions"`
	PlayerLevels        PlayerLevels         `json:"PlayerLevels"`
}

type MissionV2 struct {
	Mission                Mission  `json:"Mission"`
	PlatformEntitlements   []string `json:"PlatformEntitlements"`
	IoiAccountEntitlements []string `json:"IoiAccountEntitlements"`
	EnginePackageNames     []string `json:"EnginePackageNames"`
}

type PlayerLevels struct {
	XpThresholds []int `json:"XpThresholds"`
}

// ---- Inventory ----

type InventoryResponse struct {
	UnlockableItems []InventoryItem `json:"UnlockableItems"`
	Wallet          Wallet          `json:"Wallet"`
}

type InventoryItem struct {
	Id     string `json:"Id"`
	Amount int    `json:"Amount"`
	Type   string `json:"Type"`
	IsNew  bool   `json:"IsNew"`
}

type Wallet struct {
	Currency Currency `json:"Currency"`
}

type Currency struct {
	Intel int `json:"Intel"`
}

// ---- Player progression ----

type PlayerProgressionResponse struct {
	PlayerProgression PlayerProgression `json:"PlayerProgression"`
}

type PlayerProgression struct {
	Xp    int `json:"Xp"`
	Level int `json:"Level"`
}

// ---- Entitlements ----

type EntitlementsResponse struct {
	IoiEntitlements      []string `json:"IoiEntitlements"`
	PlatformEntitlements []string `json:"PlatformEntitlements"`
}

// ---- Challenges ----

type Challenge struct {
	Definition    ChallengeDefinition    `json:"Definition"`
	State         ChallengeState         `json:"State"`
	KntDefinition ChallengeKntDefinition `json:"KntDefinition"`
	KntState      ChallengeKntState      `json:"KntState"`
}

type ChallengeDefinition struct {
	Id          string `json:"Id"`
	Name        string `json:"Name"`
	Description string `json:"Description"`
}

type ChallengeState struct {
	Id              string  `json:"Id"`
	CompletionState int     `json:"CompletionState"`
	ProgressCurrent float64 `json:"ProgressCurrent"`
	ProgressMax     float64 `json:"ProgressMax"`
}

type ChallengeKntDefinition struct {
	Id                        string   `json:"Id"`
	Tags                      []string `json:"Tags"`
	Image                     string   `json:"Image"`
	HighResImage              string   `json:"HighResImage"`
	Rewards                   Rewards  `json:"Rewards"`
	IsSpoiler                 bool     `json:"IsSpoiler"`
	SpoilerRequiredCheckpoint string   `json:"SpoilerRequiredCheckpoint"`
}

type ChallengeKntState struct {
	NewlyCompleted bool `json:"NewlyCompleted"`
}

// CompleteChallengeRequest models the body posted to the CompleteActiveChallenge
// and CompleteCachedChallenges endpoints.
type CompleteChallengeRequest struct {
	ChallengeId string `json:"challengeId"`
	Id          string `json:"Id"`
}

// CompleteChallengeResponse is returned by CompleteActiveChallenge, telling the
// client which challenges were just completed and their new states.
type CompleteChallengeResponse struct {
	CompletedChallengeIds  []string         `json:"CompletedChallengeIds"`
	UpdatedChallengeStates []ChallengeState `json:"UpdatedChallengeStates"`
}

// ChallengeMosaicResponse is returned by KntProgressionService/GetChallengeMosaic.
type ChallengeMosaicResponse struct {
	Challenges []Challenge `json:"Challenges"`
	MissionId  string      `json:"MissionId,omitempty"`
}

// ---- Leaderboards ----

type GetLeaderboardsRequest struct {
	MissionId string `json:"missionId"`
	ProfileId string `json:"profileId"`
	Page      int    `json:"page"`
	PageSize  int    `json:"pageSize"`
}

type LeaderboardEntry struct {
	Rank            int          `json:"Rank"`
	Score           int          `json:"Score"`
	ProfileId       string       `json:"ProfileId"`
	PercentileIndex int          `json:"PercentileIndex"`
	ScoreDetails    ScoreDetails `json:"ScoreDetails"`
	GameTime        float64      `json:"GameTime"`
}

// GetLeaderboardsResponse is returned by both GetLeaderboards and
// GetFriendLeaderboards.
type GetLeaderboardsResponse struct {
	Entries          []LeaderboardEntry `json:"Entries"`
	CurrentPlayer    *LeaderboardEntry  `json:"CurrentPlayer"`
	HasMore          bool               `json:"HasMore"`
	PercentileSpread []float64          `json:"PercentileSpread"`
}

// ---- Unlockables ----

type Unlockable struct {
	Title              string          `json:"Title"`
	Description        string          `json:"Description"`
	Image              string          `json:"Image"`
	Comment            string          `json:"Comment"`
	HighResImage       string          `json:"HighResImage"`
	FeaturedImage      string          `json:"FeaturedImage"`
	IsFeatured         bool            `json:"IsFeatured"`
	IsNew              bool            `json:"IsNew"`
	RequiredCheckpoint string          `json:"RequiredCheckpoint"`
	IntelShop          bool            `json:"IntelShop"`
	UnlockableState    UnlockableState `json:"UnlockableState"`
	RequiredLevel      int             `json:"RequiredLevel"`
	LevelOk            bool            `json:"LevelOk"`
	PriceCurrency      string          `json:"PriceCurrency"`
	PriceValue         int             `json:"PriceValue"`
	PriceOk            bool            `json:"PriceOk"`
	GrantedItems       []interface{}   `json:"GrantedItems"`
	CanBuy             bool            `json:"CanBuy"`
	Unlocks            []interface{}   `json:"Unlocks"`
	Type               string          `json:"Type"`
	Category           string          `json:"Category"`
}

type UnlockableState struct {
	Id    string `json:"Id"`
	State int    `json:"State"`
}

// AcquireUnlockableRequest is the body posted when the player buys an item from
// the Intel shop. The client may send either unlockableId or Id.
type AcquireUnlockableRequest struct {
	UnlockableId string  `json:"unlockableId"`
	Id           string  `json:"Id"`
	PriceAmount  float64 `json:"priceAmount"`
}

// ---- Social ----

// ResolveProfilesRequest is the body posted to SharedProfileService/ResolveProfiles
type ResolveProfilesRequest struct {
	ProfileIDs []string `json:"profileIDs"`
}

// ResolveGamerTagsRequest is the body posted to SharedProfileService/ResolveGamerTags
type ResolveGamerTagsRequest struct {
	GamerTags []string `json:"gamerTags"`
}

// ProfileSummary is one resolved profile.
type ProfileSummary struct {
	Id             string            `json:"Id"`
	LinkedAccounts map[string]string `json:"LinkedAccounts"`
	Gamertag       string            `json:"Gamertag"`
}

type GetIoiAccountLinkStatusResponse struct {
	IsConfirmed       bool   `json:"IsConfirmed"`
	LinkedEmail       string `json:"LinkedEmail"`
	IoiAccountId      string `json:"IoiAccountId"`
	IoiAccountBaseUrl string `json:"IoiAccountBaseUrl"`
}
