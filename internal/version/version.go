package version

// Version is the single source of truth for the application version.
// Backend APIs, frontend display, build_windows.bat, and GitHub Actions all read this constant.
const Version = "2.0.0"

// AppName is the canonical technical identifier of the application.
const AppName = "kikoeru_download_tool"

// DisplayName is the human-readable title of the application.
const DisplayName = "音声作品下载工具"
