package kikoeru

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"kikoeru_download_tool/internal/config"
)

const searchPageSize = 20

// WorksClient defines the remote API surface required by the download engine.
type WorksClient interface {
	Login(ctx context.Context) error
	GetPlaylistWorks(ctx context.Context, playlistID string) ([]map[string]any, error)
	SearchWorks(ctx context.Context, keyword string) ([]map[string]any, error)
	GetWorkMetadata(ctx context.Context, code string) (WorkMetadata, error)
	GetTracks(ctx context.Context, workID int) ([]any, error)
}

// AsmrClient communicates with the remote Kikoeru/ASMR API.
type AsmrClient struct {
	cfg        config.AsmrConfig
	httpClient *http.Client
	token      string
}

// NewAsmrClient creates a new API client using the provided AsmrConfig and ProxyConfig.
func NewAsmrClient(cfg config.AsmrConfig, proxyCfg config.ProxyConfig) *AsmrClient {
	timeout := time.Duration(cfg.RequestTimeoutSeconds * float64(time.Second))
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	client, err := NewHTTPClient(timeout, proxyCfg)
	if err != nil {
		client = &http.Client{Timeout: timeout}
	}
	return &AsmrClient{
		cfg:        cfg,
		httpClient: client,
	}
}

// Login authenticates with username/password and stores the bearer token.
func (c *AsmrClient) Login(ctx context.Context) error {
	if c.cfg.APIBaseURL == "" {
		return fmt.Errorf("未配置站点 API 地址（asmr.api_base_url）")
	}
	if c.cfg.Endpoints.Login == "" {
		return fmt.Errorf("未配置登录接口路径（endpoints.login）")
	}
	payload := map[string]string{
		"name":     c.cfg.Username,
		"password": c.cfg.Password,
	}
	bodyBytes, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.APIBaseURL+c.cfg.Endpoints.Login, bytes.NewReader(bodyBytes))
	if err != nil {
		return fmt.Errorf("构建登录请求失败：%w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	data, err := c.doJSONMap(req, "登录")
	if err != nil {
		return err
	}
	token, _ := data["token"].(string)
	if token == "" {
		return fmt.Errorf("登录成功但服务未返回 token")
	}
	c.token = token
	return nil
}

// GetPlaylistWorks fetches every work in a playlist across all pages.
func (c *AsmrClient) GetPlaylistWorks(ctx context.Context, playlistID string) ([]map[string]any, error) {
	var works []map[string]any
	page := 1
	pageSize := c.cfg.PageSize
	if pageSize <= 0 {
		pageSize = 100
	}

	for {
		u, err := url.Parse(c.cfg.APIBaseURL + c.cfg.Endpoints.PlaylistWorks)
		if err != nil {
			return nil, err
		}
		q := u.Query()
		q.Set("id", playlistID)
		q.Set("page", strconv.Itoa(page))
		q.Set("pageSize", strconv.Itoa(pageSize))
		u.RawQuery = q.Encode()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		ctxLabel := fmt.Sprintf("播放列表 %s 第 %d 页", playlistID, page)
		data, err := c.doJSONMap(req, ctxLabel)
		if err != nil {
			return nil, err
		}

		rawWorks, ok := data["works"].([]any)
		if !ok {
			return nil, fmt.Errorf("%s：返回缺少 works 列表", ctxLabel)
		}
		for _, item := range rawWorks {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%s：作品列表中包含非对象条目", ctxLabel)
			}
			works = append(works, m)
		}

		if !hasMorePages(data, len(works), len(rawWorks), pageSize) {
			break
		}
		page++
	}

	return works, nil
}

// SearchWorks fetches every work matching a search expression or free-text keyword.
func (c *AsmrClient) SearchWorks(ctx context.Context, keyword string) ([]map[string]any, error) {
	var works []map[string]any
	page := 1

	for {
		endpoint := appendPathValue(c.cfg.Endpoints.Search, keyword)
		u, err := url.Parse(c.cfg.APIBaseURL + endpoint)
		if err != nil {
			return nil, err
		}
		q := u.Query()
		q.Set("page", strconv.Itoa(page))
		u.RawQuery = q.Encode()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		ctxLabel := fmt.Sprintf("搜索 %q 第 %d 页", keyword, page)
		data, err := c.doJSONMap(req, ctxLabel)
		if err != nil {
			return nil, err
		}

		rawWorks, ok := data["works"].([]any)
		if !ok {
			return nil, fmt.Errorf("%s：返回缺少 works 列表", ctxLabel)
		}
		for _, item := range rawWorks {
			m, ok := item.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("%s：搜索作品包含非对象条目", ctxLabel)
			}
			works = append(works, m)
		}

		if !hasMorePages(data, len(works), len(rawWorks), searchPageSize) {
			break
		}
		page++
	}

	return works, nil
}

