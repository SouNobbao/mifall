#include "../external/minhook/include/MinHook.h"
#include "bloggedon.h"
#include "dlc.h"
#include <stdint.h>
#include <stdio.h>
#include <windows.h>
#include "logger.h"

typedef uint32_t HAuthTicket;

#pragma pack(push, 8)
struct GetTicketForWebApiResponse_t {
	enum { k_iCallback = 168 };
	HAuthTicket m_hAuthTicket;
	int m_eResult; // EResult
	int m_cubTicket;
	uint8_t m_rgubTicket[2560];
};
#pragma pack(pop)

class CCallbackBase {
  public:
	CCallbackBase() {
		m_nCallbackFlags = 0;
		m_iCallback = 0;
	}
	virtual void Run(void *pvParam) = 0;
	virtual void Run(void *pvParam, bool bIOFailure, uint64_t hSteamAPICall) = 0;
	virtual int GetCallbackSizeBytes() = 0;

  protected:
	enum { k_ECallbackFlagsRegistered = 0x01,
		   k_ECallbackFlagsGameServer = 0x02 };
	uint8_t m_nCallbackFlags;
	int m_iCallback;
	friend class CCallbackMgr;
};

CCallbackBase *g_pWebApiTicketCallback = nullptr;

typedef void(__cdecl *SteamAPI_RegisterCallback_t)(CCallbackBase *pCallback, int iCallback);
SteamAPI_RegisterCallback_t Original_SteamAPI_RegisterCallback = nullptr;

void __cdecl Hooked_SteamAPI_RegisterCallback(CCallbackBase *pCallback, int iCallback) {
	LOG_PRINTF("[AppTicket] Game registered callback ID %d at %p\n", iCallback, pCallback);
	if (iCallback == 168) {
		LOG_PRINTF("[AppTicket] -> Got GetTicketForWebApiResponse_t (168)\n");
		g_pWebApiTicketCallback = pCallback;
	}
	Original_SteamAPI_RegisterCallback(pCallback, iCallback);
}

typedef void(__cdecl *SteamAPI_UnregisterCallback_t)(CCallbackBase *pCallback);
SteamAPI_UnregisterCallback_t Original_SteamAPI_UnregisterCallback = nullptr;

void __cdecl Hooked_SteamAPI_UnregisterCallback(CCallbackBase *pCallback) {
	if (pCallback == g_pWebApiTicketCallback) {
		LOG_PRINTF("[AppTicket] Game unregistered GetTicketForWebApiResponse_t callback (168)\n");
		g_pWebApiTicketCallback = nullptr;
	}
	Original_SteamAPI_UnregisterCallback(pCallback);
}

typedef int32_t HSteamPipe;
#pragma pack(push, 8)
struct CallbackMsg_t {
	HSteamPipe m_hSteamPipe;
	int32_t m_iCallback;
	uint8_t *m_pubParam;
	int32_t m_cubParam;
};
#pragma pack(pop)

bool g_bHasFakeManualCallback = false;
GetTicketForWebApiResponse_t g_FakeManualCallbackData;

typedef bool(__cdecl *SteamAPI_ManualDispatch_GetNextCallback_t)(HSteamPipe hSteamPipe, CallbackMsg_t *pCallbackMsg);
SteamAPI_ManualDispatch_GetNextCallback_t Original_SteamAPI_ManualDispatch_GetNextCallback = nullptr;

bool __cdecl Hooked_SteamAPI_ManualDispatch_GetNextCallback(HSteamPipe hSteamPipe, CallbackMsg_t *pCallbackMsg) {
	if (g_bHasFakeManualCallback) {
		g_bHasFakeManualCallback = false;
		pCallbackMsg->m_hSteamPipe = hSteamPipe;
		pCallbackMsg->m_iCallback = 168; // GetTicketForWebApiResponse_t
		pCallbackMsg->m_pubParam = (uint8_t *)&g_FakeManualCallbackData;
		pCallbackMsg->m_cubParam = sizeof(g_FakeManualCallbackData);
		LOG_PRINTF("[AppTicket] Pushed fake ticket callback to Manual Dispatch!\n");
		return true;
	}
	return Original_SteamAPI_ManualDispatch_GetNextCallback(hSteamPipe, pCallbackMsg);
}

// ========================================================================
// Hook for GetAuthTicketForWebApi (VTable index 14 & Flat C API)
// ========================================================================
typedef HAuthTicket(__fastcall *GetAuthTicketForWebApi_t)(void *pThis, const char *pchIdentity);
GetAuthTicketForWebApi_t Original_GetAuthTicketForWebApi = nullptr;

