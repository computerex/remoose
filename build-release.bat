@echo off
REM Cross-compile for all platforms

echo Cross-compiling Remoose for all platforms...

if not exist bin mkdir bin

REM Server (Linux only - runs on Digital Ocean)
echo Building server for Linux...
set GOOS=linux
set GOARCH=amd64
cd server
go build -o ..\bin\remoose-server-linux-amd64 .
cd ..

REM Client for Windows
echo Building client for Windows...
set GOOS=windows
set GOARCH=amd64
cd client
go build -o ..\bin\remoose-client-windows-amd64.exe .
cd ..

REM Reset environment
set GOOS=
set GOARCH=

echo.
echo Build complete!
echo.
echo Binaries:
echo   bin\remoose-server-linux-amd64     - Deploy to Digital Ocean
echo   bin\remoose-client-windows-amd64.exe - Run on Windows machines
echo.
