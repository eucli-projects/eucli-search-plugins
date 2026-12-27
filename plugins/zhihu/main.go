package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	protocolVersion    = 1
	pluginID           = "zhihu"
	pluginVersion      = "1.0.0"
	defaultBaseURL     = "https://developer.zhihu.com"
	searchTypeSite     = "zhihu_search"
	searchTypeGlobal   = "global_search"
	siteMaxResults     = 10
	globalMaxResults   = 20
	defaultReqTimeout  = 15 * time.Second
	maxWireBufferBytes = 4 * 1024 * 1024
)

type wireMessage struct {
	ProtocolVersion int             `json:"protocolVersion"`
	Type            string          `json:"type"`
	RequestID       string          `json:"requestId,omitempty"`
	PluginID        string          `json:"pluginId,omitempty"`
	HostVersion     string          `json:"hostVersion,omitempty"`
	Version         string          `json:"version,omitempty"`
	Capabilities    []string        `json:"capabilities,omitempty"`
	Payload         *executeRequest `json:"payload,omitempty"`
	OK              *bool           `json:"ok,omitempty"`
	Result          *executeResult  `json:"result,omitempty"`
	Error           *providerError  `json:"error,omitempty"`
}

type executeRequest struct {
	Operation    string         `json:"operation"`
	Query        string         `json:"query,omitempty"`
	Mode         string         `json:"mode,omitempty"`
	MaxResults   int            `json:"maxResults,omitempty"`
	TimeoutMs    int64          `json:"timeoutMs"`
	APIKey       string         `json:"apiKey,omitempty"`
	BaseURL      string         `json:"baseUrl,omitempty"`
	Options      map[string]any `json:"options,omitempty"`
	PluginConfig map[string]any `json:"pluginConfig,omitempty"`
}

type searchItem struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Snippet     string `json:"snippet,omitempty"`
	Content     string `json:"content,omitempty"`
	PublishedAt string `json:"publishedAt,omitempty"`
	Author      string `json:"author,omitempty"`
}

