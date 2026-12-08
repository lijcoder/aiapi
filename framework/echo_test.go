package framework

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v4"
	_ "github.com/mattn/go-sqlite3"

	"github.com/lijcoder/aiapi/constant"
	"github.com/lijcoder/aiapi/parser"
	"github.com/lijcoder/aiapi/service"
	"github.com/lijcoder/aiapi/store"
)

// setupEchoTest 初始化内存 SQLite（含用户/Key/模型种子数据）与 Echo 实例。
// Key 明文为 sk-test，鉴权按其 SHA-256 哈希比对。
func setupEchoTest(t *testing.T) *echo.Echo {
	t.Helper()
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	db.MustExec(`CREATE TABLE users (
		id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, account TEXT NOT NULL,
		password TEXT NOT NULL, totp_secret TEXT NOT NULL DEFAULT '', email TEXT NOT NULL DEFAULT '',
		budget REAL NOT NULL DEFAULT 0, unlimited INTEGER NOT NULL DEFAULT 0,
		enabled INTEGER DEFAULT 1, created_at DATETIME DEFAULT (datetime('now', 'localtime'))
	)`)
	db.MustExec(`CREATE TABLE api_keys (
		id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL,
		key_hash TEXT NOT NULL, key_show TEXT NOT NULL DEFAULT '', name TEXT DEFAULT '',
		budget REAL NOT NULL DEFAULT 0, unlimited INTEGER NOT NULL DEFAULT 0,
		enabled INTEGER DEFAULT 1, model_policy TEXT NOT NULL DEFAULT 'all',
		created_at DATETIME DEFAULT (datetime('now', 'localtime'))
	)`)
	db.MustExec(`CREATE TABLE apikey_model_access (
		id INTEGER PRIMARY KEY AUTOINCREMENT, api_key_id INTEGER NOT NULL, model_id INTEGER NOT NULL,
		created_at DATETIME DEFAULT (datetime('now', 'localtime')), UNIQUE(api_key_id, model_id)
	)`)
	db.MustExec(`CREATE TABLE models (
		id INTEGER PRIMARY KEY AUTOINCREMENT, provider TEXT NOT NULL, model TEXT NOT NULL,
		provider_model TEXT NOT NULL DEFAULT '',
		pricing_config TEXT NOT NULL DEFAULT '', max_context_tokens INTEGER DEFAULT 0,
		max_completion_tokens INTEGER DEFAULT 0, supports_text INTEGER NOT NULL DEFAULT 1,
		supports_image INTEGER NOT NULL DEFAULT 0, supports_video INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME DEFAULT (datetime('now', 'localtime'))
	)`)
	db.MustExec(`CREATE TABLE request_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT, api_key_id INTEGER NOT NULL DEFAULT 0,
		format TEXT NOT NULL, provider TEXT NOT NULL DEFAULT '', path TEXT NOT NULL,
		status_code INTEGER DEFAULT 0, request_headers TEXT DEFAULT '', request_body TEXT DEFAULT '',
		response_body TEXT DEFAULT '', model TEXT DEFAULT '', input_tokens INTEGER DEFAULT 0,
		output_tokens INTEGER DEFAULT 0, total_tokens INTEGER DEFAULT 0, error TEXT DEFAULT '',
		first_token_ms INTEGER DEFAULT 0, latency_ms INTEGER DEFAULT 0, created_at DATETIME DEFAULT (datetime('now', 'localtime'))
	)`)
	db.MustExec(`CREATE TABLE usage_records (
		id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL,
		api_key_id INTEGER NOT NULL DEFAULT 0, provider TEXT NOT NULL, model TEXT NOT NULL,
		input_tokens INTEGER NOT NULL DEFAULT 0, output_tokens INTEGER NOT NULL DEFAULT 0,
		total_tokens INTEGER NOT NULL DEFAULT 0, request_id TEXT DEFAULT '', stream INTEGER DEFAULT 0,
		cached_tokens INTEGER DEFAULT 0, reasoning_tokens INTEGER DEFAULT 0, cost REAL DEFAULT 0,
		unlimited INTEGER DEFAULT 0, pricing_snapshot TEXT NOT NULL DEFAULT '',
		first_token_ms INTEGER DEFAULT 0, latency_ms INTEGER DEFAULT 0,
		created_at DATETIME DEFAULT (datetime('now', 'localtime'))
	)`)
	db.MustExec(`CREATE TABLE providers (
		id INTEGER PRIMARY KEY AUTOINCREMENT, type TEXT NOT NULL,
		config TEXT NOT NULL DEFAULT '{}', enabled INTEGER DEFAULT 1,
		created_at DATETIME DEFAULT (datetime('now', 'localtime')),
		updated_at DATETIME DEFAULT (datetime('now', 'localtime'))
	)`)
	sum := sha256.Sum256([]byte("sk-test"))
	db.MustExec(`INSERT INTO users (name, account, password, unlimited) VALUES ('t', 't', 'x', 1)`)
	db.MustExec(`INSERT INTO api_keys (user_id, key_hash) VALUES (1, ?)`, hex.EncodeToString(sum[:]))
	db.MustExec(`INSERT INTO models (provider, model, pricing_config) VALUES ('default', 'gpt-4o', '{"version":1,"default_price":{"input_cache_hit":0,"input_cache_miss":0,"output":0},"rules":[]}')`)
	if err := store.Init(db); err != nil {
		t.Fatalf("store init: %v", err)
	}
	service.NewLocalCacheService().Set(service.CacheNameSystemSettings, constant.SettingKeyRequestLogEnabled, "true")
	t.Cleanup(func() {
		service.NewLocalCacheSettingService().Clear()
	})

	e := echo.New()
	EchoInit(e)
	return e
}

