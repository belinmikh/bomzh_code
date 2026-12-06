@echo off
setlocal
cd /d "%~dp0"
if not exist bin mkdir bin

call :build linux amd64 ""
if errorlevel 1 goto :fail
call :build linux arm64 ""
if errorlevel 1 goto :fail
call :build darwin amd64 ""
if errorlevel 1 goto :fail
call :build darwin arm64 ""
if errorlevel 1 goto :fail
call :build windows amd64 ".exe"
if errorlevel 1 goto :fail

echo === done: bin\ ===
dir /b bin
goto :end

:build
set "GOOS=%1"
set "GOARCH=%2"
set "EXT=%~3"
echo === %GOOS%/%GOARCH% ===
go build -trimpath -ldflags "-s -w" -o "bin\bomzh-%GOOS%-%GOARCH%%EXT%" .\cmd\bomzh
exit /b %errorlevel%

:fail
echo === FAILED (see output above) ===
pause
exit /b 1

:end
pause
exit /b 0
