#include "logger.h"

#ifdef ENABLE_LOGGING
std::mutex g_logMutex;

void LogInternal(const std::string &message) {
	std::lock_guard<std::mutex> lock(g_logMutex);
	static bool firstLog = true;
	std::ios_base::openmode mode = std::ios_base::out | std::ios_base::app;
	if (firstLog) {
		mode = std::ios_base::out | std::ios_base::trunc;
		firstLog = false;

		if (GetConsoleWindow() == NULL) {
			AllocConsole();
		}
		FILE *dummy;
		freopen_s(&dummy, "CONOUT$", "w", stdout);
	}
	std::cout << "[007(patcher)] " << message << "\n";
	std::ofstream outfile("patcher.log", mode);
	if (outfile.is_open()) {
		outfile << "[007(patcher)] " << message << "\n";
	}
}
#endif
