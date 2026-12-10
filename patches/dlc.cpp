#include "dlc.h"
#include "../external/minhook/include/MinHook.h"
#include "logger.h"
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <vector>

static const uint32_t kMainAppId = 3768760;
static const bool kUnlockAllDlcs = false;

struct DLCInfo {
	uint32_t appId;
	const char *name;
};

static const std::vector<DLCInfo> g_unlockedDlcs = {
	{4707780, "007 First Light - 00 Pack"},
	{4626160, "007 First Light - Standard"},
	{4601250, "007 First Light - Diamond in the Rough (Outfit)"},
	{4521840, "007 First Light - One More (Outfit)"},
	{4521830, "007 First Light - Leisure Beam (Outfit)"},
	{4521820, "007 First Light - Observant Spy (Outfit)"},
	{4521810, "007 First Light - Forest Operative (Exclusive Outfit)"},
	{4521800, "007 First Light - First Class (Outfit)"},
	{3986520, "007 First Light - Deluxe Edition Upgrade"},
	{3954260, "007 First Light - Classic Tuxedo (Exclusive Outfit)"},
	{3954250, "007 First Light - Obsidian Suit (Exclusive Outfit)"},
	{3954230, "007 First Light - Golden Gun (Weapon Skin)"},
	{3950930, "007 First Light - Agent's Mark (Weapon Skin)"},
	{3950910, "007 First Light - Silent Anchor (Exclusive Outfit)"},
	{3950900, "007 First Light - Gentleman Operator (Exclusive Outfit)"},
	{3950880, "007 First Light - Desert Explorer (Exclusive Outfit)"},
	{3950870, "007 First Light - Day of the Dead (Exclusive Outfit)"},
	{3950850, "007 First Light - Gleaming Phone (Gadget Skin)"},
	{3950830, "007 First Light - Gleaming Pen (Gadget Skin)"},
	{3950820, "007 First Light - Gleaming Lighter (Gadget Skin)"},
	{3950810, "007 First Light - Gleaming Earphones (Gadget Skin)"},
};

static bool CheckAppSubscribed(uint32_t appId) {
	if (appId == 0)
		return false;
	if (appId == 0xFFFFFFFF)
		return true;
	if (appId == kMainAppId)
		return true;
	char szEnv[32]{};
	if (GetEnvironmentVariableA("SteamAppId", szEnv, sizeof(szEnv))) {
		uint32_t envAppId = (uint32_t)atoi(szEnv);
		if (envAppId != 0 && appId == envAppId)
			return true;
	}
	if (kUnlockAllDlcs)
		return true;
	for (const DLCInfo &dlc : g_unlockedDlcs) {
		if (dlc.appId == appId)
			return true;
	}
	return false;
}

static bool __fastcall Hooked_ISteamApps_BIsSubscribed(void *self) {
	(void)self;
	LOG_PRINTF("[DLC] ISteamApps::BIsSubscribed() -> true\n");
	return true;
}

static bool SteamApps_BIsSubscribedApp_Impl(uint32_t appID) {
	if (appID == 0) {
		LOG_PRINTF("[DLC] ISteamApps::BIsSubscribedApp(%u) -> false (zero)\n", appID);
		return false;
	}
	if (appID == 0xFFFFFFFF) {
		LOG_PRINTF("[DLC] ISteamApps::BIsSubscribedApp(%u) -> true (uint32_max)\n", appID);
		return true;
	}
	char szAppId[32] = {0};
	if (GetEnvironmentVariableA("SteamAppId", szAppId, sizeof(szAppId))) {
		uint32_t currentAppId = (uint32_t)atoi(szAppId);
		if (currentAppId != 0 && appID == currentAppId) {
			LOG_PRINTF("[DLC] ISteamApps::BIsSubscribedApp(%u) -> true (current app)\n", appID);
			return true;
		}
	}
	if (CheckAppSubscribed(appID)) {
		LOG_PRINTF("[DLC] ISteamApps::BIsSubscribedApp(%u) -> true (owned)\n", appID);
		return true;
	}
	LOG_PRINTF("[DLC] ISteamApps::BIsSubscribedApp(%u) -> false (not owned)\n", appID);
	return false;
}

