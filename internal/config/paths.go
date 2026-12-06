package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// GetPortableDataDir resolves the portable ./data directory next to the executable.
// It never writes to OS global cache directories (AppData, ~/.cache, etc.).
//
// Resolution order:
//  1. KIKOERU_DATA_DIR environment variable (useful for Docker or custom deployments)
//  2. During `wails dev` / `go run` (when executable lives in a temp build dir or build/bin),
//     fall back to `<cwd>/data`.
//  3. Production: resolve symlinks on os.Executable(), handle macOS .app bundles by walking
//     up to the folder containing the .app bundle, and use `<exeDir>/data`.
func GetPortableDataDir() (string, error) {
	if envDir := strings.TrimSpace(os.Getenv("KIKOERU_DATA_DIR")); envDir != "" {
		abs, err := filepath.Abs(envDir)
		if err != nil {
			return "", err
		}
		return abs, nil
	}

	exePath, err := os.Executable()
	if err != nil {
		return fallbackCwdDataDir()
	}

	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}

	exeDir := filepath.Dir(exePath)

	// Detect `go run`, `go test`, or `wails dev` temporary/dev build locations.
	if isDevTempPath(exeDir) {
		return fallbackCwdDataDir()
	}

	// macOS .app bundle: <parent>/App.app/Contents/MacOS/<binary> -> <parent>
	if runtime.GOOS == "darwin" {
		if bundleParent := macOSAppBundleParent(exeDir); bundleParent != "" {
			exeDir = bundleParent
		}
	}

	return filepath.Join(exeDir, "data"), nil
}

// GetConfigsDir returns `<dataDir>/configs`.
func GetConfigsDir(dataDir string) string {
	return filepath.Join(dataDir, "configs")
}

// GetBaseConfigPath returns `<dataDir>/configs/base.json`.
func GetBaseConfigPath(dataDir string) string {
	return filepath.Join(GetConfigsDir(dataDir), "base.json")
}

// GetLogsDir returns `<dataDir>/logs`.
func GetLogsDir(dataDir string) string {
	return filepath.Join(dataDir, "logs")
}

// GetWebView2Dir returns `<dataDir>/webview2` for Windows portable WebView2 user data.
func GetWebView2Dir(dataDir string) string {
	return filepath.Join(dataDir, "webview2")
}

// ResolvePathRelativeToBase resolves a potentially relative path against the app base directory
// (the parent directory of `dataDir`). Absolute paths are returned cleaned as-is.
func ResolvePathRelativeToBase(dataDir, targetPath string) string {
	trimmed := strings.TrimSpace(targetPath)
	if trimmed == "" {
		return ""
	}
	if filepath.IsAbs(trimmed) {
		return filepath.Clean(trimmed)
	}
	baseDir := filepath.Dir(dataDir)
	return filepath.Clean(filepath.Join(baseDir, trimmed))
}

func fallbackCwdDataDir() (string, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.Join(cwd, "data"), nil
}

func isDevTempPath(dir string) bool {
	lower := strings.ToLower(filepath.ToSlash(dir))
	tempDir := strings.ToLower(filepath.ToSlash(os.TempDir()))
	if tempDir != "" && strings.HasPrefix(lower, strings.TrimRight(tempDir, "/")) {
		return true
	}
	if strings.Contains(lower, "/go-build") || strings.HasSuffix(lower, "/build/bin") || strings.Contains(lower, "/build/bin/") {
		return true
	}
	return false
}

func macOSAppBundleParent(exeDir string) string {
	slash := filepath.ToSlash(exeDir)
	idx := strings.Index(slash, ".app/Contents/MacOS")
	if idx < 0 {
		return ""
	}
	appPath := filepath.FromSlash(slash[:idx+4])
	return filepath.Dir(appPath)
}