DWORD WINAPI TriggerWebApiCallback(LPVOID lpParam) {
	Sleep(100); // Small delay to simulate network/Steam processing
	if (g_pWebApiTicketCallback) {
		LOG_PRINTF("[AppTicket] Triggering fake GetTicketForWebApiResponse_t callback...\n");
		GetTicketForWebApiResponse_t response = {0};
		response.m_hAuthTicket = 1;
		response.m_eResult = 1; // k_EResultOK
		response.m_cubTicket = 16;
		for (int i = 0; i < 16; i++)
			response.m_rgubTicket[i] = 0xAA;

		g_pWebApiTicketCallback->Run(&response);
		LOG_PRINTF("[AppTicket] Fake callback triggered successfully!\n");
	} else {
		LOG_PRINTF("[AppTicket] No global callback registered, pushing to Manual Dispatch queue...\n");
		g_FakeManualCallbackData.m_hAuthTicket = 1;
		g_FakeManualCallbackData.m_eResult = 1;
		g_FakeManualCallbackData.m_cubTicket = 16;
		for (int i = 0; i < 16; i++)
			g_FakeManualCallbackData.m_rgubTicket[i] = 0xAA;
		g_bHasFakeManualCallback = true;
	}
	return 0;
}

HAuthTicket __fastcall Hooked_GetAuthTicketForWebApi(void *pThis, const char *pchIdentity) {
	LOG_PRINTF("[AppTicket] ISteamUser::GetAuthTicketForWebApi called!\n");
	LOG_PRINTF("[AppTicket] Returning fake ticket handle: 1\n");
	LOG_PRINTF("[AppTicket] pchIdentity passed: \"%s\"\n", pchIdentity ? pchIdentity : "NULL");

	CreateThread(nullptr, 0, TriggerWebApiCallback, nullptr, 0, nullptr);
	return 1;
}

typedef HAuthTicket(__cdecl *Flat_GetAuthTicketForWebApi_t)(void *pISteamUser, const char *pchIdentity);
Flat_GetAuthTicketForWebApi_t Original_Flat_GetAuthTicketForWebApi = nullptr;

HAuthTicket __cdecl Hooked_Flat_GetAuthTicketForWebApi(void *pISteamUser, const char *pchIdentity) {
	LOG_PRINTF("[AppTicket] SteamAPI_ISteamUser_GetAuthTicketForWebApi (flatapi) called!\n");
	LOG_PRINTF("[AppTicket] Returning fake ticket handle: 1\n");
	LOG_PRINTF("[AppTicket] pchIdentity passed: \"%s\"\n", pchIdentity ? pchIdentity : "NULL");

	CreateThread(nullptr, 0, TriggerWebApiCallback, nullptr, 0, nullptr);
	return 1;
}

bool g_bUserHooked = false;

void ProcessInterface(const char *pszVersion, void *pInterface) {
	// Independent of the app-ticket hook below: spoof BLoggedOn on every
	// ISteamUser instance, even after g_bUserHooked is set.
	HookISteamUserForBLoggedOn(pInterface, pszVersion);

	// DLC unlock: hook license/DLC queries on the interfaces the game
	// resolves (both functions check the version string themselves).
	HookISteamUserLicenseForApp(pInterface, pszVersion);
	HookISteamAppsForDlc(pInterface, pszVersion);

	if (pInterface && pszVersion && strncmp(pszVersion, "SteamUser", 9) == 0 && !g_bUserHooked) {
		LOG_PRINTF("[AppTicket] Game requested %s -> %p\n", pszVersion, pInterface);

		void **vtable = *(void ***)pInterface;

		// Hook GetAuthTicketForWebApi at index 14
		void *pAuthWebFunc = vtable[14];
		if (MH_CreateHook(pAuthWebFunc, (LPVOID)&Hooked_GetAuthTicketForWebApi, (LPVOID *)&Original_GetAuthTicketForWebApi) == MH_OK) {
			MH_EnableHook(pAuthWebFunc);
			LOG_PRINTF("[AppTicket] Hooked GetAuthTicketForWebApi!\n");
		}

		g_bUserHooked = true;
	}
}

typedef void *(__cdecl *SteamInternal_FindOrCreateUserInterface_t)(int hSteamUser, const char *pszVersion);
SteamInternal_FindOrCreateUserInterface_t Original_SteamInternal_FindOrCreateUserInterface = nullptr;

void *__cdecl Hooked_SteamInternal_FindOrCreateUserInterface(int hSteamUser, const char *pszVersion) {
	void *pInterface = Original_SteamInternal_FindOrCreateUserInterface(hSteamUser, pszVersion);
	ProcessInterface(pszVersion, pInterface);
	return pInterface;
}

typedef void *(__cdecl *SteamInternal_CreateInterface_t)(const char *pszVersion);
SteamInternal_CreateInterface_t Original_SteamInternal_CreateInterface = nullptr;

void *__cdecl Hooked_SteamInternal_CreateInterface(const char *pszVersion) {
	void *pInterface = Original_SteamInternal_CreateInterface(pszVersion);
	ProcessInterface(pszVersion, pInterface);
	return pInterface;
}