static bool __fastcall Hooked_ISteamApps_BIsSubscribedApp(void *self, uint32_t appID) {
	(void)self;
	return SteamApps_BIsSubscribedApp_Impl(appID);
}

static bool __fastcall Hooked_ISteamApps_BIsDlcInstalled(void *self, uint32_t appID) {
	(void)self;
	if (appID == 0)
		return false;
	if (CheckAppSubscribed(appID)) {
		LOG_PRINTF("[DLC] ISteamApps::BIsDlcInstalled(%u) -> true\n", appID);
		return true;
	}
	LOG_PRINTF("[DLC] ISteamApps::BIsDlcInstalled(%u) -> false\n", appID);
	return false;
}

typedef uint32_t (__fastcall *ISteamApps_GetEarliestPurchaseUnixTime_t)(void *self, uint32_t appID);
static ISteamApps_GetEarliestPurchaseUnixTime_t Original_ISteamApps_GetEarliestPurchaseUnixTime = nullptr;

static uint32_t __fastcall Hooked_ISteamApps_GetEarliestPurchaseUnixTime(void *self, uint32_t appID) {
	if (CheckAppSubscribed(appID)) {
		LOG_PRINTF("[DLC] ISteamApps::GetEarliestPurchaseUnixTime(%u) -> 1700000000 (spoofed)\n", appID);
		return 1700000000;
	}
	uint32_t orig = Original_ISteamApps_GetEarliestPurchaseUnixTime
						? Original_ISteamApps_GetEarliestPurchaseUnixTime(self, appID)
						: 0;
	LOG_PRINTF("[DLC] ISteamApps::GetEarliestPurchaseUnixTime(%u) -> %u (original)\n", appID, orig);
	return orig;
}

static int __fastcall Hooked_ISteamApps_GetDLCCount(void *self) {
	(void)self;
	int count = (int)g_unlockedDlcs.size();
	LOG_PRINTF("[DLC] ISteamApps::GetDLCCount() -> %d (spoofed)\n", count);
	return count;
}

static bool __fastcall Hooked_ISteamApps_BGetDLCDataByIndex(void *self, int iDLC, uint32_t *pAppID, bool *pbAvailable, char *pchName, int cchNameBufferSize) {
	(void)self;
	if (iDLC < 0 || iDLC >= (int)g_unlockedDlcs.size())
		return false;
	const DLCInfo &dlc = g_unlockedDlcs[iDLC];
	if (pAppID)
		*pAppID = dlc.appId;
	if (pbAvailable)
		*pbAvailable = true;
	if (pchName && cchNameBufferSize > 0) {
		memset(pchName, 0, (size_t)cchNameBufferSize);
		lstrcpynA(pchName, dlc.name, cchNameBufferSize);
	}
	LOG_PRINTF("[DLC] ISteamApps::BGetDLCDataByIndex(%d) -> AppId=%u (%s)\n", iDLC, dlc.appId, dlc.name);
	return true;
}

static bool __fastcall Hooked_ISteamApps_BIsAppInstalled(void *self, uint32_t appID) {
	(void)self;
	LOG_PRINTF("[DLC] ISteamApps::BIsAppInstalled(%u) -> true (spoofed)\n", appID);
	return true;
}

static int __fastcall Hooked_UserHasLicenseForApp(void *self, uint64_t steamID, uint32_t appID) {
	(void)self;
	(void)steamID;
	LOG_PRINTF("[DLC] ISteamUser::UserHasLicenseForApp(%llu, %u) -> HasLicense\n",
			   (unsigned long long)steamID, appID);
	return 0;
}

