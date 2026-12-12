#include "../external/minhook/include/MinHook.h"
#include "network.h"
#include <windows.h>

#include <algorithm>
#include <cctype>
#include <fstream>
#include <iterator>
#include <string>

extern void InitAppTicketHook();

// Same file and matching rule as server/config.go.
static bool IsPassthrough() {
	char path[MAX_PATH] = {};
	DWORD len = GetModuleFileNameA(nullptr, path, MAX_PATH);
	if (len == 0 || len >= MAX_PATH) return false;
	std::string ini(path, len);
	ini.resize(ini.find_last_of("\\/") + 1);

	std::ifstream file(ini + "server.ini");
	std::string content((std::istreambuf_iterator<char>(file)), std::istreambuf_iterator<char>());
	std::transform(content.begin(), content.end(), content.begin(),
				   [](unsigned char c) { return static_cast<char>(std::tolower(c)); });
	return content.find("passthrough=true") != std::string::npos;
}

void Run() {
	HookNetwork();
	// The real server must see the real Steam account and DLC.
	if (!IsPassthrough()) InitAppTicketHook();
}

extern "C" BOOL WINAPI DllMain(HINSTANCE hinstance, DWORD reason, LPVOID lpvReserved) {
	if (reason == DLL_PROCESS_ATTACH) {
		DisableThreadLibraryCalls(hinstance);

		if (MH_Initialize() != MH_OK) {
			return FALSE;
		}

		HANDLE thread = CreateThread(nullptr, 0, (LPTHREAD_START_ROUTINE)Run, nullptr, 0, nullptr);
		if (thread) {
			SetThreadPriority(thread, THREAD_PRIORITY_HIGHEST);
			CloseHandle(thread);
		}
	}
	if (reason == DLL_PROCESS_DETACH) {
		MH_Uninitialize();
	}
	return TRUE;
}
