#include "network.h"

#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif

#include <winsock2.h>
#include <ws2tcpip.h>
#include <windows.h>
#include <winhttp.h>

#include <algorithm>
#include <array>
#include <cctype>
#include <cstdint>
#include <fstream>
#include <mutex>
#include <string>
#include <string_view>
#include <unordered_map>
#include <utility>

#include "../external/minhook/include/MinHook.h"
#include "logger.h"

#pragma comment(lib, "ws2_32.lib")
#pragma comment(lib, "winhttp.lib")

namespace {

constexpr const char *kMagicIpStr = "127.13.37.1";
constexpr uint32_t kMagicIpHostOrder = 0x7F0D2501u;
constexpr const wchar_t *kLoopbackHostW = L"127.0.0.1";
constexpr USHORT kDefaultPort = 7777;

constexpr std::array<std::string_view, 3> kGameDomains = {
    "ioi-cloud.com",
    "ioi-cloud.net",
    "blob.core.windows.net",
};


std::unordered_map<HINTERNET, std::string> g_connectHosts;
std::unordered_map<HINTERNET, std::string> g_requestHosts;
std::mutex g_mapMutex;

decltype(&::getaddrinfo) Original_getaddrinfo = nullptr;
decltype(&::connect) Original_connect = nullptr;
decltype(&::WinHttpConnect) Original_WinHttpConnect = nullptr;
decltype(&::WinHttpOpenRequest) Original_WinHttpOpenRequest = nullptr;
decltype(&::WinHttpSendRequest) Original_WinHttpSendRequest = nullptr;
decltype(&::WinHttpCloseHandle) Original_WinHttpCloseHandle = nullptr;

std::string WideToUtf8(const wchar_t *wide) {
    if (!wide || !*wide) {
        return {};
    }
    int size = WideCharToMultiByte(CP_UTF8, 0, wide, -1, nullptr, 0, nullptr, nullptr);
    if (size <= 1) {
        return {};
    }
    std::string out(static_cast<size_t>(size - 1), '\0');
    WideCharToMultiByte(CP_UTF8, 0, wide, -1, out.data(), size, nullptr, nullptr);
    return out;
}

std::wstring Utf8ToWide(std::string_view utf8) {
    if (utf8.empty()) {
        return {};
    }
    int size = MultiByteToWideChar(CP_UTF8, 0, utf8.data(),
                                   static_cast<int>(utf8.size()), nullptr, 0);
    if (size <= 0) {
        return {};
    }
    std::wstring out(static_cast<size_t>(size), L'\0');
    MultiByteToWideChar(CP_UTF8, 0, utf8.data(),
                        static_cast<int>(utf8.size()), out.data(), size);
    return out;
}

bool IsGameDomain(std::string_view host) {
    std::string lower(host);
    std::transform(lower.begin(), lower.end(), lower.begin(),
                   [](unsigned char c) { return static_cast<char>(std::tolower(c)); });

    return std::any_of(kGameDomains.begin(), kGameDomains.end(),
                       [&](std::string_view domain) {
                           return lower.find(domain) != std::string::npos;
                       });
}

std::string LookupHost(const std::unordered_map<HINTERNET, std::string> &hosts,
                       HINTERNET handle) {
    std::lock_guard<std::mutex> lock(g_mapMutex);
    auto it = hosts.find(handle);
    return it != hosts.end() ? it->second : std::string{};
}

std::string GetDllDir() {
    char dllPath[MAX_PATH] = {};
    HMODULE hModule = nullptr;

    if (!GetModuleHandleExA(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS |
                                GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
                            reinterpret_cast<LPCSTR>(&GetDllDir), &hModule)) {
        return {};
    }

    DWORD len = GetModuleFileNameA(hModule, dllPath, MAX_PATH);
    if (len == 0 || len >= MAX_PATH) {
        return {};
    }

    std::string dir(dllPath, len);
    if (size_t lastSlash = dir.find_last_of("\\/"); lastSlash != std::string::npos) {
        dir.resize(lastSlash);
    }
    return dir;
}

USHORT GetServerPort() {
    static const USHORT port = []() -> USHORT {
        std::string dir = GetDllDir();

        if (dir.empty()) {
            return kDefaultPort;
        }

        std::ifstream portFile(dir + "\\port.txt");
        std::string portStr;
        if (portFile && std::getline(portFile, portStr)) {
            try {
                int parsed = std::stoi(portStr);
                if (parsed > 0 && parsed <= 65535) {
                    return static_cast<USHORT>(parsed);
                }
            } catch (...) {
            }
        }
        return kDefaultPort;
    }();

    return port;
}

int WSAAPI Hooked_getaddrinfo(PCSTR pNodeName, PCSTR pServiceName,
                              const ADDRINFOA *pHints, PADDRINFOA *ppResult) {
    if (pNodeName) {
        std::string_view host(pNodeName);
        Log("NETWORK: getaddrinfo resolving domain: " + std::string(host));

        if (IsGameDomain(host)) {
            Log("NETWORK: Redirecting getaddrinfo to magic IP " + std::string(kMagicIpStr));
            return Original_getaddrinfo(kMagicIpStr, pServiceName, pHints, ppResult);
        }
    }
    return Original_getaddrinfo(pNodeName, pServiceName, pHints, ppResult);
}

int WSAAPI Hooked_connect(SOCKET s, const sockaddr *name, int namelen) {
    if (name && namelen >= static_cast<int>(sizeof(sockaddr_in)) &&
        name->sa_family == AF_INET) {
        const auto *addr = reinterpret_cast<const sockaddr_in *>(name);

        if (ntohl(addr->sin_addr.s_addr) == kMagicIpHostOrder) {
            USHORT newPort = GetServerPort();
            Log("NETWORK: connect() rewriting magic IP " + std::string(kMagicIpStr) +
                " -> 127.0.0.1:" + std::to_string(newPort));

            sockaddr_in modified = *addr;
            modified.sin_port = htons(newPort);
            modified.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
            return Original_connect(s, reinterpret_cast<const sockaddr *>(&modified), namelen);
        }
    }
    return Original_connect(s, name, namelen);
}

HINTERNET WINAPI Hooked_WinHttpConnect(HINTERNET hSession, LPCWSTR pswzServerName,
                                       INTERNET_PORT nServerPort, DWORD dwReserved) {
    std::string originalHost;
    bool redirected = false;
    LPCWSTR targetServer = pswzServerName;

    if (pswzServerName) {
        originalHost = WideToUtf8(pswzServerName);
        Log("NETWORK: WinHttpConnect to " + originalHost + ":" + std::to_string(nServerPort));

        if (IsGameDomain(originalHost)) {
            redirected = true;
            USHORT newPort = GetServerPort();
            Log("NETWORK: Redirecting " + originalHost + " -> 127.0.0.1:" + std::to_string(newPort));
            targetServer = kLoopbackHostW;
            nServerPort = newPort;
        }
    }

    HINTERNET hConnect = Original_WinHttpConnect(hSession, targetServer, nServerPort, dwReserved);
    if (hConnect && redirected) {
        std::lock_guard<std::mutex> lock(g_mapMutex);
        g_connectHosts[hConnect] = std::move(originalHost);
    }
    return hConnect;
}

HINTERNET WINAPI Hooked_WinHttpOpenRequest(HINTERNET hConnect, LPCWSTR pwszVerb,
                                           LPCWSTR pwszObjectName, LPCWSTR pwszVersion,
                                           LPCWSTR pwszReferrer, LPCWSTR *ppwszAcceptTypes,
                                           DWORD dwFlags) {
    std::string originalHost = LookupHost(g_connectHosts, hConnect);

    if (!originalHost.empty()) {
        dwFlags &= ~WINHTTP_FLAG_SECURE;
    }

    HINTERNET hReq = Original_WinHttpOpenRequest(hConnect, pwszVerb, pwszObjectName,
                                                 pwszVersion, pwszReferrer,
                                                 ppwszAcceptTypes, dwFlags);
    if (hReq && !originalHost.empty()) {
        std::lock_guard<std::mutex> lock(g_mapMutex);
        g_requestHosts[hReq] = std::move(originalHost);
    }
    return hReq;
}

BOOL WINAPI Hooked_WinHttpSendRequest(HINTERNET hRequest, LPCWSTR pwszHeaders,
                                      DWORD dwHeadersLength, LPVOID lpOptional,
                                      DWORD dwOptionalLength, DWORD dwTotalLength,
                                      DWORD_PTR dwContext) {
    std::string originalHost = LookupHost(g_requestHosts, hRequest);

    if (originalHost.empty()) {
        return Original_WinHttpSendRequest(hRequest, pwszHeaders, dwHeadersLength,
                                           lpOptional, dwOptionalLength, dwTotalLength,
                                           dwContext);
    }

    std::wstring headers = L"X-Forwarded-Host: " + Utf8ToWide(originalHost) + L"\r\n";
    if (pwszHeaders && dwHeadersLength != 0) {
        if (dwHeadersLength == static_cast<DWORD>(-1)) {
            headers += pwszHeaders;
        } else {
            headers.append(pwszHeaders, dwHeadersLength);
        }
    }

    return Original_WinHttpSendRequest(hRequest, headers.c_str(), static_cast<DWORD>(-1),
                                       lpOptional, dwOptionalLength, dwTotalLength,
                                       dwContext);
}

BOOL WINAPI Hooked_WinHttpCloseHandle(HINTERNET hInternet) {
    if (hInternet) {
        std::lock_guard<std::mutex> lock(g_mapMutex);
        g_connectHosts.erase(hInternet);
        g_requestHosts.erase(hInternet);
    }
    return Original_WinHttpCloseHandle(hInternet);
}

template <typename T>
void InstallHook(HMODULE module, const char *moduleName, const char *funcName,
                 T detour, T *original) {
    void *target = reinterpret_cast<void *>(GetProcAddress(module, funcName));
    if (!target) {
        Log(std::string("Failed to resolve ") + moduleName + " " + funcName + ".");
        return;
    }

    if (MH_CreateHook(target, reinterpret_cast<LPVOID>(detour),
                      reinterpret_cast<LPVOID *>(original)) != MH_OK) {
        Log(std::string("Failed to create hook for ") + moduleName + " " + funcName + ".");
        return;
    }

    if (MH_EnableHook(target) != MH_OK) {
        Log(std::string("Failed to enable hook for ") + moduleName + " " + funcName + ".");
        return;
    }

    Log(std::string("Hooked ") + moduleName + " " + funcName + ".");
}

}

void HookNetwork() {
    if (HMODULE ws2 = LoadLibraryA("ws2_32.dll")) {
        InstallHook(ws2, "ws2_32.dll", "getaddrinfo", &Hooked_getaddrinfo, &Original_getaddrinfo);
        InstallHook(ws2, "ws2_32.dll", "connect", &Hooked_connect, &Original_connect);
    }

    if (HMODULE winhttp = LoadLibraryA("winhttp.dll")) {
        InstallHook(winhttp, "winhttp.dll", "WinHttpConnect", &Hooked_WinHttpConnect, &Original_WinHttpConnect);
        InstallHook(winhttp, "winhttp.dll", "WinHttpOpenRequest", &Hooked_WinHttpOpenRequest, &Original_WinHttpOpenRequest);
        InstallHook(winhttp, "winhttp.dll", "WinHttpSendRequest", &Hooked_WinHttpSendRequest, &Original_WinHttpSendRequest);
        InstallHook(winhttp, "winhttp.dll", "WinHttpCloseHandle", &Hooked_WinHttpCloseHandle, &Original_WinHttpCloseHandle);
    }
}