func serve(e *echo.Echo, method, path, auth string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestRouteModelsEndpointAnthropic(t *testing.T) {
	e := setupEchoTest(t)

	// anthropic 格式同路径 → 模型列表入口，响应为 Anthropic 格式；鉴权走 x-api-key 头
	req := httptest.NewRequest(http.MethodGet, "/proxy/default/anthropic/v1/models", nil)
	req.Header.Set("x-api-key", "sk-test")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("expect 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data []struct {
			Type string `json:"type"`
			ID   string `json:"id"`
		} `json:"data"`
		FirstID *string `json:"first_id"`
		HasMore bool    `json:"has_more"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if len(resp.Data) != 1 || resp.Data[0].Type != "model" || resp.Data[0].ID != "gpt-4o" {
		t.Fatalf("unexpected data: %s", rec.Body.String())
	}
	if resp.FirstID == nil || *resp.FirstID != "gpt-4o" || resp.HasMore {
		t.Fatalf("unexpected envelope: %s", rec.Body.String())
	}
}

func TestRouteModelsEndpoint(t *testing.T) {
	e := setupEchoTest(t)

	// GET v1/models → 模型列表入口，返回本地模型列表
	rec := serve(e, http.MethodGet, "/proxy/default/openai/v1/models", "Bearer sk-test")
	if rec.Code != 200 {
		t.Fatalf("expect 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Object string `json:"object"`
		Data   []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if resp.Object != "list" || len(resp.Data) != 1 || resp.Data[0].ID != "gpt-4o" {
		t.Fatalf("unexpected models response: %s", rec.Body.String())
	}

	// 模型列表端点不写请求日志
	var cnt int
	if err := store.C().Query(`SELECT COUNT(*) FROM request_logs`, nil).Get(&cnt); err != nil {
		t.Fatalf("count request logs: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("models endpoint should not write request_logs, got %d rows", cnt)
	}
}

func TestRouteModelsEndpointNonGetNotFound(t *testing.T) {
	e := setupEchoTest(t)

	// POST v1/models 不在白名单（models 只登记 GET）→ 路由兜底 404，不再落回转发链路
	rec := serve(e, http.MethodPost, "/proxy/default/openai/v1/models", "Bearer sk-test")
	if rec.Code != 404 {
		t.Fatalf("expect 404, got %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"message":"not found"`) {
		t.Fatalf("expect route not found, got %s", rec.Body.String())
	}

	// GET v1/models 无 Key → 401
	rec = serve(e, http.MethodGet, "/proxy/default/openai/v1/models", "")
	if rec.Code != 401 {
		t.Fatalf("expect 401, got %d", rec.Code)
	}

	// 两次请求都不写 request_logs：POST 未进 Pipeline，models 端点本身也不记
	var cnt int
	if err := store.C().Query(`SELECT COUNT(*) FROM request_logs`, nil).Get(&cnt); err != nil {
		t.Fatalf("count request logs: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("expect 0 request logs, got %d", cnt)
	}
}

func TestRouteVideoGenerationAndStatus(t *testing.T) {
	var gotMethod, gotPath, gotQuery, gotBody, gotAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":0,"data":{"id":"task-123","status":"processing"}}`))
	}))
	defer upstream.Close()

	e := setupEchoTest(t)
	cfgJSON, _ := json.Marshal(map[string]any{
		"domain": upstream.URL,
		"headers": map[string][]string{
			"Authorization": {"Bearer upstream-key"},
			"Content-Type":  {"application/json"},
		},
	})
	if _, err := store.C().Query(`INSERT INTO providers (type, config, enabled) VALUES ('kling', :cfg, 1)`, map[string]any{"cfg": string(cfgJSON)}).Exec(); err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	pricingCfg := `{"version":1,"default_price":{"input_cache_hit":0,"input_cache_miss":0,"output":0},"rules":[]}`
	if _, err := store.C().Query(`INSERT INTO models (provider, model, provider_model, pricing_config) VALUES ('kling', 'kling-4.0', 'kling-v4-upstream', :pricing)`, map[string]any{"pricing": pricingCfg}).Exec(); err != nil {
		t.Fatalf("insert model: %v", err)
	}

	// 1. 视频生成：校验模型、改写 provider_model、透传上游并写 request_logs（format=video-generation）
	req := httptest.NewRequest(http.MethodPost, "/proxy/kling/video-generation/v1/videos", bytes.NewBufferString(`{"model":"kling-4.0","prompt":"cat"}`))
	req.Header.Set("Authorization", "Bearer sk-test")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("video generation status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if gotMethod != http.MethodPost || gotPath != "/v1/videos" || gotAuth != "Bearer upstream-key" {
		t.Fatalf("upstream got method=%s path=%s auth=%s", gotMethod, gotPath, gotAuth)
	}
	if !strings.Contains(gotBody, `"model":"kling-v4-upstream"`) {
		t.Fatalf("expected rewritten model in upstream body, got %s", gotBody)
	}

	// 2. 视频生成缺少模型：被 AuthModel 拦截为 404
	req = httptest.NewRequest(http.MethodPost, "/proxy/kling/video-generation/v1/videos", bytes.NewBufferString(`{"prompt":"cat"}`))
	req.Header.Set("Authorization", "Bearer sk-test")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing model expect 404, got %d body=%s", rec.Code, rec.Body.String())
	}

	// 3. 状态查询：无 body / 无 model 也放行，query 参数原样透传
	gotMethod, gotPath, gotQuery, gotBody = "", "", "", ""
	req = httptest.NewRequest(http.MethodGet, "/proxy/kling/video-generation/v1/video/generations/task-123?id=task-123", nil)
	req.Header.Set("Authorization", "Bearer sk-test")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("video status code = %d, body = %s", rec.Code, rec.Body.String())
	}
	if gotMethod != http.MethodGet || gotPath != "/v1/video/generations/task-123" || gotQuery != "id=task-123" {
		t.Fatalf("upstream status got method=%s path=%s query=%s", gotMethod, gotPath, gotQuery)
	}

	// 4. 状态查询无 Key：401
	rec = serve(e, http.MethodGet, "/proxy/kling/video-generation/v1/video/generations/task-123?id=task-123", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("video status without key expect 401, got %d", rec.Code)
	}

	// 5. 四次请求均写入 request_logs，且 format 均为 video-generation
	var cnt int
	if err := store.C().Query(`SELECT COUNT(*) FROM request_logs WHERE format = :fmt`, map[string]any{"fmt": parser.FormatVideoGeneration}).Get(&cnt); err != nil {
		t.Fatalf("count video logs: %v", err)
	}
	if cnt != 4 {
		t.Fatalf("expect 4 video request logs, got %d", cnt)
	}
}

