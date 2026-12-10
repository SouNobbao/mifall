@echo off
echo Generating CMake build files using clang++...
cmake -B build -G "MinGW Makefiles" -DCMAKE_C_COMPILER=clang -DCMAKE_CXX_COMPILER=clang++

if %errorlevel% neq 0 (
    echo CMake generation failed!
    exit /b %errorlevel%
)

echo.
echo Compiling eos-hooks.dll via CMake...
cmake --build build --config Release -j %NUMBER_OF_PROCESSORS%

if %errorlevel% neq 0 (
    echo Build failed!
    exit /b %errorlevel%
)

echo.
echo Packing patches.dll and winmm.dll with UPX...
upx --best --lzma build\patches.dll build\winmm.dll

echo.
echo Compiling Go Server (Garble + UPX)...
cd server
go build -buildmode=c-shared -trimpath -ldflags="-s -w" -o server.dll .
if %errorlevel% neq 0 (
    echo Go Server Build failed!
    cd ..
    exit /b %errorlevel%
)

echo Packing server.dll with UPX...
upx --best --lzma server.dll
cd ..

echo Copying server.dll to build directory...
copy /Y "server\server.dll" "build\server.dll" >nul

if %errorlevel% neq 0 (
    echo Failed to copy server.dll!
    exit /b %errorlevel%
)

echo.
echo All builds succeeded!
