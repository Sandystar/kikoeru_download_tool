@echo off
setlocal enabledelayedexpansion

echo ==================================================
echo   kikoeru_download_tool Windows Portable Builder
echo ==================================================

REM 1. Parse Version from internal/version/version.go
for /f "tokens=4 delims= " %%v in ('findstr /r /c:"const Version = " internal\version\version.go') do set "APP_VERSION=%%~v"

if "%APP_VERSION%"=="" (
    echo [ERROR] Failed to parse Version from internal\version\version.go
    exit /b 1
)

set "APP_NAME=kikoeru_download_tool"
set "STAGE_DIR=dist\%APP_NAME%-%APP_VERSION%"
set "ZIP_PATH=dist\%APP_NAME%-%APP_VERSION%.zip"

echo [INFO] Version: %APP_VERSION%
echo [INFO] Output:  %ZIP_PATH%

REM 2. Build Frontend
echo [STEP 1/4] Building Vue 3 frontend...
pushd frontend
if not exist node_modules (
    call npm install || (popd & exit /b 1)
)
call npm run build || (popd & exit /b 1)
popd

REM 3. Prepare dist staging directory
echo [STEP 2/4] Preparing staging directory...
if exist "%STAGE_DIR%" rmdir /s /q "%STAGE_DIR%"
if exist "%ZIP_PATH%" del /f /q "%ZIP_PATH%"
mkdir "%STAGE_DIR%"

REM 4. Build Go Wails Desktop portable executable (no console window, embedded frontend)
echo [STEP 3/4] Compiling Windows Desktop executable...
set CGO_ENABLED=1
go build -tags production -ldflags "-w -s -H windowsgui" -o "%STAGE_DIR%\%APP_NAME%.exe" .\cmd\desktop
if errorlevel 1 (
    echo [ERROR] Go desktop build failed.
    exit /b 1
)

REM Copy sanitized data.sample as portable data/
xcopy /E /I /Y /Q "data.sample" "%STAGE_DIR%\data" >nul

REM 5. Pack ZIP and clean staging folder + any root residue
echo [STEP 4/4] Packaging portable ZIP archive...
powershell -NoProfile -Command "Compress-Archive -Path '%STAGE_DIR%\*' -DestinationPath '%ZIP_PATH%' -Force"
if errorlevel 1 (
    echo [ERROR] Failed to create ZIP archive.
    exit /b 1
)

rmdir /s /q "%STAGE_DIR%"
if exist "%APP_NAME%.exe" del /f /q "%APP_NAME%.exe"

echo.
echo [SUCCESS] Built portable package: %ZIP_PATH%
endlocal