func TestRouteImageGenerationAndEdit(t *testing.T) {
	var gotMethod, gotPath, gotAuth, gotBody string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"created":1,"data":[{"url":"https://example.com/a.jpg","size":"2720x1536"}],"output_format":"jpeg","usage":{"generated_images":1,"total_tokens":7254,"input_tokens":3174,"output_tokens":4080},"request_id":"req-img-1"}`))
	}))
	defer upstream.Close()

	e := setupEchoTest(t)
	cfgJSON, _ := json.Marshal(map[string]any{
		"domain": upstream.URL,
		"headers": map[string][]string{
			"Authorization": {"Bearer upstream-key"},
			"Content-Type":  {"application/json"},
		},
	})
	if _, err := store.C().Query(`INSERT INTO providers (type, config, enabled) VALUES ('minimax', :cfg, 1)`, map[string]any{"cfg": string(cfgJSON)}).Exec(); err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	pricingCfg := `{"version":2,"timezone":"Asia/Shanghai","default_price":{"input_cache_hit":0,"input_cache_miss":0,"output":0},"rules":[]}`
	if _, err := store.C().Query(`INSERT INTO models (provider, model, provider_model, pricing_config, supports_image) VALUES ('minimax', 'MiniMax-H3-Image', 'MiniMax-H3-Image-upstream', :pricing, 1)`, map[string]any{"pricing": pricingCfg}).Exec(); err != nil {
		t.Fatalf("insert model: %v", err)
	}

	// 1. 文生图：白名单路径原样透传，模型改写生效，usage 写入 usage_records
	req := httptest.NewRequest(http.MethodPost, "/proxy/minimax/image-generation/v1/images/generations", bytes.NewBufferString(`{"model":"MiniMax-H3-Image","prompt":"cat"}`))
	req.Header.Set("Authorization", "Bearer sk-test")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("image generation status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if gotMethod != http.MethodPost || gotPath != "/v1/images/generations" || gotAuth != "Bearer upstream-key" {
		t.Fatalf("upstream got method=%s path=%s auth=%s", gotMethod, gotPath, gotAuth)
	}
	if !strings.Contains(gotBody, `"model":"MiniMax-H3-Image-upstream"`) {
		t.Fatalf("expected rewritten model in upstream body, got %s", gotBody)
	}
	if !strings.Contains(rec.Body.String(), `"request_id":"req-img-1"`) {
		t.Fatalf("upstream response should be passed through, got %s", rec.Body.String())
	}

	var usage struct {
		InputTokens  int    `db:"input_tokens"`
		OutputTokens int    `db:"output_tokens"`
		TotalTokens  int    `db:"total_tokens"`
		RequestID    string `db:"request_id"`
		Model        string `db:"model"`
	}
	if err := store.C().Query(`SELECT input_tokens, output_tokens, total_tokens, request_id, model FROM usage_records`, nil).Get(&usage); err != nil {
		t.Fatalf("select usage_records: %v", err)
	}
	if usage.InputTokens != 3174 || usage.OutputTokens != 4080 || usage.TotalTokens != 7254 ||
		usage.RequestID != "req-img-1" || usage.Model != "MiniMax-H3-Image" {
		t.Fatalf("unexpected usage record: %+v", usage)
	}

	// 2. 图片编辑：同一入口，路径由用户拼
	req = httptest.NewRequest(http.MethodPost, "/proxy/minimax/image-generation/v1/images/edits", bytes.NewBufferString(`{"model":"MiniMax-H3-Image","prompt":"replace","images":[{"image_url":"https://example.com/a.jpg"}]}`))
	req.Header.Set("Authorization", "Bearer sk-test")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("image edit status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if gotPath != "/v1/images/edits" {
		t.Fatalf("image edit upstream path = %s, want /v1/images/edits", gotPath)
	}

	// 3. 缺少 model：被 AuthModel 拦截为 404
	req = httptest.NewRequest(http.MethodPost, "/proxy/minimax/image-generation/v1/images/generations", bytes.NewBufferString(`{"prompt":"cat"}`))
	req.Header.Set("Authorization", "Bearer sk-test")
	rec = httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing model expect 404, got %d body=%s", rec.Code, rec.Body.String())
	}

	// 4. 三次请求都写 request_logs，format 固定为 image-generation
	var cnt int
	if err := store.C().Query(`SELECT COUNT(*) FROM request_logs WHERE format = :fmt`, map[string]any{"fmt": parser.FormatImageGeneration}).Get(&cnt); err != nil {
		t.Fatalf("count image logs: %v", err)
	}
	if cnt != 3 {
		t.Fatalf("expect 3 image request logs, got %d", cnt)
	}
}

func TestRouteForwardExplicitPath(t *testing.T) {
	var gotMethod, gotPath, gotAuth string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"chatcmpl-1","object":"chat.completion","model":"gpt-4o","choices":[],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`))
	}))
	defer upstream.Close()

	e := setupEchoTest(t)
	cfgJSON, _ := json.Marshal(map[string]any{
		"domain": upstream.URL,
		"headers": map[string][]string{
			"Authorization": {"Bearer upstream-key"},
			"Content-Type":  {"application/json"},
		},
	})
	if _, err := store.C().Query(`INSERT INTO providers (type, config, enabled) VALUES ('default', :cfg, 1)`, map[string]any{"cfg": string(cfgJSON)}).Exec(); err != nil {
		t.Fatalf("insert provider: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/proxy/default/openai/v1/chat/completions", bytes.NewBufferString(`{"model":"gpt-4o","messages":[{"role":"user","content":"hi"}]}`))
	req.Header.Set("Authorization", "Bearer sk-test")
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("chat completions status = %d, body = %s", rec.Code, rec.Body.String())
	}
	if gotMethod != http.MethodPost || gotPath != "/v1/chat/completions" || gotAuth != "Bearer upstream-key" {
		t.Fatalf("upstream got method=%s path=%s auth=%s", gotMethod, gotPath, gotAuth)
	}
	if !strings.Contains(rec.Body.String(), `"id":"chatcmpl-1"`) {
		t.Fatalf("upstream response should be passed through, got %s", rec.Body.String())
	}

	var logRow struct {
		Format string `db:"format"`
		Path   string `db:"path"`
	}
	if err := store.C().Query(`SELECT format, path FROM request_logs`, nil).Get(&logRow); err != nil {
		t.Fatalf("select request_logs: %v", err)
	}
	if logRow.Format != parser.FormatOpenAI || logRow.Path != "v1/chat/completions" {
		t.Fatalf("unexpected request log: %+v", logRow)
	}
}

