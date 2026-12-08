package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestProxyRoutesAreExplicit 钉住路由表：除 /proxy/* 兜底与文件 ID 尾部 * 外不允许通配路径，
// 每条路由的 method 都必须显式登记，且文档承诺的入口一个都不能少。
func TestProxyRoutesAreExplicit(t *testing.T) {
	e := newRouterEcho()
	const fileIDWildcard = "/proxy/:provider/anthropic/v1/files/*"

	want := map[string]bool{
		"POST /proxy/:provider/openai/v1/chat/completions":                   false,
		"GET /proxy/:provider/openai/v1/models":                              false,
		"POST /proxy/:provider/openai-responses/v1/responses":                false,
		"GET /proxy/:provider/openai-responses/v1/models":                    false,
		"POST /proxy/:provider/anthropic/v1/messages":                        false,
		"GET /proxy/:provider/anthropic/v1/models":                           false,
		"POST /proxy/:provider/anthropic/v1/files":                           false,
		"GET /proxy/:provider/anthropic/v1/files":                            false,
		"GET " + fileIDWildcard:                                              false,
		"DELETE " + fileIDWildcard:                                           false,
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
		if strings.Contains(r.Path, "*") && r.Path != fileIDWildcard {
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
	if !catchAll[http.MethodGet] {
		t.Error("missing GET /proxy/* 404 catch-all")
	}
	if !catchAll[http.MethodPost] {
		t.Error("missing POST /proxy/* 404 catch-all")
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
		// 确定性路径的未登记方法不会进入 Pipeline
		{http.MethodGet, "/proxy/test/openai/v1/chat/completions"},
		{http.MethodPut, "/proxy/test/openai/v1/chat/completions"},
		{http.MethodPost, "/proxy/test/anthropic/v1/models"},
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

func TestProxyFileIDWrongMethodReturns405(t *testing.T) {
	e := newRouterEcho()

	// 文件 ID 尾部是 *，PUT 命中路径节点但没有登记方法，按 HTTP 语义返回 405
	req := httptest.NewRequest(http.MethodPut, "/proxy/test/anthropic/v1/files/token", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("PUT file id = %d, want 405 (body=%s)", rec.Code, rec.Body.String())
	}
}
