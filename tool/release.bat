@echo off
setlocal enabledelayedexpansion

pushd "%~dp0.."
set "ROOT_DIR=%CD%"
set "SRC_DIR=%ROOT_DIR%\src"
set "VERSION_FILE=%SRC_DIR%\internal\version\version.go"
set "WAILS_FILE=%SRC_DIR%\wails.json"

echo ==================================================
echo   Kikoeru DL Git Commit, Push, Release ^& Docker
echo ==================================================

for /f "tokens=4 delims= " %%v in ('findstr /r /c:"const Version = " "%VERSION_FILE%"') do set "CUR_VERSION=%%~v"
if "%CUR_VERSION%"=="" (
    echo [ERROR] Failed to read current version from src\internal\version\version.go
    popd
    exit /b 1
)

echo [INFO] Current version: %CUR_VERSION%
set /p "NEW_VERSION=Enter release version [Enter to keep %CUR_VERSION%]: "
if "%NEW_VERSION%"=="" set "NEW_VERSION=%CUR_VERSION%"
set "TAG_NAME=v%NEW_VERSION%"

if "%NEW_VERSION%"=="%CUR_VERSION%" goto :skip_version_bump

echo [STEP 1/5] Updating version to %NEW_VERSION%...
powershell -NoProfile -Command "$v = Get-Content -Raw '%VERSION_FILE%'; $v = $v -replace 'const Version = \"[^\"]+\"', 'const Version = \"%NEW_VERSION%\"'; [System.IO.File]::WriteAllText('%VERSION_FILE%', $v, [System.Text.UTF8Encoding]::new($false)); $w = Get-Content -Raw '%WAILS_FILE%'; $w = $w -replace '\"productVersion\": \"[^\"]+\"', '\"productVersion\": \"%NEW_VERSION%\"'; [System.IO.File]::WriteAllText('%WAILS_FILE%', $w, [System.Text.UTF8Encoding]::new($false))"
if errorlevel 1 (
    echo [ERROR] Failed to update version files.
    popd
    exit /b 1
)
goto :preflight

:skip_version_bump
echo [STEP 1/5] Keeping version %NEW_VERSION%.

:preflight
echo [STEP 2/5] Running local preflight checks (frontend build + Go tests)...
pushd "%SRC_DIR%\frontend"
if not exist node_modules (
    call npm install
    if errorlevel 1 (
        popd
        popd
        exit /b 1
    )
)
call npm run build
if errorlevel 1 (
    popd
    popd
    exit /b 1
)
popd

pushd "%SRC_DIR%"
go test -count=1 ./...
if errorlevel 1 (
    popd
    popd
    exit /b 1
)
go vet ./...
if errorlevel 1 (
    popd
    popd
    exit /b 1
)
go vet -tags server ./cmd/server
if errorlevel 1 (
    popd
    popd
    exit /b 1
)
popd

echo.
echo [STEP 3/5] Current Git status:
git status --short
echo.

set /p "COMMIT_MSG=Enter commit message [Enter for 'release: %TAG_NAME%']: "
if "%COMMIT_MSG%"=="" set "COMMIT_MSG=release: %TAG_NAME%"

set /p "CONFIRM=Commit, tag %TAG_NAME%, and push to trigger Release + Docker? [y/N]: "
if /i not "%CONFIRM%"=="y" (
    echo [ABORTED] Release cancelled by user.
    popd
    exit /b 0
)

echo [STEP 4/5] Committing changes...
git add -A
git diff --cached --quiet
if not errorlevel 1 goto :skip_commit

git commit -m "%COMMIT_MSG%"
if errorlevel 1 (
    echo [ERROR] git commit failed.
    popd
    exit /b 1
)
goto :create_tag

:skip_commit
echo [INFO] No staged file changes to commit; proceeding to tag and push.

:create_tag
git rev-parse "%TAG_NAME%" >nul 2>&1
if not errorlevel 1 (
    echo [WARN] Tag %TAG_NAME% already exists locally. Replacing local tag...
    git tag -d "%TAG_NAME%"
)
git tag -a "%TAG_NAME%" -m "Release %TAG_NAME%"
if errorlevel 1 (
    echo [ERROR] Failed to create git tag %TAG_NAME%.
    popd
    exit /b 1
)

echo [STEP 5/5] Pushing branch and tag %TAG_NAME% to origin...
for /f "tokens=*" %%b in ('git rev-parse --abbrev-ref HEAD') do set "CUR_BRANCH=%%b"
git push origin "%CUR_BRANCH%"
if errorlevel 1 (
    echo [ERROR] Failed to push branch %CUR_BRANCH%.
    popd
    exit /b 1
)

git push origin "%TAG_NAME%" --force
if errorlevel 1 (
    echo [ERROR] Failed to push tag %TAG_NAME%.
    popd
    exit /b 1
)

echo.
echo [SUCCESS] Pushed %CUR_BRANCH% and tag %TAG_NAME%.
echo [INFO] GitHub Actions will now build Windows Release ZIP and push multi-arch Docker image to GHCR.
popd
endlocal
