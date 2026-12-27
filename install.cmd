@echo off
setlocal

rem CMD entry point for the official UST PowerShell installer.
rem Keep installation logic in install.ps1 to avoid duplicated implementations.

set "UST_INSTALLER=%TEMP%\\ust-install-%RANDOM%-%RANDOM%.ps1"
set "UST_INSTALLER_URL=https://raw.githubusercontent.com/mcqwyhud/unified-service-tool/main/install.ps1"

powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -Command "$ErrorActionPreference = 'Stop'; [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12; Invoke-WebRequest -UseBasicParsing -Uri '%UST_INSTALLER_URL%' -OutFile '%UST_INSTALLER%'"
if errorlevel 1 (
    echo Failed to download the UST PowerShell installer.
    exit /b 1
)

powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%UST_INSTALLER%" %*
set "UST_EXIT=%ERRORLEVEL%"

del "%UST_INSTALLER%" >nul 2>&1
exit /b %UST_EXIT%
