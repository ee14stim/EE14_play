@echo off
setlocal

REM ============================================================================
REM compile.bat  -  Cross-platform compile script for ee14play
REM
REM Builds native executables for:
REM   - Windows (amd64)
REM   - Linux   (amd64, arm64 [Raspberry Pi 4/5 64-bit], arm [Raspberry Pi 3])
REM   - macOS   (amd64 [Intel], arm64 [Apple Silicon])
REM
REM Prerequisites:
REM   - Go toolchain installed and on PATH (go 1.20+)
REM   - Run from the executables/ folder or pass the project root as arg #1
REM ============================================================================

:: ---- resolve project root ---------------------------------------------------
if "%~1"=="" (
    set "PROJECT_ROOT=%~dp0.."
) else (
    set "PROJECT_ROOT=%~1"
)

pushd "%PROJECT_ROOT%" >nul
if errorlevel 1 (
    echo ERROR: Cannot cd to project root: %PROJECT_ROOT%
    exit /b 1
)
set "PROJECT_ROOT=%CD%"
popd >nul

set "OUT_ROOT=%~dp0"

where go.exe >nul 2>nul
if errorlevel 1 (
    echo ERROR: Go is not installed or not on PATH.
    exit /b 1
)

:: ---- create output directories ---------------------------------------------
mkdir "%OUT_ROOT%windows\amd64"  >nul 2>&1
mkdir "%OUT_ROOT%linux\amd64"    >nul 2>&1
mkdir "%OUT_ROOT%linux\arm64"    >nul 2>&1
mkdir "%OUT_ROOT%linux\arm"      >nul 2>&1
mkdir "%OUT_ROOT%macos\amd64"    >nul 2>&1
mkdir "%OUT_ROOT%macos\arm64"    >nul 2>&1

:: ---- Windows ----------------------------------------------------------------
echo [1/6] Building Windows amd64 ...
set GOOS=windows
set GOARCH=amd64
pushd "%PROJECT_ROOT%" >nul
go build -o "%OUT_ROOT%windows\amd64\ee14play.exe" .
set "BUILD_ERR=%ERRORLEVEL%"
popd >nul
if %BUILD_ERR% neq 0 goto error

:: ---- Linux ------------------------------------------------------------------
echo [2/6] Building Linux amd64 ...
set GOOS=linux
set GOARCH=amd64
pushd "%PROJECT_ROOT%" >nul
go build -o "%OUT_ROOT%linux\amd64\ee14play" .
set "BUILD_ERR=%ERRORLEVEL%"
popd >nul
if %BUILD_ERR% neq 0 goto error

echo [3/6] Building Linux arm64 (Raspberry Pi 4/5 64-bit) ...
set GOOS=linux
set GOARCH=arm64
pushd "%PROJECT_ROOT%" >nul
go build -o "%OUT_ROOT%linux\arm64\ee14play" .
set "BUILD_ERR=%ERRORLEVEL%"
popd >nul
if %BUILD_ERR% neq 0 goto error

echo [4/6] Building Linux arm v7 (Raspberry Pi 3 32-bit) ...
set GOOS=linux
set GOARCH=arm
set GOARM=7
pushd "%PROJECT_ROOT%" >nul
go build -o "%OUT_ROOT%linux\arm\ee14play" .
set "BUILD_ERR=%ERRORLEVEL%"
popd >nul
if %BUILD_ERR% neq 0 goto error

:: ---- macOS ------------------------------------------------------------------
echo [5/6] Building macOS amd64 (Intel) ...
set GOOS=darwin
set GOARCH=amd64
pushd "%PROJECT_ROOT%" >nul
go build -o "%OUT_ROOT%macos\amd64\ee14play" .
set "BUILD_ERR=%ERRORLEVEL%"
popd >nul
if %BUILD_ERR% neq 0 goto error

echo [6/6] Building macOS arm64 (Apple Silicon) ...
set GOOS=darwin
set GOARCH=arm64
pushd "%PROJECT_ROOT%" >nul
go build -o "%OUT_ROOT%macos\arm64\ee14play" .
set "BUILD_ERR=%ERRORLEVEL%"
popd >nul
if %BUILD_ERR% neq 0 goto error

:: ---- done -------------------------------------------------------------------
echo [6/6] All builds complete.
echo.
echo Executables are in:
echo   %OUT_ROOT%windows\amd64\ee14play.exe
echo   %OUT_ROOT%linux\amd64\ee14play
echo   %OUT_ROOT%linux\arm64\ee14play   (Raspberry Pi 4/5 64-bit)
echo   %OUT_ROOT%linux\arm\ee14play      (Raspberry Pi 3 32-bit)
echo   %OUT_ROOT%macos\amd64\ee14play    (macOS Intel)
echo   %OUT_ROOT%macos\arm64\ee14play    (macOS Apple Silicon)
goto end

:error
echo.
echo ERROR: Build failed. Check the output above.
exit /b 1

:end
set GOOS=
set GOARCH=
set GOARM=
endlocal
exit /b 0
