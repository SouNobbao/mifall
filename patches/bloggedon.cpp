#include "bloggedon.h"
#include "../external/minhook/include/MinHook.h"
#include "logger.h"
#include <stdint.h>
#include <string.h>
#include <windows.h>

static int ResolveBLoggedOnSlot(const char *pszVersion) {
	if (!pszVersion || strncmp(pszVersion, "SteamUser", 9) != 0)
		return -1;

	const char *p = pszVersion + 9;
	int ver = 0;
	while (*p >= '0' && *p <= '9') {
		ver = ver * 10 + (*p - '0');
		++p;
	}

	if (ver >= 8)
		return 1;
	if (ver >= 5)
		return 3;
	if (ver >= 1)
		return 4;
	return 1;
}

typedef bool(__fastcall *ISteamUser_BLoggedOn_t)(void *pThis);
ISteamUser_BLoggedOn_t Original_ISteamUser_BLoggedOn = nullptr;

static bool __fastcall Hooked_ISteamUser_BLoggedOn(void *pThis) {
	LOG_PRINTF("[BLoggedOn] ISteamUser::BLoggedOn -> true\n");
	return true;
}

void HookISteamUserForBLoggedOn(void *pInterface, const char *pszVersion) {
	if (!pInterface)
		return;

	int slot = ResolveBLoggedOnSlot(pszVersion);
	if (slot < 0)
		return;

	void **vtable = *(void ***)pInterface;
	if (!vtable || slot >= 32)
		return;

	void *target = vtable[slot];
	if (!target)
		return;

	MH_STATUS status = MH_CreateHook(target, (LPVOID)&Hooked_ISteamUser_BLoggedOn,
									  (LPVOID *)&Original_ISteamUser_BLoggedOn);
	if (status == MH_OK) {
		MH_EnableHook(target);
		LOG_PRINTF("[BLoggedOn] Hooked ISteamUser::BLoggedOn (%s) slot [%d] @ %p\n",
				  pszVersion, slot, target);
	} else if (status == MH_ERROR_ALREADY_CREATED) {
		LOG_PRINTF("[BLoggedOn] ISteamUser::BLoggedOn (%s) already hooked\n",
				  pszVersion);
	} else {
		LOG_PRINTF("[BLoggedOn] Failed to hook ISteamUser::BLoggedOn (%s): %s\n",
				  pszVersion, MH_StatusToString(status));
	}
}

typedef bool(__fastcall *Flat_BLoggedOn_t)(void *hSteamUser);
Flat_BLoggedOn_t Original_Flat_BLoggedOn = nullptr;

static bool __fastcall Hooked_Flat_BLoggedOn(void *hSteamUser) {
	LOG_PRINTF("[BLoggedOn] SteamAPI_ISteamUser_BLoggedOn -> true\n");
	return true;
}

void InstallBLoggedOnFlatHook(HMODULE hSteamApi) {
	if (!hSteamApi)
		return;

	void *target = (void *)GetProcAddress(hSteamApi, "SteamAPI_ISteamUser_BLoggedOn");
	if (!target) {
		LOG_PRINTF("[BLoggedOn] SteamAPI_ISteamUser_BLoggedOn export not found\n");
		return;
	}

	MH_STATUS status = MH_CreateHook(target, (LPVOID)&Hooked_Flat_BLoggedOn,
									  (LPVOID *)&Original_Flat_BLoggedOn);
	if (status == MH_OK) {
		MH_EnableHook(target);
		LOG_PRINTF("[BLoggedOn] Hooked SteamAPI_ISteamUser_BLoggedOn @ %p\n", target);
	} else if (status == MH_ERROR_ALREADY_CREATED) {
		LOG_PRINTF("[BLoggedOn] SteamAPI_ISteamUser_BLoggedOn already hooked\n");
	} else {
		LOG_PRINTF("[BLoggedOn] Failed to hook SteamAPI_ISteamUser_BLoggedOn: %s\n",
				  MH_StatusToString(status));
	}
}