static int ResolveSteamUserLicenseSlot(const char *pszVersion) {
	if (!pszVersion || strncmp(pszVersion, "SteamUser", 9) != 0)
		return -1;
	const char *p = pszVersion + 9;
	int ver = 0;
	while (*p >= '0' && *p <= '9') {
		ver = ver * 10 + (*p - '0');
		++p;
	}
	if (ver >= 23)
		return 18;
	if (ver >= 15)
		return 17;
	if (ver >= 13)
		return 16;
	if (ver == 12)
		return 15;
	return -1;
}

void HookISteamUserLicenseForApp(void *pInterface, const char *pszVersion) {
	if (!pInterface)
		return;

	int slot = ResolveSteamUserLicenseSlot(pszVersion);
	if (slot < 0)
		return;

	void **vtable = *(void ***)pInterface;
	if (!vtable || slot >= 64)
		return;

	void *target = vtable[slot];
	if (!target)
		return;

	MH_STATUS st = MH_CreateHook(target, (LPVOID)&Hooked_UserHasLicenseForApp, nullptr);
	if (st == MH_OK) {
		MH_EnableHook(target);
		LOG_PRINTF("[DLC] Hooked ISteamUser::UserHasLicenseForApp (%s) slot [%d] @ %p\n",
				   pszVersion, slot, target);
	} else if (st != MH_ERROR_ALREADY_CREATED) {
		LOG_PRINTF("[DLC] Failed to hook ISteamUser::UserHasLicenseForApp (%s): %s\n",
				   pszVersion, MH_StatusToString(st));
	}
}

static int ParseSteamAppsVersion(const char *pszVersion) {
	if (!pszVersion)
		return 0;
	const char *p = nullptr;
	if (strncmp(pszVersion, "STEAMAPPS_INTERFACE_VERSION", 27) == 0)
		p = pszVersion + 27;
	else if (strncmp(pszVersion, "SteamApps", 9) == 0)
		p = pszVersion + 9;
	if (!p)
		return 0;
	int ver = 0;
	while (*p >= '0' && *p <= '9') {
		ver = (ver * 10) + (*p - '0');
		++p;
	}
	return ver;
}

static void HookAppsSlot(void **vtable, int slot, LPVOID detour, LPVOID *orig, const char *name) {
	if (!vtable || slot < 0)
		return;
	void *target = vtable[slot];
	if (!target)
		return;

	MH_STATUS st = MH_CreateHook(target, detour, orig);
	if (st == MH_OK) {
		MH_EnableHook(target);
		LOG_PRINTF("[DLC] Hooked %s slot [%d] @ %p\n", name, slot, target);
	} else if (st == MH_ERROR_ALREADY_CREATED) {
		LOG_PRINTF("[DLC] %s slot [%d] already hooked\n", name, slot);
	} else {
		LOG_PRINTF("[DLC] Failed to hook %s slot [%d]: %s\n", name, slot, MH_StatusToString(st));
	}
}

