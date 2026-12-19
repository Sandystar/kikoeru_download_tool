@echo off
setlocal enabledelayedexpansion

pushd "%~dp0.."
set "ROOT_DIR=%CD%"
set "SRC_DIR=%ROOT_DIR%\src"

echo ==================================================
echo   Kikoeru DL Windows Portable Builder
echo ==================================================

for /f "tokens=4 delims= " %%v in ('findstr /r /c:"const Version = " "%SRC_DIR%\internal\version\version.go"') do set "APP_VERSION=%%~v"

if "%APP_VERSION%"=="" (
    echo [ERROR] Failed to parse Version from src\internal\version\version.go
    popd
    exit /b 1
)

set "APP_NAME=kikoeru_download_tool"
set "STAGE_DIR=%ROOT_DIR%\dist\%APP_NAME%-%APP_VERSION%"
set "ZIP_PATH=%ROOT_DIR%\dist\%APP_NAME%-%APP_VERSION%.zip"

echo [INFO] Version: %APP_VERSION%
echo [INFO] Output:  %ZIP_PATH%

echo [STEP 1/4] Building Vue 3 frontend...
pushd "%SRC_DIR%\frontend"
if not exist node_modules (
    call npm install || (popd & popd & exit /b 1)
)
call npm run build || (popd & popd & exit /b 1)
popd

echo [STEP 2/4] Preparing staging directory...
if exist "%STAGE_DIR%" rmdir /s /q "%STAGE_DIR%"
if exist "%ZIP_PATH%" del /f /q "%ZIP_PATH%"
mkdir "%STAGE_DIR%"

echo [STEP 3/4] Compiling Windows Desktop executable...
pushd "%SRC_DIR%"
set CGO_ENABLED=1
go build -tags production -ldflags "-w -s -H windowsgui" -o "%STAGE_DIR%\%APP_NAME%.exe" .\cmd\desktop
if errorlevel 1 (
    echo [ERROR] Go desktop build failed.
    popd
    popd
    exit /b 1
)
popd

xcopy /E /I /Y /Q "%ROOT_DIR%\data.sample" "%STAGE_DIR%\data" >nul

echo [STEP 4/4] Packaging portable ZIP archive...
powershell -NoProfile -Command "Compress-Archive -Path '%STAGE_DIR%\*' -DestinationPath '%ZIP_PATH%' -Force"
if errorlevel 1 (
    echo [ERROR] Failed to create ZIP archive.
    popd
    exit /b 1
)

rmdir /s /q "%STAGE_DIR%"
if exist "%ROOT_DIR%\%APP_NAME%.exe" del /f /q "%ROOT_DIR%\%APP_NAME%.exe"

echo.
echo [SUCCESS] Built portable package: %ZIP_PATH%
popd
endlocal
