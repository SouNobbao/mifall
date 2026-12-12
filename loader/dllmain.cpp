#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif

#include <algorithm>
#include <cctype>
#include <fstream>
#include <string>
#include <vector>
#include <windows.h>

namespace {

using InitFunc = void (*)();

std::string ToLower(std::string s) {
    std::transform(s.begin(), s.end(), s.begin(),
                   [](unsigned char c) { return static_cast<char>(std::tolower(c)); });
    return s;
}

std::string Trim(std::string s) {
    constexpr const char *kWhitespace = " \n\r\t";
    size_t first = s.find_first_not_of(kWhitespace);
    if (first == std::string::npos) {
        return {};
    }
    size_t last = s.find_last_not_of(kWhitespace);
    return s.substr(first, last - first + 1);
}

std::string GetModulePath(HMODULE module) {
    char path[MAX_PATH] = {};
    DWORD len = GetModuleFileNameA(module, path, MAX_PATH);
    return std::string(path, len);
}

DWORD WINAPI CallInitThread(LPVOID lpParam) {
    if (auto init = reinterpret_cast<InitFunc>(lpParam)) {
        init();
    }
    return 0;
}

}

BOOL WINAPI DllMain(HINSTANCE hinstance, DWORD reason, LPVOID /*lpvReserved*/) {
    if (reason != DLL_PROCESS_ATTACH) {
        return TRUE;
    }

    DisableThreadLibraryCalls(hinstance);

    std::string exeName = GetModulePath(nullptr);
    if (size_t pos = exeName.find_last_of("\\/"); pos != std::string::npos) {
        exeName = exeName.substr(pos + 1);
    }

    std::string dllDir = GetModulePath(hinstance);
    if (size_t pos = dllDir.find_last_of("\\/"); pos != std::string::npos) {
        dllDir.resize(pos);
    }

    std::string listPath = dllDir + "\\dll_list.txt";
    std::ifstream infile(listPath);
    if (!infile.is_open()) {
        std::ofstream outfile(listPath);
        if (outfile.is_open()) {
            outfile << "# mygame.exe = .exe whitelist\n";
            outfile << "# epic.dll = .dll to inject\n";
        }
        return TRUE;
    }

    std::vector<std::string> exeWhitelist;
    std::vector<std::string> dllsToInject;

    std::string line;
    while (std::getline(infile, line)) {
        line = Trim(std::move(line));
        if (line.empty() || line[0] == ';' || line[0] == '#') {
            continue;
        }

        if (line.size() >= 4 && ToLower(line.substr(line.size() - 4)) == ".exe") {
            exeWhitelist.push_back(ToLower(std::move(line)));
        } else {
            dllsToInject.push_back(std::move(line));
        }
    }

    if (!exeWhitelist.empty()) {
        std::string lowerExeName = ToLower(exeName);
        if (std::find(exeWhitelist.begin(), exeWhitelist.end(), lowerExeName) == exeWhitelist.end()) {
            return TRUE;
        }
    }

    for (const auto &entry : dllsToInject) {
        std::string dllName = entry;
        std::string funcName;
        if (size_t colonPos = entry.find(':'); colonPos != std::string::npos) {
            dllName = entry.substr(0, colonPos);
            funcName = entry.substr(colonPos + 1);
        }

        HMODULE hMod = LoadLibraryA(dllName.c_str());
        if (hMod && !funcName.empty()) {
            auto init = reinterpret_cast<InitFunc>(GetProcAddress(hMod, funcName.c_str()));
            if (init) {
                if (HANDLE hThread = CreateThread(nullptr, 0, CallInitThread,
                                                  reinterpret_cast<LPVOID>(init), 0, nullptr)) {
                    CloseHandle(hThread);
                }
            }
        }
    }

    return TRUE;
}