#include "network.h"
#include "../external/minhook/include/MinHook.h"
#include "logger.h"
#include <fstream>
#include <string>

#include <winsock2.h>
#include <ws2tcpip.h>
#pragma comment(lib, "ws2_32.lib")

#include <winhttp.h>
#pragma comment(lib, "winhttp.lib")

#include <mutex>
#include <unordered_map>


static std::unordered_map<HINTERNET, std::string> g_ConnectHostMap;
static std::unordered_map<HINTERNET, std::string> g_RequestHostMap;
static std::mutex g_MapMutex;

#define SECURITY_WIN32
#include <security.h>
#include <sspi.h>
#pragma comment(lib, "Secur32.lib")

#include <wincrypt.h>
#include <windows.h>
#pragma comment(lib, "Crypt32.lib")
typedef int(WSAAPI *getaddrinfo_t)(PCSTR pNodeName, PCSTR pServiceName,
								   const ADDRINFOA *pHints,
								   PADDRINFOA *ppResult);
getaddrinfo_t Original_getaddrinfo = nullptr;

bool IsGameDomain(const std::string &s) {
	if (s.find("ioi-cloud.com") != std::string::npos)
		return true;
	if (s.find("ioi-cloud.net") != std::string::npos)
		return true;
	if (s.find("blob.core.windows.net") != std::string::npos)
		return true;
	return false;
}

int WSAAPI Hooked_getaddrinfo(PCSTR pNodeName, PCSTR pServiceName,
							  const ADDRINFOA *pHints, PADDRINFOA *ppResult) {
	if (pNodeName) {
		std::string s(pNodeName);
		Log("NETWORK: getaddrinfo resolving domain: " + s);

		if (IsGameDomain(s)) {
			Log("NETWORK: Redirecting getaddrinfo to magic IP 127.13.37.1");
			return Original_getaddrinfo("127.13.37.1", pServiceName, pHints, ppResult);
		}
	}
	return Original_getaddrinfo(pNodeName, pServiceName, pHints, ppResult);
}

typedef int(WSAAPI *connect_t)(SOCKET s, const struct sockaddr *name, int namelen);
connect_t Original_connect = nullptr;

std::string GetDllDir() {
	char dllPath[MAX_PATH];
	HMODULE hModule = NULL;
	GetModuleHandleExA(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS |
						   GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
					   (LPCSTR)&GetDllDir, &hModule);
	GetModuleFileNameA(hModule, dllPath, MAX_PATH);
	std::string dllDir = dllPath;
	size_t lastSlash = dllDir.find_last_of("\\/");
	if (lastSlash != std::string::npos) {
		dllDir = dllDir.substr(0, lastSlash);
	}
	return dllDir;
}

USHORT GetServerPort() {
	static const USHORT port = [] {
		std::ifstream portFile(GetDllDir() + "\\port.txt");
		std::string portStr;
		if (portFile.is_open() && std::getline(portFile, portStr)) {
			try {
				uint16_t p = (uint16_t)std::stoi(portStr);
				if (p != 0)
					return (USHORT)p;
			} catch (...) {
			}
		}
		return (USHORT)7777;
	}();
	return port;
}

int WSAAPI Hooked_connect(SOCKET s, const struct sockaddr *name, int namelen) {
	if (name && name->sa_family == AF_INET) {
		struct sockaddr_in *addr = (struct sockaddr_in *)name;

		if (ntohl(addr->sin_addr.s_addr) == 0x7F0D2501) {
			USHORT newPort = GetServerPort();
			Log("NETWORK: connect() rewriting magic IP 127.13.37.1 -> 127.0.0.1:" + std::to_string(newPort));
			struct sockaddr_in modified = *addr;
			modified.sin_port = htons(newPort);
			modified.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
			return Original_connect(s, (struct sockaddr *)&modified, namelen);
		}
	}
	return Original_connect(s, name, namelen);
}

typedef HINTERNET(WINAPI *WinHttpConnect_t)(HINTERNET, LPCWSTR, INTERNET_PORT,
											DWORD);
WinHttpConnect_t Original_WinHttpConnect = nullptr;

HINTERNET WINAPI Hooked_WinHttpConnect(HINTERNET hSession, LPCWSTR pswzServerName,
									   INTERNET_PORT nServerPort, DWORD dwReserved) {
	std::string originalHost;
	std::wstring redirectName = pswzServerName ? pswzServerName : L"";

	if (pswzServerName) {
		std::wstring ws(pswzServerName);
		originalHost = std::string(ws.begin(), ws.end());
		Log("NETWORK: WinHttpConnect to " + originalHost + ":" + std::to_string(nServerPort));

		if (IsGameDomain(originalHost)) {
			std::string serverIp = "127.0.0.1";

			USHORT newPort = GetServerPort();
			Log("NETWORK: Redirecting " + originalHost + " -> " + serverIp + ":" + std::to_string(newPort));
			redirectName = std::wstring(serverIp.begin(), serverIp.end());
			nServerPort = newPort;
		}
	}

	HINTERNET hConnect = Original_WinHttpConnect(hSession, redirectName.c_str(), nServerPort, dwReserved);

	if (hConnect && IsGameDomain(originalHost)) {
		std::lock_guard<std::mutex> lock(g_MapMutex);
		g_ConnectHostMap[hConnect] = originalHost;
	}
	return hConnect;
}

