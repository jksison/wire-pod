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

REM --- 2. Docker CLI not reachable: either not installed, or installed but not started ---
if "%DOCKER_MISSING%"=="0" goto :tz_reminder

set "DOCKER_EXE=%ProgramFiles%\Docker\Docker\Docker Desktop.exe"
if not exist "%DOCKER_EXE%" (
    set /p DOCKER_INSTALL="Install Docker Desktop now via winget? [y/N] "
    if /i "!DOCKER_INSTALL!"=="y" (
        winget install -e --id Docker.DockerDesktop
        echo.
        echo Finish Docker Desktop setup ^(WSL2 backend enabled^), then run setup.bat again.
    ) else (
        echo Skipped. Install Docker Desktop manually, then run setup.bat again.
    )
    exit /b 1
)

REM Installed but the daemon is not responding - likely just not started yet.
set /p DOCKER_START="Docker Desktop is installed but not running. Start it now and wait? [Y/n] "
if /i "!DOCKER_START!"=="n" (
    echo Run setup.bat again once Docker Desktop is running.
    exit /b 1
)
start "" "%DOCKER_EXE%"
echo Waiting for the Docker daemon to come up...
set TRIES=0
:wait_docker
timeout /t 3 /nobreak >nul
docker version >nul 2>nul
if not errorlevel 1 (
    echo [OK] Docker
    goto :tz_reminder
)
set /a TRIES+=1
if %TRIES% LSS 40 goto wait_docker
echo [ERROR] Docker daemon still not reachable after 2 minutes. Finish Docker
echo         Desktop setup ^(WSL2 backend enabled^), then run setup.bat again.
exit /b 1

REM --- 3. Timezone reminder ---
:tz_reminder
echo.
echo Reminder: edit TZ in compose.yaml to your timezone before building.
set /p OPEN_TZ="Open compose.yaml in notepad now? [Y/n] "
if /i not "!OPEN_TZ!"=="n" start compose.yaml
pause

REM --- 3.5 CRITICAL: WSL mirrored networking breaks Docker Desktop published ports ---
REM Docker Desktop inherits %USERPROFILE%\.wslconfig. With networkingMode=mirrored
REM there is no Windows-side port proxy: published ports are only reachable via the
REM shared loopback, so http://localhost:8080 works but LAN clients (Vector robot,
REM phones) time out, and netstat shows no listener on the host IP. Robot symptom:
REM "dial tcp <host-ip>:8084: i/o timeout" -> "Error logging in". NAT mode (default)
REM is required; mDNS discovery is bridged by docker\mdns-publish.py instead.
set "WSLCFG=%USERPROFILE%\.wslconfig"
if not exist "%WSLCFG%" goto mirror_ok
powershell -NoProfile -Command "$c = Get-Content '%WSLCFG%' -Raw -ErrorAction SilentlyContinue; if ($c -match '(?m)^[ \t]*networkingMode[ \t]*=[ \t]*mirrored') { exit 1 }; exit 0"
if errorlevel 1 goto mirror_bad
goto mirror_ok

:mirror_bad
echo.
echo [PROBLEM] %WSLCFG% sets networkingMode=mirrored. Docker Desktop will NOT accept
echo           LAN connections to published ports in that mode: the robot cannot
echo           reach the pod. setup.bat can comment the line out ^(backup kept^).
set /p FIX_MIRROR="Comment it out and restart Docker Desktop now? [Y/n] "
if /i "!FIX_MIRROR!"=="n" goto mirror_warn_skip
powershell -NoProfile -Command "$p='%WSLCFG%'; Copy-Item $p ($p+'.bak') -Force; (Get-Content $p) -replace '^[ \t]*(networkingMode[ \t]*=[ \t]*mirrored)', '# $1' | Set-Content $p"
echo [OK] mirrored mode commented out in %WSLCFG% ^(backup: %WSLCFG%.bak^)
echo Restarting WSL and Docker Desktop...
taskkill /IM "Docker Desktop.exe" /F >nul 2>nul
taskkill /IM "com.docker.backend.exe" /F >nul 2>nul
wsl --shutdown >nul 2>nul
timeout /t 5 /nobreak >nul
start "" "%ProgramFiles%\Docker\Docker\Docker Desktop.exe"
echo Waiting for the Docker daemon...
set TRIES=0
:wait_docker_nat
timeout /t 3 /nobreak >nul
docker version >nul 2>nul
if not errorlevel 1 goto mirror_ok
set /a TRIES+=1
if %TRIES% LSS 40 goto wait_docker_nat
echo [ERROR] Docker daemon not back after 2 minutes. Start Docker Desktop manually,
echo         then re-run setup.bat.
exit /b 1

