package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestProxyRoutesAreExplicit 钉住路由表：除 /proxy/* 的 404 兜底外不允许任何通配路由，
// 且文档承诺的入口都必须登记在表里。
func TestProxyRoutesAreExplicit(t *testing.T) {
	e := newRouterEcho()

	want := map[string]bool{
		"/proxy/:provider/openai/v1/chat/completions":                false,
		"/proxy/:provider/openai/v1/models":                          false,
		"/proxy/:provider/openai-responses/v1/responses":             false,
		"/proxy/:provider/openai-responses/v1/models":                false,
		"/proxy/:provider/anthropic/v1/messages":                     false,
		"/proxy/:provider/anthropic/v1/models":                       false,
		"/proxy/:provider/anthropic/v1/files":                        false,
		"/proxy/:provider/anthropic/v1/files/:fileID":                false,
		"/proxy/:provider/anthropic/v1/files/:fileID/content":        false,
		"/proxy/:provider/image/v1/images/generations":               false,
		"/proxy/:provider/image/v1/images/edits":                     false,
		"/proxy/:provider/video/generation/v1/videos":                false,
		"/proxy/:provider/video/status/v1/video/generations/:taskID": false,
	}

	hasCatchAll := false
	for _, r := range e.Routes() {
		if r.Path == "/proxy/*" {
			hasCatchAll = true
			continue
		}
		if strings.Contains(r.Path, "*") {
			t.Errorf("unexpected passthrough wildcard route: %s %s", r.Method, r.Path)
		}
		if _, ok := want[r.Path]; ok {
			want[r.Path] = true
		}
	}
	if !hasCatchAll {
		t.Error("missing /proxy/* 404 catch-all")
	}
	for path, seen := range want {
		if !seen {
			t.Errorf("missing route: %s", path)
		}
	}
}

func TestProxyUnknownPathsReturn404(t *testing.T) {
	e := newRouterEcho()

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/proxy/test/openai/v1/nope"},
		{http.MethodPost, "/proxy/test/openai/nope"},
		{http.MethodPost, "/proxy/test/gemini/v1beta/models/gemini-2.5-flash:generateContent"},
		{http.MethodGet, "/proxy/test/openai/v1/models/extra"},
		{http.MethodGet, "/proxy/test/openai/v1/files"},
		{http.MethodGet, "/proxy/test/anthropic/v1beta/files"},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s = %d, want 404 (body=%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"message":"not found"`) {
			t.Fatalf("%s %s body = %s", tc.method, tc.path, rec.Body.String())
		}
	}
}
