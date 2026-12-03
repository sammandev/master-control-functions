@echo off
setlocal
cd /d "%~dp0"

if not exist "backend\.env.dev" (
    echo Missing backend\.env.dev. Copy backend\.env.example and adjust local credentials.
    pause
    exit /b 1
)

for /f "usebackq tokens=1* delims== eol=#" %%A in ("backend\.env.dev") do (
    if /I "%%~A"=="DATABASE_URL" set "DATABASE_URL=%%~B"
)

if not defined DATABASE_URL (
    echo DATABASE_URL missing in backend\.env.dev
    pause
    exit /b 1
)

echo Building current backend...
go -C backend build -mod=readonly -o webprogfndb-server-dev.exe ./cmd/server
if errorlevel 1 (
    echo Backend build failed.
    pause
    exit /b 1
)

echo Starting Master Control Functions on http://127.0.0.1:8088 ...
echo For Vite development, run in another terminal: pnpm --dir frontend dev
backend\webprogfndb-server-dev.exe -addr 127.0.0.1:8088 -web "%CD%\frontend\build"
set "exit_code=%ERRORLEVEL%"
pause
exit /b %exit_code%