typedef HINTERNET(WINAPI *WinHttpOpenRequest_t)(HINTERNET, LPCWSTR, LPCWSTR,
												LPCWSTR, LPCWSTR, LPCWSTR *,
												DWORD);
WinHttpOpenRequest_t Original_WinHttpOpenRequest = nullptr;

HINTERNET WINAPI Hooked_WinHttpOpenRequest(HINTERNET hConnect, LPCWSTR pwszVerb,
										   LPCWSTR pwszObjectName, LPCWSTR pwszVersion,
										   LPCWSTR pwszReferrer, LPCWSTR *ppwszAcceptTypes,
										   DWORD dwFlags) {
	bool redirected;
	{
		std::lock_guard<std::mutex> lock(g_MapMutex);
		redirected = g_ConnectHostMap.count(hConnect) != 0;
	}
	if (redirected)
		dwFlags &= ~WINHTTP_FLAG_SECURE;

	HINTERNET hReq = Original_WinHttpOpenRequest(hConnect, pwszVerb, pwszObjectName,
												 pwszVersion, pwszReferrer,
												 ppwszAcceptTypes, dwFlags);
	if (hReq) {
		std::lock_guard<std::mutex> lock(g_MapMutex);
		auto it = g_ConnectHostMap.find(hConnect);
		if (it != g_ConnectHostMap.end())
			g_RequestHostMap[hReq] = it->second;
	}
	return hReq;
}

typedef BOOL(WINAPI *WinHttpSendRequest_t)(HINTERNET, LPCWSTR, DWORD, LPVOID, DWORD, DWORD, DWORD_PTR);
WinHttpSendRequest_t Original_WinHttpSendRequest = nullptr;

BOOL WINAPI Hooked_WinHttpSendRequest(HINTERNET hRequest, LPCWSTR pwszHeaders,
									  DWORD dwHeadersLength, LPVOID lpOptional,
									  DWORD dwOptionalLength, DWORD dwTotalLength,
									  DWORD_PTR dwContext) {
	std::wstring extraHeaders;
	{
		std::lock_guard<std::mutex> lock(g_MapMutex);
		auto it = g_RequestHostMap.find(hRequest);
		if (it != g_RequestHostMap.end()) {
			std::wstring whost(it->second.begin(), it->second.end());
			extraHeaders = L"X-Forwarded-Host: " + whost + L"\r\n";
		}
	}

	if (pwszHeaders && dwHeadersLength != 0)
		extraHeaders += std::wstring(pwszHeaders, dwHeadersLength == (DWORD)-1
													  ? wcslen(pwszHeaders)
													  : dwHeadersLength);

	const wchar_t *finalHeaders = extraHeaders.empty() ? pwszHeaders : extraHeaders.c_str();
	DWORD finalLen = extraHeaders.empty() ? dwHeadersLength : (DWORD)-1;

	return Original_WinHttpSendRequest(hRequest, finalHeaders, finalLen,
									   lpOptional, dwOptionalLength, dwTotalLength, dwContext);
}

void HookNetwork() {
	HMODULE ws2_32 = LoadLibraryA("ws2_32.dll");
	if (ws2_32) {
		void *pGetAddrInfo = (void *)GetProcAddress(ws2_32, "getaddrinfo");
		if (pGetAddrInfo && MH_CreateHook(pGetAddrInfo, (LPVOID)&Hooked_getaddrinfo,
										  (LPVOID *)&Original_getaddrinfo) == MH_OK)
			MH_EnableHook(pGetAddrInfo), Log("Hooked ws2_32.dll getaddrinfo.");

		void *pConnect = (void *)GetProcAddress(ws2_32, "connect");
		if (pConnect && MH_CreateHook(pConnect, (LPVOID)&Hooked_connect,
									  (LPVOID *)&Original_connect) == MH_OK)
			MH_EnableHook(pConnect), Log("Hooked ws2_32.dll connect.");
	}

	HMODULE winhttp = LoadLibraryA("winhttp.dll");
	if (winhttp) {
		void *pWHConn = (void *)GetProcAddress(winhttp, "WinHttpConnect");
		if (pWHConn && MH_CreateHook(pWHConn, (LPVOID)&Hooked_WinHttpConnect,
									 (LPVOID *)&Original_WinHttpConnect) == MH_OK)
			MH_EnableHook(pWHConn), Log("Hooked winhttp.dll WinHttpConnect.");

		void *pWHOpenReq = (void *)GetProcAddress(winhttp, "WinHttpOpenRequest");
		if (pWHOpenReq &&
			MH_CreateHook(pWHOpenReq, (LPVOID)&Hooked_WinHttpOpenRequest,
						  (LPVOID *)&Original_WinHttpOpenRequest) == MH_OK)
			MH_EnableHook(pWHOpenReq), Log("Hooked winhttp.dll WinHttpOpenRequest.");

		void *pWHSendReq = (void *)GetProcAddress(winhttp, "WinHttpSendRequest");
		if (pWHSendReq &&
			MH_CreateHook(pWHSendReq, (LPVOID)&Hooked_WinHttpSendRequest,
						  (LPVOID *)&Original_WinHttpSendRequest) == MH_OK)
			MH_EnableHook(pWHSendReq), Log("Hooked winhttp.dll WinHttpSendRequest.");
	}
}
