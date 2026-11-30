@echo off
setlocal
cd /d "%~dp0"
set "APP=helwan-pdf-tools"

where go >nul 2>nul
if errorlevel 1 (
    echo Go is not installed or not in PATH.
    exit /b 1
)

if not exist bin mkdir bin
echo Building %APP% for Windows x86_64...
go mod tidy
if errorlevel 1 goto :fail

rem embed the .exe icon (taskbar / Start menu / title bar); needs internet once to fetch rsrc
go run github.com/akavel/rsrc@latest -ico assets\icon.ico -arch amd64 -o rsrc_windows_amd64.syso
if errorlevel 1 goto :fail

set CGO_ENABLED=0
go build -trimpath -ldflags="-s -w -H=windowsgui" -o "bin\%APP%.exe" .
if errorlevel 1 goto :fail

echo.
echo Built: bin\%APP%.exe
exit /b 0

:fail
echo.
echo BUILD FAILED.
exit /b 1
