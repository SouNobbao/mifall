#pragma once

#include <windows.h>

void HookISteamAppsForDlc(void *pInterface, const char *pszVersion);

void HookISteamUserLicenseForApp(void *pInterface, const char *pszVersion);

void InstallDlcUnlockHooks(HMODULE hSteamApi);
