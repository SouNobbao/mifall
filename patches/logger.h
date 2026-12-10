#pragma once

#include <fstream>
#include <iostream>
#include <mutex>
#include <string>
#include <windows.h>

// #define ENABLE_LOGGING

#ifdef ENABLE_LOGGING
#include <fstream>
#include <iostream>
#include <mutex>
#include <stdio.h>
#include <string>
#include <windows.h>


extern std::mutex g_logMutex;
extern void LogInternal(const std::string &message);

#define Log(msg) LogInternal(msg)
#define LOG_PRINTF(...) printf(__VA_ARGS__)

#else

#define Log(msg) (void)0
#define LOG_PRINTF(...) (void)0

#endif
