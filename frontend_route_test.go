package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v4"

	"github.com/lijcoder/aiapi/framework"
)

// TestProxyUnknownPathNotSwallowedBySPA 验证 /proxy 的 404 兜底注册在 SPA fallback 之前：
// 未识别的代理路径必须返回 JSON 404，而不是 index.html 200。
func TestProxyUnknownPathNotSwallowedBySPA(t *testing.T) {
	e := echo.New()
	framework.EchoInit(e)
	ServeFrontend(e)

	for _, path := range []string{
		"/proxy/default/openai/v1/nope",
		"/proxy/default/gemini/v1beta/models/gemini-2.5-flash:generateContent",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s = %d, want 404 (body=%s)", path, rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), "<html") {
			t.Fatalf("%s was swallowed by SPA fallback: %s", path, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"message":"not found"`) {
			t.Fatalf("%s body = %s", path, rec.Body.String())
		}
	}

	// 普通前端路由仍由 SPA fallback 返回 index.html
	req := httptest.NewRequest(http.MethodGet, "/some/spa/route", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<html") {
		t.Fatalf("spa fallback = %d %s", rec.Code, rec.Body.String())
	}
}