void HookSteamAPI(HMODULE hSteamApi) {
	static bool bHooked = false;
	if (bHooked)
		return;
	bHooked = true;

	LOG_PRINTF("[AppTicket] Hooking steam_api64.dll at %p...\n", hSteamApi);
	MH_Initialize();

	InstallBLoggedOnFlatHook(hSteamApi);
	InstallDlcUnlockHooks(hSteamApi);

	void *pFlatFuncWeb = (void *)GetProcAddress(hSteamApi, "SteamAPI_ISteamUser_GetAuthTicketForWebApi");
	if (pFlatFuncWeb) {
		if (MH_CreateHook(pFlatFuncWeb, (LPVOID)&Hooked_Flat_GetAuthTicketForWebApi, (LPVOID *)&Original_Flat_GetAuthTicketForWebApi) == MH_OK) {
			MH_EnableHook(pFlatFuncWeb);
		}
	}

	void *pFindUser = (void *)GetProcAddress(hSteamApi, "SteamInternal_FindOrCreateUserInterface");
	if (pFindUser) {
		if (MH_CreateHook(pFindUser, (LPVOID)&Hooked_SteamInternal_FindOrCreateUserInterface, (LPVOID *)&Original_SteamInternal_FindOrCreateUserInterface) == MH_OK) {
			MH_EnableHook(pFindUser);
		}
	}

	void *pCreateUser = (void *)GetProcAddress(hSteamApi, "SteamInternal_CreateInterface");
	if (pCreateUser) {
		if (MH_CreateHook(pCreateUser, (LPVOID)&Hooked_SteamInternal_CreateInterface, (LPVOID *)&Original_SteamInternal_CreateInterface) == MH_OK) {
			MH_EnableHook(pCreateUser);
		}
	}

	void *pRegCall = (void *)GetProcAddress(hSteamApi, "SteamAPI_RegisterCallback");
	if (pRegCall) {
		if (MH_CreateHook(pRegCall, (LPVOID)&Hooked_SteamAPI_RegisterCallback, (LPVOID *)&Original_SteamAPI_RegisterCallback) == MH_OK) {
			MH_EnableHook(pRegCall);
		}
	}

	void *pUnregCall = (void *)GetProcAddress(hSteamApi, "SteamAPI_UnregisterCallback");
	if (pUnregCall) {
		if (MH_CreateHook(pUnregCall, (LPVOID)&Hooked_SteamAPI_UnregisterCallback, (LPVOID *)&Original_SteamAPI_UnregisterCallback) == MH_OK) {
			MH_EnableHook(pUnregCall);
		}
	}

	void *pManualDispatch = (void *)GetProcAddress(hSteamApi, "SteamAPI_ManualDispatch_GetNextCallback");
	if (pManualDispatch) {
		if (MH_CreateHook(pManualDispatch, (LPVOID)&Hooked_SteamAPI_ManualDispatch_GetNextCallback, (LPVOID *)&Original_SteamAPI_ManualDispatch_GetNextCallback) == MH_OK) {
			MH_EnableHook(pManualDispatch);
			LOG_PRINTF("[AppTicket] Hooked SteamAPI_ManualDispatch_GetNextCallback!\n");
		}
	}

	LOG_PRINTF("[AppTicket] Hooks successfully installed!\n");
}

typedef HMODULE(WINAPI *LoadLibraryW_t)(LPCWSTR lpLibFileName);
LoadLibraryW_t Original_LoadLibraryW = nullptr;

HMODULE WINAPI Hooked_LoadLibraryW(LPCWSTR lpLibFileName) {
	HMODULE hMod = Original_LoadLibraryW(lpLibFileName);
	if (hMod && lpLibFileName && (wcsstr(lpLibFileName, L"steam_api64.dll") || wcsstr(lpLibFileName, L"steam_api.dll"))) {
		HookSteamAPI(hMod);
	}
	return hMod;
}

typedef HMODULE(WINAPI *LoadLibraryExW_t)(LPCWSTR lpLibFileName, HANDLE hFile, DWORD dwFlags);
LoadLibraryExW_t Original_LoadLibraryExW = nullptr;

HMODULE WINAPI Hooked_LoadLibraryExW(LPCWSTR lpLibFileName, HANDLE hFile, DWORD dwFlags) {
	HMODULE hMod = Original_LoadLibraryExW(lpLibFileName, hFile, dwFlags);
	if (hMod && lpLibFileName && (wcsstr(lpLibFileName, L"steam_api64.dll") || wcsstr(lpLibFileName, L"steam_api.dll"))) {
		HookSteamAPI(hMod);
	}
	return hMod;
}

void InitAppTicketHook() {
	HMODULE hSteamApi = GetModuleHandleW(L"steam_api64.dll");
	if (!hSteamApi)
		hSteamApi = GetModuleHandleW(L"steam_api.dll");

	if (hSteamApi) {
		HookSteamAPI(hSteamApi);
	} else {
		MH_CreateHookApi(L"kernel32.dll", "LoadLibraryW", (LPVOID)&Hooked_LoadLibraryW, (LPVOID *)&Original_LoadLibraryW);
		MH_CreateHookApi(L"kernel32.dll", "LoadLibraryExW", (LPVOID)&Hooked_LoadLibraryExW, (LPVOID *)&Original_LoadLibraryExW);
		MH_EnableHook(MH_ALL_HOOKS);
	}
}