void HookISteamAppsForDlc(void *pInterface, const char *pszVersion) {
	if (!pInterface || !pszVersion)
		return;

	int ver = ParseSteamAppsVersion(pszVersion);
	if (ver <= 0)
		return;

	void **vtable = *(void ***)pInterface;
	if (!vtable)
		return;

	LOG_PRINTF("[DLC] Intercepted ISteamApps vtable at %p (%s, ver=%d)\n",
			   (void *)vtable, pszVersion, ver);

	// Slots copied from dsedll/steam_hooks.cpp HookInterface_ISteamApps.
	if (ver >= 2) {
		static bool (__fastcall *Orig_BIsSubscribed)(void *) = nullptr;
		static bool (__fastcall *Orig_BIsSubscribedApp)(void *, uint32_t) = nullptr;
		static bool (__fastcall *Orig_BIsDlcInstalled)(void *, uint32_t) = nullptr;
		HookAppsSlot(vtable, 0, (LPVOID)&Hooked_ISteamApps_BIsSubscribed,
					 (LPVOID *)&Orig_BIsSubscribed, "ISteamApps::BIsSubscribed");
		HookAppsSlot(vtable, 6, (LPVOID)&Hooked_ISteamApps_BIsSubscribedApp,
					 (LPVOID *)&Orig_BIsSubscribedApp, "ISteamApps::BIsSubscribedApp");
		HookAppsSlot(vtable, 7, (LPVOID)&Hooked_ISteamApps_BIsDlcInstalled,
					 (LPVOID *)&Orig_BIsDlcInstalled, "ISteamApps::BIsDlcInstalled");
	}
	if (ver >= 3) {
		HookAppsSlot(vtable, 8, (LPVOID)&Hooked_ISteamApps_GetEarliestPurchaseUnixTime,
					 (LPVOID *)&Original_ISteamApps_GetEarliestPurchaseUnixTime,
					 "ISteamApps::GetEarliestPurchaseUnixTime");
	}
	if (ver >= 4) {
		static int (__fastcall *Orig_GetDLCCount)(void *) = nullptr;
		static bool (__fastcall *Orig_BGetDLCDataByIndex)(void *, int, uint32_t *, bool *, char *, int) = nullptr;
		HookAppsSlot(vtable, 10, (LPVOID)&Hooked_ISteamApps_GetDLCCount,
					 (LPVOID *)&Orig_GetDLCCount, "ISteamApps::GetDLCCount");
		HookAppsSlot(vtable, 11, (LPVOID)&Hooked_ISteamApps_BGetDLCDataByIndex,
					 (LPVOID *)&Orig_BGetDLCDataByIndex, "ISteamApps::BGetDLCDataByIndex");
	}
	if (ver >= 6) {
		static bool (__fastcall *Orig_BIsAppInstalled)(void *, uint32_t) = nullptr;
		HookAppsSlot(vtable, 19, (LPVOID)&Hooked_ISteamApps_BIsAppInstalled,
					 (LPVOID *)&Orig_BIsAppInstalled, "ISteamApps::BIsAppInstalled");
	}
}

// ========================================================================
// Flat API hooks
// ========================================================================

typedef void *(__fastcall *ISteamClient_GetISteamApps_t)(void *self, int32_t hSteamUser, int32_t hSteamPipe, const char *pchVersion);
static ISteamClient_GetISteamApps_t Original_ISteamClient_GetISteamApps = nullptr;

static void *__fastcall Hooked_ISteamClient_GetISteamApps(void *self, int32_t hSteamUser, int32_t hSteamPipe, const char *pchVersion) {
	void *p = Original_ISteamClient_GetISteamApps
				  ? Original_ISteamClient_GetISteamApps(self, hSteamUser, hSteamPipe, pchVersion)
				  : nullptr;
	LOG_PRINTF("[DLC] ISteamClient::GetISteamApps(%s) -> %p\n", pchVersion ? pchVersion : "(null)", p);
	if (p)
		HookISteamAppsForDlc(p, pchVersion);
	return p;
}

// This game family reaches ISteamApps (and ISteamUser) through the generic
// accessor rather than the named GetISteamApps entry point, so classify the
// version string and hook whatever interface comes back.
typedef void *(__fastcall *ISteamClient_GetGeneric_t)(void *self, int32_t hSteamUser, int32_t hSteamPipe, const char *pchVersion);
static ISteamClient_GetGeneric_t Original_ISteamClient_GetISteamGenericInterface = nullptr;

static void *__fastcall Hooked_ISteamClient_GetISteamGenericInterface(void *self, int32_t hSteamUser, int32_t hSteamPipe, const char *pchVersion) {
	void *p = Original_ISteamClient_GetISteamGenericInterface
				  ? Original_ISteamClient_GetISteamGenericInterface(self, hSteamUser, hSteamPipe, pchVersion)
				  : nullptr;
	if (p && pchVersion) {
		LOG_PRINTF("[DLC] ISteamClient::GetISteamGenericInterface(%s) -> %p\n", pchVersion, p);
		if (strncmp(pchVersion, "SteamUser", 9) == 0)
			HookISteamUserLicenseForApp(p, pchVersion);
		else
			HookISteamAppsForDlc(p, pchVersion);
	}
	return p;
}