func TestRouteUnknownPathNotFound(t *testing.T) {
	e := setupEchoTest(t)

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/proxy/default/openai/v1/nope"},
		{http.MethodPost, "/proxy/default/openai/nope"},
		{http.MethodPost, "/proxy/default/openai-responses/v1/nope"},
		{http.MethodPost, "/proxy/default/gemini/v1beta/models/gemini-2.5-flash:generateContent"},
		{http.MethodGet, "/proxy/default/openai/v1/models/extra"},
		{http.MethodGet, "/proxy/default/openai/v1/files"},
		{http.MethodPost, "/proxy/default/image/v1/images/generations"},
		{http.MethodPost, "/proxy/default/video/generation/v1/videos"},
	}
	for _, tc := range cases {
		rec := serve(e, tc.method, tc.path, "Bearer sk-test")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s = %d, want 404 (body=%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
		if ct := rec.Header().Get(echo.HeaderContentType); !strings.Contains(ct, "application/json") {
			t.Fatalf("%s %s content-type = %q, want json", tc.method, tc.path, ct)
		}
		if strings.Contains(rec.Body.String(), "<html") {
			t.Fatalf("%s %s was swallowed by SPA fallback: %s", tc.method, tc.path, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), `"message":"not found"`) {
			t.Fatalf("%s %s body = %s", tc.method, tc.path, rec.Body.String())
		}
	}

	// 未识别路径不鉴权、不进 Pipeline，因此不写 request_logs
	var cnt int
	if err := store.C().Query(`SELECT COUNT(*) FROM request_logs`, nil).Get(&cnt); err != nil {
		t.Fatalf("count request logs: %v", err)
	}
	if cnt != 0 {
		t.Fatalf("expect 0 request logs for unknown paths, got %d", cnt)
	}
}
