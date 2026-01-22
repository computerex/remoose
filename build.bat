@echo off
REM Build script for Windows

echo Building Remoose...

REM Create bin directory
if not exist bin mkdir bin

REM Build server
echo Building server...
cd server
go build -o ..\bin\remoose-server.exe .
cd ..

REM Build client
echo Building client...
cd client
go build -o ..\bin\remoose-client.exe .
cd ..

echo.
echo Build complete! Binaries are in the bin\ directory.
echo.
echo Usage:
echo   Server: bin\remoose-server.exe -port 8080
echo   Client: bin\remoose-client.exe -server ws://localhost:8080/ws -room SECRET -role controller
echo.
