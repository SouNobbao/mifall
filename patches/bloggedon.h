#pragma once

#include <windows.h>

void HookISteamUserForBLoggedOn(void *pInterface, const char *pszVersion);

void InstallBLoggedOnFlatHook(HMODULE hSteamApi);