// Flat variant with its own trampoline so it never re-enters the vtable hook
// through the flat wrapper.
static ISteamApps_GetEarliestPurchaseUnixTime_t Original_Flat_GetEarliestPurchaseUnixTime = nullptr;

static uint32_t __fastcall Hooked_Flat_GetEarliestPurchaseUnixTime(void *self, uint32_t appID) {
	if (CheckAppSubscribed(appID)) {
		LOG_PRINTF("[DLC] SteamAPI_ISteamApps_GetEarliestPurchaseUnixTime(%u) -> 1700000000 (spoofed)\n", appID);
		return 1700000000;
	}
	uint32_t orig = Original_Flat_GetEarliestPurchaseUnixTime
						? Original_Flat_GetEarliestPurchaseUnixTime(self, appID)
						: 0;
	LOG_PRINTF("[DLC] SteamAPI_ISteamApps_GetEarliestPurchaseUnixTime(%u) -> %u (original)\n", appID, orig);
	return orig;
}

static bool Hooked_SteamAPI_Init();
static int Hooked_SteamAPI_InitFlat(char *pOutErrMsg);
static int Hooked_SteamInternal_SteamAPI_Init(const char *pszVersions, char *pOutErrMsg);

static bool (*Orig_SteamAPI_Init)() = nullptr;
static int (*Orig_SteamAPI_InitFlat)(char *) = nullptr;
static int (*Orig_SteamInternal_Init)(const char *, char *) = nullptr;

struct FlatApiHook {
	const char *exportName;
	LPVOID hookFn;
	LPVOID *origFn;
};

static const FlatApiHook kFlatApiHooks[] = {
	{"SteamAPI_ISteamApps_BIsSubscribed", (LPVOID)&Hooked_ISteamApps_BIsSubscribed, nullptr},
	{"SteamAPI_ISteamApps_BIsSubscribedApp", (LPVOID)&Hooked_ISteamApps_BIsSubscribedApp, nullptr},
	{"SteamAPI_ISteamApps_BIsDlcInstalled", (LPVOID)&Hooked_ISteamApps_BIsDlcInstalled, nullptr},
	{"SteamAPI_ISteamApps_GetEarliestPurchaseUnixTime", (LPVOID)&Hooked_Flat_GetEarliestPurchaseUnixTime, (LPVOID *)&Original_Flat_GetEarliestPurchaseUnixTime},
	{"SteamAPI_ISteamApps_GetDLCCount", (LPVOID)&Hooked_ISteamApps_GetDLCCount, nullptr},
	{"SteamAPI_ISteamApps_BGetDLCDataByIndex", (LPVOID)&Hooked_ISteamApps_BGetDLCDataByIndex, nullptr},
	{"SteamAPI_ISteamApps_BIsAppInstalled", (LPVOID)&Hooked_ISteamApps_BIsAppInstalled, nullptr},
	{"SteamAPI_ISteamUser_UserHasLicenseForApp", (LPVOID)&Hooked_UserHasLicenseForApp, nullptr},
	{"SteamAPI_ISteamClient_GetISteamApps", (LPVOID)&Hooked_ISteamClient_GetISteamApps, (LPVOID *)&Original_ISteamClient_GetISteamApps},
	{"SteamAPI_ISteamClient_GetISteamGenericInterface", (LPVOID)&Hooked_ISteamClient_GetISteamGenericInterface, (LPVOID *)&Original_ISteamClient_GetISteamGenericInterface},
	{"SteamAPI_Init", (LPVOID)&Hooked_SteamAPI_Init, (LPVOID *)&Orig_SteamAPI_Init},
	{"SteamAPI_InitFlat", (LPVOID)&Hooked_SteamAPI_InitFlat, (LPVOID *)&Orig_SteamAPI_InitFlat},
	{"SteamInternal_SteamAPI_Init", (LPVOID)&Hooked_SteamInternal_SteamAPI_Init, (LPVOID *)&Orig_SteamInternal_Init},
};