type executeResult struct {
	Items    []searchItem   `json:"items,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

type providerError struct {
	Category   string `json:"category"`
	Code       string `json:"code,omitempty"`
	Message    string `json:"message"`
	StatusCode int    `json:"statusCode,omitempty"`
}

type zhihuAPIResponse struct {
	Code    int    `json:"Code"`
	Message string `json:"Message"`
	Data    struct {
		Items []struct {
			Title        string `json:"Title"`
			URL          string `json:"Url"`
			AuthorName   string `json:"AuthorName"`
			ContentText  string `json:"ContentText"`
			VoteUpCount  int    `json:"VoteUpCount"`
			CommentCount int    `json:"CommentCount"`
			EditTime     any    `json:"EditTime"`
		} `json:"Items"`
	} `json:"Data"`
}

func main() {
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}}
	if err := serveStdio(os.Stdin, os.Stdout, client, time.Now); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "zhihu plugin error: %v\n", err)
		os.Exit(1)
	}
}

func serveStdio(in io.Reader, out io.Writer, client *http.Client, clock func() time.Time) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), maxWireBufferBytes)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var msg wireMessage
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			return fmt.Errorf("decode wire message: %w", err)
		}
		if msg.ProtocolVersion != protocolVersion {
			return fmt.Errorf("unsupported protocolVersion %d", msg.ProtocolVersion)
		}
		switch msg.Type {
		case "hello":
			if err := enc.Encode(wireMessage{
				ProtocolVersion: protocolVersion,
				Type:            "ready",
				PluginID:        pluginID,
				Version:         pluginVersion,
				Capabilities:    []string{"search"},
			}); err != nil {
				return err
			}
		case "search":
			reply := handleSearch(msg, client, clock)
			if err := enc.Encode(reply); err != nil {
				return err
			}
		case "health":
			ok := true
			if err := enc.Encode(wireMessage{
				ProtocolVersion: protocolVersion,
				Type:            "result",
				RequestID:       msg.RequestID,
				OK:              &ok,
				Result:          &executeResult{Metadata: map[string]any{"healthy": true}},
			}); err != nil {
				return err
			}
		case "cancel":
			continue
		case "stop":
			return nil
		default:
			ok := false
			if err := enc.Encode(wireMessage{
				ProtocolVersion: protocolVersion,
				Type:            "result",
				RequestID:       msg.RequestID,
				OK:              &ok,
				Error:           &providerError{Category: "protocol", Message: fmt.Sprintf("unsupported message type %q", msg.Type)},
			}); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

func handleSearch(msg wireMessage, client *http.Client, clock func() time.Time) wireMessage {
	if msg.Payload == nil {
		return errReply(msg.RequestID, &providerError{Category: "invalid", Message: "missing search payload"})
	}
	res, pErr := runZhihuSearch(*msg.Payload, client, clock)
	if pErr != nil {
		return errReply(msg.RequestID, pErr)
	}
	ok := true
	return wireMessage{
		ProtocolVersion: protocolVersion,
		Type:            "result",
		RequestID:       msg.RequestID,
		OK:              &ok,
		Result:          &res,
	}
}

func runZhihuSearch(req executeRequest, client *http.Client, clock func() time.Time) (executeResult, *providerError) {
	secret := strings.TrimSpace(req.APIKey)
	if secret == "" {
		return executeResult{}, &providerError{Category: "auth", Code: "MISSING_SECRET", Message: "缺少知乎 Access Secret"}
	}
	searchType, err := resolveSearchType(req)
	if err != nil {
		return executeResult{}, &providerError{Category: "invalid", Message: err.Error()}
	}
	maxLimit := siteMaxResults
	endpointPath := "/api/v1/content/zhihu_search"
	if searchType == searchTypeGlobal {
		maxLimit = globalMaxResults
		endpointPath = "/api/v1/content/global_search"
	}
	count := req.MaxResults
	if count <= 0 {
		count = 5
	}
	if count > maxLimit {
		count = maxLimit
	}

	baseURL := strings.TrimRight(firstNonEmpty(req.BaseURL, mapString(req.PluginConfig, "baseUrl"), defaultBaseURL), "/")
	targetURL, err := buildZhihuURL(baseURL+endpointPath, req.Query, count)
	if err != nil {
		return executeResult{}, &providerError{Category: "invalid", Message: err.Error()}
	}

	budget := defaultReqTimeout
	if req.TimeoutMs > 0 {
		budget = time.Duration(req.TimeoutMs) * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return executeResult{}, &providerError{Category: "invalid", Message: err.Error()}
	}
	httpReq.Header.Set("Authorization", "Bearer "+secret)
	httpReq.Header.Set("X-Request-Timestamp", fmt.Sprint(clock().Unix()))

	resp, err := client.Do(httpReq)
	if err != nil {
		cat := "upstream"
		if ctx.Err() != nil {
			cat = "timeout"
		}
		return executeResult{}, &providerError{Category: cat, Message: fmt.Sprintf("知乎搜索请求失败: %v", err)}
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxWireBufferBytes))
	if err != nil {
		return executeResult{}, &providerError{Category: "upstream", Message: fmt.Sprintf("读取知乎响应失败: %v", err)}
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return executeResult{}, classifyZhihuHTTPError(resp.StatusCode, body)
	}
	return decodeZhihuResponse(body, searchType)
}

func resolveSearchType(req executeRequest) (string, error) {
	raw := firstNonEmpty(mapString(req.Options, "zhihuSearchType"), mapString(req.PluginConfig, "zhihuSearchType"), searchTypeSite)
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "zhihu_search", "zhihu", "site":
		return searchTypeSite, nil
	case "global_search", "global", "all":
		return searchTypeGlobal, nil
	default:
		return "", fmt.Errorf("未知 zhihuSearchType %q（可选 zhihu_search | global_search）", raw)
	}
}

func buildZhihuURL(endpoint, query string, count int) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("非法知乎接口地址 %q", endpoint)
	}
	q := u.Query()
	q.Set("Query", query)
	q.Set("Count", fmt.Sprint(count))
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func classifyZhihuHTTPError(status int, body []byte) *providerError {
	cat := "upstream"
	switch status {
	case 401, 403:
		cat = "auth"
	case 402:
		cat = "quota"
	case 429:
		cat = "rate_limit"
	}
	return &providerError{
		Category:   cat,
		StatusCode: status,
		Message:    fmt.Sprintf("HTTP %d: %s", status, strings.TrimSpace(string(body))),
	}
}

func decodeZhihuResponse(body []byte, searchType string) (executeResult, *providerError) {
	var raw zhihuAPIResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return executeResult{}, &providerError{Category: "upstream", Message: fmt.Sprintf("解析知乎 JSON 失败: %v", err)}
	}
	if raw.Code != 0 {
		return executeResult{}, &providerError{
			Category: "upstream",
			Code:     fmt.Sprint(raw.Code),
			Message:  fmt.Sprintf("知乎接口返回错误码 %d: %s", raw.Code, raw.Message),
		}
	}
	items := make([]searchItem, 0, len(raw.Data.Items))
	for _, it := range raw.Data.Items {
		snippet := strings.TrimSpace(it.ContentText)
		if searchType == searchTypeSite && (it.VoteUpCount > 0 || it.CommentCount > 0) {
			snippet = fmt.Sprintf("[赞同 %d · 评论 %d] %s", it.VoteUpCount, it.CommentCount, snippet)
		}
		items = append(items, searchItem{
			Title:       strings.TrimSpace(it.Title),
			URL:         strings.TrimSpace(it.URL),
			Author:      strings.TrimSpace(it.AuthorName),
			Snippet:     snippet,
			Content:     strings.TrimSpace(it.ContentText),
			PublishedAt: editTimeString(it.EditTime),
		})
	}
	return executeResult{
		Items: items,
		Metadata: map[string]any{
			"searchType": searchType,
			"code":       raw.Code,
			"apiMessage": raw.Message,
		},
	}, nil
}

func editTimeString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(t)
	case float64:
		if t == 0 {
			return ""
		}
		return fmt.Sprintf("%.0f", t)
	default:
		return fmt.Sprint(t)
	}
}

func errReply(reqID string, pe *providerError) wireMessage {
	ok := false
	return wireMessage{
		ProtocolVersion: protocolVersion,
		Type:            "result",
		RequestID:       reqID,
		OK:              &ok,
		Error:           pe,
	}
}

func mapString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
