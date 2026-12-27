package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestZhihuStdioProtocolHandshakeAndSiteGlobalSearch(t *testing.T) {
	var seenPath, seenAuth, seenTS, seenQuery, seenCount string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenPath = r.URL.Path
		seenAuth = r.Header.Get("Authorization")
		seenTS = r.Header.Get("X-Request-Timestamp")
		seenQuery = r.URL.Query().Get("Query")
		seenCount = r.URL.Query().Get("Count")
		_, _ = w.Write([]byte(`{
			"Code": 0,
			"Message": "ok",
			"Data": {
				"Items": [
					{
						"Title": "Go 插件化设计实践",
						"Url": "https://www.zhihu.com/question/12345",
						"AuthorName": "龙娘架构师",
						"ContentText": "按协议解耦宿主与供应商插件。",
						"VoteUpCount": 128,
						"CommentCount": 19,
						"EditTime": 1735200000
					}
				]
			}
		}`))
	}))
	defer srv.Close()

	fixedClock := func() time.Time { return time.Unix(1735200123, 0) }
	msgs := []wireMessage{
		{ProtocolVersion: 1, Type: "hello", PluginID: "zhihu", HostVersion: "0.1.0"},
		{
			ProtocolVersion: 1,
			Type:            "search",
			RequestID:       "req-1",
			Payload: &executeRequest{
				Operation:  "search",
				Query:      "Go 插件化",
				MaxResults: 15, // exceeds site max 10 -> clamped to 10
				TimeoutMs:  5000,
				APIKey:     "zhihu-secret-token",
				BaseURL:    srv.URL,
				Options:    map[string]any{"zhihuSearchType": "site"},
			},
		},
		{ProtocolVersion: 1, Type: "stop"},
	}
	var inBuf bytes.Buffer
	for _, m := range msgs {
		raw, _ := json.Marshal(m)
		inBuf.Write(raw)
		inBuf.WriteByte('\n')
	}

	var outBuf bytes.Buffer
	if err := serveStdio(&inBuf, &outBuf, srv.Client(), fixedClock); err != nil {
		t.Fatalf("serveStdio failed: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(outBuf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 wire replies (ready + result), got %d:\n%s", len(lines), outBuf.String())
	}

	var ready wireMessage
	if err := json.Unmarshal([]byte(lines[0]), &ready); err != nil || ready.Type != "ready" || ready.PluginID != "zhihu" {
		t.Fatalf("invalid ready reply: %s", lines[0])
	}
	var result wireMessage
	if err := json.Unmarshal([]byte(lines[1]), &result); err != nil || result.OK == nil || !*result.OK {
		t.Fatalf("invalid search reply: %s", lines[1])
	}
	if seenPath != "/api/v1/content/zhihu_search" || seenAuth != "Bearer zhihu-secret-token" || seenTS != "1735200123" || seenQuery != "Go 插件化" || seenCount != "10" {
		t.Fatalf("unexpected upstream request: path=%q auth=%q ts=%q q=%q count=%q", seenPath, seenAuth, seenTS, seenQuery, seenCount)
	}
	if len(result.Result.Items) != 1 || !strings.Contains(result.Result.Items[0].Snippet, "赞同 128") {
		t.Fatalf("unexpected normalized zhihu items: %+v", result.Result.Items)
	}
}
