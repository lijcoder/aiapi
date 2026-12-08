package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestProxyRoutesAreExplicit 钉住路由表：除 /proxy/* 的 404 兜底外不允许任何通配路径，
// 每条路由的 method 都必须显式登记，且文档承诺的入口一个都不能少。
func TestProxyRoutesAreExplicit(t *testing.T) {
	e := newRouterEcho()

	want := map[string]bool{
		"POST /proxy/:provider/openai/v1/chat/completions":                   false,
		"GET /proxy/:provider/openai/v1/models":                              false,
		"POST /proxy/:provider/openai-responses/v1/responses":                false,
		"GET /proxy/:provider/openai-responses/v1/models":                    false,
		"POST /proxy/:provider/anthropic/v1/messages":                        false,
		"GET /proxy/:provider/anthropic/v1/models":                           false,
		"POST /proxy/:provider/anthropic/v1/files":                           false,
		"GET /proxy/:provider/anthropic/v1/files":                            false,
		"GET /proxy/:provider/anthropic/v1/files/:fileID":                    false,
		"DELETE /proxy/:provider/anthropic/v1/files/:fileID":                 false,
		"GET /proxy/:provider/anthropic/v1/files/:fileID/content":            false,
		"POST /proxy/:provider/image-generation/v1/images/generations":       false,
		"POST /proxy/:provider/image-generation/v1/images/edits":             false,
		"POST /proxy/:provider/video-generation/v1/videos":                   false,
		"GET /proxy/:provider/video-generation/v1/video/generations/:taskID": false,
	}
	catchAll := map[string]bool{}
	extra := map[string]bool{}

	for _, r := range e.Routes() {
		if r.Path == "/proxy/*" {
			catchAll[r.Method] = true
			continue
		}
		if strings.Contains(r.Path, "*") {
			t.Errorf("unexpected passthrough wildcard route: %s %s", r.Method, r.Path)
			continue
		}
		key := r.Method + " " + r.Path
		if _, ok := want[key]; !ok {
			extra[key] = true
			continue
		}
		want[key] = true
	}

	for key, seen := range want {
		if !seen {
			t.Errorf("missing route: %s", key)
		}
	}
	for key := range extra {
		t.Errorf("unexpected route: %s", key)
	}
	for _, method := range catchAllMethods {
		if !catchAll[method] {
			t.Errorf("missing /proxy/* 404 catch-all for method %s", method)
		}
	}
	if len(catchAll) != len(catchAllMethods) {
		t.Errorf("catch-all methods = %d, want %d", len(catchAll), len(catchAllMethods))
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
		{http.MethodPost, "/proxy/test/image/v1/images/generations"},
		{http.MethodPost, "/proxy/test/video/generation/v1/videos"},
		// 路径已登记但 method 未登记，也必须 404
		{http.MethodGet, "/proxy/test/openai/v1/chat/completions"},
		{http.MethodPut, "/proxy/test/openai/v1/chat/completions"},
		{http.MethodPost, "/proxy/test/anthropic/v1/models"},
		{http.MethodPut, "/proxy/test/anthropic/v1/files/token"},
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
