package kikoeru

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"kikoeru_download_tool/internal/config"
)

var invalidPathChars = map[rune]struct{}{
	'<': {}, '>': {}, ':': {}, '"': {}, '/': {}, '\\': {}, '|': {}, '?': {}, '*': {},
}

var reservedWindowsNames = map[string]struct{}{
	"CON": {}, "PRN": {}, "AUX": {}, "NUL": {},
	"COM1": {}, "COM2": {}, "COM3": {}, "COM4": {}, "COM5": {}, "COM6": {}, "COM7": {}, "COM8": {}, "COM9": {},
	"LPT1": {}, "LPT2": {}, "LPT3": {}, "LPT4": {}, "LPT5": {}, "LPT6": {}, "LPT7": {}, "LPT8": {}, "LPT9": {},
}

var templateFieldRegex = regexp.MustCompile(`\{([^{}]+)\}`)

// RenderWorkDirectory renders the configured path_template under rootPath.
func RenderWorkDirectory(cfg config.DownloadConfig, rootPath string, meta WorkMetadata, source string) (string, error) {
	year := meta.Year
	if year == "" {
		year = cfg.UnknownYearFolder
	}
	values := map[string]string{
		"code":         meta.Code,
		"work_id":      fmt.Sprintf("%d", meta.WorkID),
		"title":        meta.Title,
		"circle":       meta.Circle,
		"release_date": meta.ReleaseDate,
		"year":         year,
		"source":       source,
	}

	if err := validateTemplateFields(cfg.PathTemplate, values); err != nil {
		return "", err
	}

	rendered := templateFieldRegex.ReplaceAllStringFunc(cfg.PathTemplate, func(match string) string {
		key := match[1 : len(match)-1]
		return SanitizePathComponent(values[key], "untitled")
	})

	parts := splitRelativeTemplate(rendered)
	if len(parts) == 0 {
		return "", fmt.Errorf("download.path_template rendered to an empty path")
	}

	fullParts := append([]string{rootPath}, parts...)
	return filepath.Join(fullParts...), nil
}

// SanitizePathComponent returns a filesystem-safe path segment.
func SanitizePathComponent(value, fallback string) string {
	if fallback == "" {
		fallback = "untitled"
	}
	text := strings.TrimSpace(value)
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		if _, bad := invalidPathChars[r]; bad || r < 32 {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}
	cleaned := strings.Join(strings.Fields(b.String()), " ")
	cleaned = strings.Trim(cleaned, " .")
	if cleaned == "" {
		cleaned = fallback
	}
	if _, reserved := reservedWindowsNames[strings.ToUpper(cleaned)]; reserved {
		cleaned = "_" + cleaned
	}
	return truncateRunes(cleaned, 180)
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes])
}

func splitRelativeTemplate(rendered string) []string {
	normalized := strings.ReplaceAll(rendered, "\\", "/")
	var parts []string
	for _, raw := range strings.Split(normalized, "/") {
		if raw == "" || raw == "." || raw == ".." {
			continue
		}
		parts = append(parts, SanitizePathComponent(raw, "untitled"))
	}
	return parts
}

func validateTemplateFields(tmpl string, available map[string]string) error {
	var unknown []string
	for _, m := range templateFieldRegex.FindAllStringSubmatch(tmpl, -1) {
		if len(m) < 2 {
			continue
		}
		key := m[1]
		if _, ok := available[key]; !ok {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return fmt.Errorf("download.path_template contains unknown variable(s): %s", strings.Join(unknown, ", "))
	}
	return nil
}
