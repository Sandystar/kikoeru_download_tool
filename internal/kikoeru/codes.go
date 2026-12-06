package kikoeru

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// CodePattern matches RJ/VJ/BJ-style work codes (2 letters + 6 to 8 digits).
var CodePattern = regexp.MustCompile(`(?i)\b([A-Za-z]{2}\d{6,8})\b`)

// CodePatternLoose matches work codes even when adjacent to CJK characters or brackets,
// e.g. "[2024]RJ01234567作品名" or "RJ01234567.zip".
var CodePatternLoose = regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9])([A-Za-z]{2}\d{6,8})(?:$|[^0-9])`)

var barePlaylistIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{6,64}$`)

var preferredCodeKeys = []string{
	"source_id",
	"sourceId",
	"sourceID",
	"product_id",
	"productId",
	"productID",
	"code",
}

// WorkCode represents one discovered work code and its source description.
type WorkCode struct {
	Code   string         `json:"code"`
	Source string         `json:"source"`
	Raw    map[string]any `json:"-"`
}

// WorkMetadata holds normalized metadata for a single work.
type WorkMetadata struct {
	Code        string         `json:"code"`
	WorkID      int            `json:"work_id"`
	Title       string         `json:"title"`
	Circle      string         `json:"circle"`
	ReleaseDate string         `json:"release_date"`
	Year        string         `json:"year"`
	Raw         map[string]any `json:"-"`
}

// DownloadFile represents one downloadable leaf file inside a work's track tree.
type DownloadFile struct {
	URL           string
	RelativeParts []string
	Title         string
	Size          *int64
}

// ExtractFirstCode returns the first normalized uppercase work code found in value.
func ExtractFirstCode(value any) string {
	if value == nil {
		return ""
	}
	s := fmt.Sprint(value)
	if m := CodePattern.FindStringSubmatch(s); len(m) > 1 {
		return strings.ToUpper(m[1])
	}
	if m := CodePatternLoose.FindStringSubmatch(s); len(m) > 1 {
		return strings.ToUpper(m[1])
	}
	return ""
}

// ExtractAllCodes returns all unique uppercase work codes found in s.
func ExtractAllCodes(s string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, m := range CodePatternLoose.FindAllStringSubmatch(s, -1) {
		if len(m) > 1 {
			code := strings.ToUpper(m[1])
			if _, ok := seen[code]; !ok {
				seen[code] = struct{}{}
				out = append(out, code)
			}
		}
	}
	return out
}

// ExtractWorkCode extracts a WorkCode from a playlist or search item JSON object.
func ExtractWorkCode(work map[string]any, source string) *WorkCode {
	for _, key := range preferredCodeKeys {
		if code := ExtractFirstCode(work[key]); code != "" {
			return &WorkCode{Code: code, Source: source, Raw: work}
		}
	}
	if nested, ok := work["work"].(map[string]any); ok {
		for _, key := range preferredCodeKeys {
			if code := ExtractFirstCode(nested[key]); code != "" {
				return &WorkCode{Code: code, Source: source, Raw: work}
			}
		}
	}
	return nil
}

// UniqueCodesInOrder keeps the first occurrence of each code while preserving order.
func UniqueCodesInOrder(codes []WorkCode) []WorkCode {
	seen := make(map[string]struct{}, len(codes))
	out := make([]WorkCode, 0, len(codes))
	for _, item := range codes {
		if _, ok := seen[item.Code]; ok {
			continue
		}
		seen[item.Code] = struct{}{}
		out = append(out, item)
	}
	return out
}

// FilterDownloaded removes any codes already present in downloaded.
func FilterDownloaded(codes []WorkCode, downloaded map[string]struct{}) []WorkCode {
	out := make([]WorkCode, 0, len(codes))
	for _, item := range codes {
		if _, ok := downloaded[item.Code]; !ok {
			out = append(out, item)
		}
	}
	return out
}

// ExtractPlaylistID extracts a playlist ID from a full site URL or bare ID.
func ExtractPlaylistID(value string) (string, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", fmt.Errorf("播放列表链接不能为空")
	}
	if strings.Contains(text, "://") {
		u, err := url.Parse(text)
		if err != nil {
			return "", fmt.Errorf("播放列表链接格式无效：%s", text)
		}
		id := strings.TrimSpace(u.Query().Get("id"))
		if id == "" {
			return "", fmt.Errorf("链接中缺少 id 参数：%s", text)
		}
		return id, nil
	}
	if barePlaylistIDPattern.MatchString(text) {
		return text, nil
	}
	return "", fmt.Errorf("无法识别的播放列表值，请填写站点播放列表链接（…/playlist?id=…）：%s", text)
}