:mirror_warn_skip
echo [WARN] Skipping - while mirrored mode is active the robot will NOT be able to
echo        reach the pod. Fix %WSLCFG% before pairing Vector.
goto mirror_after

:mirror_ok
echo [OK] WSL networking: NAT mode ^(mirrored not active^)

:mirror_after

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

REM --- 6. mDNS publisher: lets Vector discover the pod across Docker's NAT ---
REM chipper's zeroconf announcements stay inside the Docker Desktop VM, so the
REM robot never sees escapepod.local. Installs a small Windows-native publisher
REM (docker\mdns-publish.py -> %USERPROFILE%\wirepod-mdns) that re-announces the
REM same records on the LAN and auto-starts at logon via the Startup folder.
echo.
set "PODMDD=%USERPROFILE%\wirepod-mdns"
where pythonw >nul 2>nul
if errorlevel 1 goto publisher_nopython
if not exist "%PODMDD%" mkdir "%PODMDD%"
copy /Y "docker\mdns-publish.py" "%PODMDD%\publish.py" >nul
copy /Y "docker\mdns-startup.vbs" "%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\wire-pod-mdns.vbs" >nul
tasklist /FI "IMAGENAME eq pythonw.exe" 2>nul | findstr /i "pythonw.exe" >nul
if not errorlevel 1 goto publisher_running
start "" pythonw "%PODMDD%\publish.py"
timeout /t 3 /nobreak >nul
:publisher_running
echo [OK] mDNS publisher installed: %PODMDD%\publish.py ^(log: publish.log there^)
goto publisher_done
:publisher_nopython
echo [WARN] pythonw not found - install Python 3 ^(python.org, check "add to PATH"^)
echo        and re-run setup.bat. WITHOUT the publisher Vector cannot discover
echo        the pod at all. Manual fallback: run docker\mdns-publish.py with
echo        pythonw and add it to your Startup folder.
:publisher_done

REM --- 7. Firewall rules for the robot-facing ports ---
netsh advfirewall firewall show rule name="wire-pod TCP" >nul 2>nul
if errorlevel 1 goto firewall_add
echo [OK] firewall rules already present
goto firewall_done
:firewall_add
echo Adding firewall allow rules ^(TCP 80,443,8080,8084 + UDP 5353^)...
netsh advfirewall firewall add rule name="wire-pod TCP" dir=in action=allow protocol=TCP localport=80,443,8080,8084 >nul 2>nul
netsh advfirewall firewall add rule name="wire-pod mDNS" dir=in action=allow protocol=UDP localport=5353 >nul 2>nul
if errorlevel 1 goto firewall_fail
echo [OK] firewall rules added
goto firewall_done
:firewall_fail
echo [WARN] Could not add rules ^(administrator rights needed^). In an ELEVATED
echo        PowerShell run:
echo        New-NetFirewallRule -DisplayName "wire-pod TCP" -Direction Inbound -Action Allow -Protocol TCP -LocalPort 80,443,8080,8084
echo        New-NetFirewallRule -DisplayName "wire-pod mDNS" -Direction Inbound -Action Allow -Protocol UDP -LocalPort 5353
:firewall_done

REM --- 8. Health check ---
echo.
echo Waiting for wire-pod to become healthy ^(first start downloads the whisper model, ~462 MB^)...
set /a HT=0
:wait_health
timeout /t 5 /nobreak >nul
set HEALTH=starting
for /f "usebackq delims=" %%s in (`docker inspect --format "{{.State.Health.Status}}" wire-pod 2^>nul`) do set "HEALTH=%%s"
if /i "!HEALTH!"=="healthy" goto verified
set /a HT+=1
if %HT% LSS 60 goto wait_health
echo [WARN] wire-pod not healthy after 5 minutes - inspect with: docker logs wire-pod
goto next_steps
:verified
echo [OK] wire-pod is healthy

REM --- 9. Next steps ---
:next_steps
echo.
echo === wire-pod is running ===
echo.
echo Next steps:
echo   1. Web UI: http://localhost:8080 - finish setup ^(LLM, weather, robot setup^).
echo      For the robot step choose the escape-pod/EP option: it enables mDNS and
echo      the TLS listeners on 443/8084 that Vector connects to.
echo   2. Reboot Vector once setup is saved. It finds the pod via escapepod.local
echo      ^(%PODMDD%\publish.log) and connects to this host's IP on 443/8084.
echo   3. One brain at a time: stop any other wire-pod ^(Mac, phone, old installs^) -
echo      two escapepod advertisers send the robot to the wrong brain.
echo   4. Config persists in the wire-pod-data volume across rebuilds.
echo.
echo Full guide: docs\DEPLOYMENT-WINDOWS.md

endlocal