// ========================================================================
// SteamAPI_SteamApps_vXXX accessors: hooking these captures the ISteamApps
// singleton the first time the game resolves it, whatever interface
// version it ends up using.
// ========================================================================

typedef void *(*SteamAppsAccessor_t)();

static const char *const kAppsAccessorExports[] = {
	"SteamAPI_SteamApps_v001", "SteamAPI_SteamApps_v002", "SteamAPI_SteamApps_v003",
	"SteamAPI_SteamApps_v004", "SteamAPI_SteamApps_v005", "SteamAPI_SteamApps_v006",
	"SteamAPI_SteamApps_v007", "SteamAPI_SteamApps_v008", "SteamAPI_SteamApps_v009",
};
static const size_t kAppsAccessorCount = sizeof(kAppsAccessorExports) / sizeof(kAppsAccessorExports[0]);

template <size_t I>
struct AppsAccessorHook {
	static SteamAppsAccessor_t orig;
	static void *Detour() {
		SteamAppsAccessor_t fn = orig;
		void *p = fn ? fn() : nullptr;
		if (p) {
			char ver[64];
			snprintf(ver, sizeof(ver), "STEAMAPPS_INTERFACE_VERSION%03u", (unsigned)(I + 1));
			HookISteamAppsForDlc(p, ver);
		}
		return p;
	}
	static void Install(HMODULE hSteamApi) {
		void *target = (void *)GetProcAddress(hSteamApi, kAppsAccessorExports[I]);
		if (!target)
			return;
		MH_STATUS st = MH_CreateHook(target, (LPVOID)&Detour, (LPVOID *)&orig);
		if (st == MH_OK) {
			MH_EnableHook(target);
			LOG_PRINTF("[DLC] Hooked %s\n", kAppsAccessorExports[I]);
		} else if (st != MH_ERROR_ALREADY_CREATED) {
			LOG_PRINTF("[DLC] Failed to hook %s: %s\n", kAppsAccessorExports[I], MH_StatusToString(st));
		}
	}
};
template <size_t I>
SteamAppsAccessor_t AppsAccessorHook<I>::orig = nullptr;

template <size_t N>
struct AppsAccessorInstaller {
	static void Run(HMODULE hSteamApi) {
		AppsAccessorInstaller<N - 1>::Run(hSteamApi);
		AppsAccessorHook<N - 1>::Install(hSteamApi);
	}
};
template <>
struct AppsAccessorInstaller<0> {
	static void Run(HMODULE) {}
};

