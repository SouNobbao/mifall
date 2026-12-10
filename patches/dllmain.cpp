#include "../external/minhook/include/MinHook.h"
#include "network.h"
#include <windows.h>

extern void InitAppTicketHook();

void Run() {
	HookNetwork();
	InitAppTicketHook();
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
