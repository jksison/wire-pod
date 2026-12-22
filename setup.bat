@echo off
setlocal EnableDelayedExpansion

REM Guided bootstrap for running wire-pod on Windows via Docker Desktop / WSL2.
REM See docs/DEPLOYMENT-WINDOWS.md for the full guide. Nothing is installed or
REM run without an explicit yes prompt.

echo === wire-pod Windows setup (Docker / WSL2) ===
echo.

REM --- 0. Must be run from the repo root ---
if not exist compose.yaml (
    echo [ERROR] compose.yaml not found in this directory.
    echo Run setup.bat from the wire-pod repository root, e.g.:
    echo     cd C:\path\to\wire-pod ^&^& setup.bat
    exit /b 1
)
if not exist chipper (
    echo [ERROR] chipper\ folder missing - this does not look like a complete wire-pod checkout.
    exit /b 1
)

REM --- 1. Check prerequisites ---
set MISSING=0

where git >nul 2>nul
if errorlevel 1 (
    echo [MISSING] git - install from https://git-scm.com/download/win
    set MISSING=1
) else (
    echo [OK] git
)

wsl --status >nul 2>nul
if errorlevel 1 (
    echo [MISSING] WSL2 - run:  wsl --install
    echo           ^(then reboot; Docker Desktop uses the WSL2 backend^)
    set MISSING=1
) else (
    echo [OK] WSL
)

docker version >nul 2>nul
if errorlevel 1 (
    echo [MISSING] Docker Desktop
    set DOCKER_MISSING=1
) else (
    echo [OK] Docker
    set DOCKER_MISSING=0
)

if "%MISSING%"=="1" (
    echo.
    echo Install the missing pieces above, then run setup.bat again.
    exit /b 1
)

REM --- 2. Offer Docker Desktop install only if somehow still missing ---
if "%DOCKER_MISSING%"=="1" (
    set /p DOCKER_INSTALL="Install Docker Desktop now via winget? [y/N] "
    if /i "!DOCKER_INSTALL!"=="y" (
        winget install -e --id Docker.DockerDesktop
        echo.
        echo Finish Docker Desktop setup ^(WSL2 backend enabled^), then run setup.bat again.
        exit /b 0
    )
    echo Skipped. Install Docker Desktop manually, then run setup.bat again.
    exit /b 1
)

REM --- 3. Timezone reminder ---
echo.
echo Reminder: edit TZ in compose.yaml to your timezone before building.
set /p OPEN_TZ="Open compose.yaml in notepad now? [Y/n] "
if /i not "!OPEN_TZ!"=="n" start compose.yaml
pause

REM --- 4. Build ---
set /p DO_BUILD="Build the wire-pod image with docker compose? [Y/n] "
if /i "!DO_BUILD!"=="n" exit /b 0
docker compose build
if errorlevel 1 (
    echo [ERROR] docker compose build failed - see output above.
    exit /b 1
)

REM --- 5. Start ---
set /p DO_UP="Start wire-pod with docker compose up -d? [Y/n] "
if /i "!DO_UP!"=="n" exit /b 0
docker compose up -d
if errorlevel 1 (
    echo [ERROR] docker compose up failed - see output above.
    exit /b 1
)

REM --- 6. Next steps ---
echo.
echo === wire-pod is starting ===
echo.
echo Next steps:
echo   1. Web UI:      http://localhost        ^(setup: LLM, weather, robot pairing^)
echo   2. Robot needs ports 8084 and 443 reachable - allow Docker Desktop
echo      through Windows Firewall on PRIVATE networks on first run.
echo   3. First start downloads the whisper model ^(~462 MB for small^).
echo   4. Config persists in the wire-pod-data volume across rebuilds.
echo.
echo Full guide: docs\DEPLOYMENT-WINDOWS.md

endlocal