// GetWorkMetadata returns normalized metadata for a single work code.
func (c *AsmrClient) GetWorkMetadata(ctx context.Context, code string) (WorkMetadata, error) {
	endpoint := appendPathValue(c.cfg.Endpoints.WorkInfo, code)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.APIBaseURL+endpoint, nil)
	if err != nil {
		return WorkMetadata{}, err
	}
	ctxLabel := fmt.Sprintf("作品元数据 %s", code)
	data, err := c.doJSONMap(req, ctxLabel)
	if err != nil {
		return WorkMetadata{}, err
	}

	workIDFloat, ok := data["id"].(float64)
	if !ok {
		return WorkMetadata{}, fmt.Errorf("%s：缺少整数 id 字段", ctxLabel)
	}
	workID := int(workIDFloat)

	title := stringOrDefault(data["title"], code)
	circle := stringOrDefault(data["name"], "unknown-circle")
	releaseDate := stringOrDefault(data["release"], "")
	year := extractYear(releaseDate)

	return WorkMetadata{
		Code:        strings.ToUpper(code),
		WorkID:      workID,
		Title:       title,
		Circle:      circle,
		ReleaseDate: releaseDate,
		Year:        year,
		Raw:         data,
	}, nil
}

// GetTracks returns the downloadable track tree for a work ID.
func (c *AsmrClient) GetTracks(ctx context.Context, workID int) ([]any, error) {
	endpoint := appendPathValue(c.cfg.Endpoints.Tracks, strconv.Itoa(workID))
	u, err := url.Parse(c.cfg.APIBaseURL + endpoint)
	if err != nil {
		return nil, err
	}
	if c.cfg.TracksVersion != nil {
		q := u.Query()
		q.Set("v", strconv.Itoa(*c.cfg.TracksVersion))
		u.RawQuery = q.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	ctxLabel := fmt.Sprintf("作品音轨 %d", workID)
	raw, err := c.doJSON(req, ctxLabel)
	if err != nil {
		return nil, err
	}
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s：返回格式不是数组", ctxLabel)
	}
	return list, nil
}

func (c *AsmrClient) doJSONMap(req *http.Request, ctxLabel string) (map[string]any, error) {
	raw, err := c.doJSON(req, ctxLabel)
	if err != nil {
		return nil, err
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s：返回格式不是 JSON 对象", ctxLabel)
	}
	return m, nil
}

func (c *AsmrClient) doJSON(req *http.Request, ctxLabel string) (any, error) {
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s 请求失败：%w", ctxLabel, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%s 读取响应失败：%w", ctxLabel, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		return nil, fmt.Errorf("%s HTTP %d：%s", ctxLabel, resp.StatusCode, snippet)
	}

	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, fmt.Errorf("%s JSON 解析失败：%w", ctxLabel, err)
	}
	return decoded, nil
}

func hasMorePages(data map[string]any, collected, lastPageCount, pageSize int) bool {
	if pag, ok := data["pagination"].(map[string]any); ok {
		if tc, ok := pag["totalCount"].(float64); ok {
			return collected < int(tc)
		}
	}
	return lastPageCount >= pageSize
}

func appendPathValue(endpoint, value string) string {
	return strings.TrimRight(endpoint, "/") + "/" + url.PathEscape(value)
}

func stringOrDefault(val any, def string) string {
	if s, ok := val.(string); ok && s != "" {
		return s
	}
	return def
}

func extractYear(releaseDate string) string {
	if len(releaseDate) >= 4 {
		prefix := releaseDate[:4]
		if _, err := strconv.Atoi(prefix); err == nil {
			return prefix
		}
	}
	return ""
}