static void PostInitSingletonProbe() {
	static bool s_probed = false;
	if (s_probed)
		return;

	HMODULE hSteamApi = GetModuleHandleW(L"steam_api64.dll");
	if (!hSteamApi)
		hSteamApi = GetModuleHandleW(L"steam_api.dll");
	if (!hSteamApi)
		return;

	typedef int32_t (*SteamAPI_GetHSteamUser_t)();
	SteamAPI_GetHSteamUser_t pGetHSteamUser =
		(SteamAPI_GetHSteamUser_t)GetProcAddress(hSteamApi, "SteamAPI_GetHSteamUser");
	int32_t hUser = pGetHSteamUser ? pGetHSteamUser() : 0;
	if (hUser <= 0)
		return;

	s_probed = true;

	LOG_PRINTF("[DLC] Steam API initialized (hUser=%d) - probing ISteamApps singleton\n", hUser);

	typedef void *(*SteamInternal_FindOrCreateUserInterface_t)(int32_t, const char *);
	SteamInternal_FindOrCreateUserInterface_t pFind =
		(SteamInternal_FindOrCreateUserInterface_t)GetProcAddress(hSteamApi, "SteamInternal_FindOrCreateUserInterface");
	if (pFind) {
		void *pApps = pFind(hUser, "STEAMAPPS_INTERFACE_VERSION008");
		if (pApps) {
			LOG_PRINTF("[DLC] Pre-hooking ISteamApps at %p\n", pApps);
			HookISteamAppsForDlc(pApps, "STEAMAPPS_INTERFACE_VERSION008");
		}
		static const char *const kSteamUserProbeVersions[] = {
			"SteamUser025", "SteamUser024", "SteamUser023", "SteamUser022",
			"SteamUser021", "SteamUser020", "SteamUser019", "SteamUser018",
			"SteamUser017", "SteamUser016", "SteamUser015", nullptr};
		for (int i = 0; kSteamUserProbeVersions[i]; i++) {
			void *pUser = pFind(hUser, kSteamUserProbeVersions[i]);
			if (pUser) {
				LOG_PRINTF("[DLC] Pre-hooking ISteamUser via %s at %p\n",
						   kSteamUserProbeVersions[i], pUser);
				HookISteamUserLicenseForApp(pUser, kSteamUserProbeVersions[i]);
				break;
			}
		}
		return;
	}

	typedef void *(*SteamApps_t)();
	SteamApps_t pSteamApps = (SteamApps_t)GetProcAddress(hSteamApi, "SteamApps");
	if (pSteamApps) {
		void *pApps = pSteamApps();
		if (pApps) {
			LOG_PRINTF("[DLC] Pre-hooking ISteamApps via SteamApps() at %p\n", pApps);
			HookISteamAppsForDlc(pApps, "STEAMAPPS_INTERFACE_VERSION008");
		}
	}
}

static bool Hooked_SteamAPI_Init() {
	bool ok = Orig_SteamAPI_Init ? Orig_SteamAPI_Init() : false;
	LOG_PRINTF("[DLC] SteamAPI_Init() -> %d\n", (int)ok);
	if (ok)
		PostInitSingletonProbe();
	return ok;
}

static int Hooked_SteamAPI_InitFlat(char *pOutErrMsg) {
	int r = Orig_SteamAPI_InitFlat ? Orig_SteamAPI_InitFlat(pOutErrMsg) : 1;
	LOG_PRINTF("[DLC] SteamAPI_InitFlat() -> %d\n", r);
	if (r == 0) // k_ESteamAPIInitResult_OK
		PostInitSingletonProbe();
	return r;
}

static int Hooked_SteamInternal_SteamAPI_Init(const char *pszVersions, char *pOutErrMsg) {
	int r = Orig_SteamInternal_Init ? Orig_SteamInternal_Init(pszVersions, pOutErrMsg) : 1;
	LOG_PRINTF("[DLC] SteamInternal_SteamAPI_Init() -> %d\n", r);
	if (r == 0) // k_ESteamAPIInitResult_OK
		PostInitSingletonProbe();
	return r;
}

void InstallDlcUnlockHooks(HMODULE hSteamApi) {
	if (!hSteamApi)
		return;

	LOG_PRINTF("[DLC] Installing DLC unlock hooks on steam_api at %p (%d DLCs in vector)\n",
			   (void *)hSteamApi, (int)g_unlockedDlcs.size());

	for (const FlatApiHook &h : kFlatApiHooks) {
		void *target = (void *)GetProcAddress(hSteamApi, h.exportName);
		if (!target) {
			LOG_PRINTF("[DLC] %s export not found\n", h.exportName);
			continue;
		}
		MH_STATUS st = MH_CreateHook(target, h.hookFn, h.origFn);
		if (st == MH_OK) {
			MH_EnableHook(target);
			LOG_PRINTF("[DLC] Hooked %s\n", h.exportName);
		} else if (st == MH_ERROR_ALREADY_CREATED) {
			LOG_PRINTF("[DLC] %s already hooked\n", h.exportName);
		} else {
			LOG_PRINTF("[DLC] Failed to hook %s: %s\n", h.exportName, MH_StatusToString(st));
		}
	}

	AppsAccessorInstaller<kAppsAccessorCount>::Run(hSteamApi);

	PostInitSingletonProbe();
}
