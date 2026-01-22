@echo off
REM Remoose GUI Build Script
REM Usage: build-gui.bat

REM Set your MinGW path here if different
set MINGW_PATH=C:\mingw64

echo Building Remoose GUI...

set PATH=%MINGW_PATH%\bin;%PATH%
set CC=%MINGW_PATH%\bin\gcc
set CGO_ENABLED=1

cd /d "%~dp0"
cd client

go build -tags fyne -o bin/remoose-gui.exe .

if %errorlevel% equ 0 (
    echo Build successful: client\bin\remoose-gui.exe
) else (
    echo Build failed!
    exit /b 1
)

pause
