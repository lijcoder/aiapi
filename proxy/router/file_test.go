package router

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v4"
	_ "github.com/mattn/go-sqlite3"

	"github.com/lijcoder/aiapi/constant"
	"github.com/lijcoder/aiapi/service"
	"github.com/lijcoder/aiapi/store"
	"github.com/lijcoder/aiapi/store/model"
)

const (
	routeTestKey  = "sk-route-test"
	routeTestKey2 = "sk-route-test-2"
	routeBaseURL  = "https://img.test"
)

func setupRouterTest(t *testing.T) {
	t.Helper()
	ddl, err := os.ReadFile("../../sql/sqlite.sql")
	if err != nil {
		t.Fatalf("read ddl: %v", err)
	}
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatalf("apply ddl: %v", err)
	}
	if err := store.Init(db); err != nil {
		t.Fatalf("store init: %v", err)
	}
	oldDir := constant.DataDir
	constant.DataDir = t.TempDir()
	t.Cleanup(func() { constant.DataDir = oldDir })

	if _, err := db.Exec(`INSERT INTO users (id, name, account, password, unlimited, enabled) VALUES (1, 'u1', 'u1', 'x', 0, 1), (2, 'u2', 'u2', 'x', 0, 1)`); err != nil {
		t.Fatalf("seed users: %v", err)
	}
	for _, row := range []struct {
		id, userID int64
		key        string
	}{{1, 1, routeTestKey}, {2, 2, routeTestKey2}} {
		if _, err := db.Exec(`INSERT INTO api_keys (id, user_id, key_hash, key_show, enabled, model_policy) VALUES (?, ?, ?, ?, 1, 'all')`,
			row.id, row.userID, service.ApiKeyHash(row.key), "sk-route****test"); err != nil {
			t.Fatalf("seed api key: %v", err)
		}
	}
	if err := store.C().Setting().Create(&model.SystemSetting{
		Key: constant.SettingKeyFileHostPublicBaseURL, Value: routeBaseURL, ValueType: "string",
	}); err != nil {
		t.Fatalf("seed base url: %v", err)
	}
	if err := store.C().Setting().Create(&model.SystemSetting{
		Key: constant.SettingKeyProxyFileEnabled, Value: "true", ValueType: "bool",
	}); err != nil {
		t.Fatalf("seed proxy file switch: %v", err)
	}
	if err := store.C().Setting().Create(&model.SystemSetting{
		Key:       constant.SettingKeyCacheSyncKeys,
		Value:     `["file_host_enabled","file_host_ttl_hours","file_host_max_size_mb","file_host_user_quota_mb","file_host_public_base_url","file_host_allowed_mimes","proxy_file_enabled"]`,
		ValueType: "json",
	}); err != nil {
		t.Fatalf("seed cache_sync_keys: %v", err)
	}
	refreshSettings(t)
}

func refreshSettings(t *testing.T) {
	t.Helper()
	if err := service.NewLocalCacheSettingService().Refresh(); err != nil {
		t.Fatalf("refresh settings cache: %v", err)
	}
}

func newRouterEcho() *echo.Echo {
	e := echo.New()
	g := e.Group("/proxy")
	Register(g)
	return e
}

func tinyPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func doUpload(t *testing.T, e *echo.Echo, key string) *httptest.ResponseRecorder {
	t.Helper()
	body := &bytes.Buffer{}
	mw := multipart.NewWriter(body)
	fw, err := mw.CreateFormFile("file", "cat.png")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fw.Write(tinyPNG(t)); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/proxy/test/anthropic/v1/files", body)
	req.Header.Set(echo.HeaderContentType, mw.FormDataContentType())
	if key != "" {
		req.Header.Set("x-api-key", key)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func doRequest(e *echo.Echo, method, path, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if key != "" {
		req.Header.Set("x-api-key", key)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func decodeID(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var obj struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &obj); err != nil {
		t.Fatalf("decode id: %v (body=%s)", err, rec.Body.String())
	}
	return obj.ID
}

func TestFileRouteUploadGetContentDelete(t *testing.T) {
	setupRouterTest(t)
	e := newRouterEcho()

	rec := doUpload(t, e, routeTestKey)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status = %d (body=%s)", rec.Code, rec.Body.String())
	}
	id := decodeID(t, rec)
	if !strings.HasPrefix(id, routeBaseURL+"/i/") {
		t.Fatalf("id = %q, want absolute url", id)
	}
	var obj struct {
		Type     string `json:"type"`
		Filename string `json:"filename"`
		MimeType string `json:"mime_type"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &obj); err != nil {
		t.Fatalf("decode upload: %v", err)
	}
	if obj.Type != "file" || obj.Filename != "cat.png" || obj.MimeType != "image/png" {
		t.Fatalf("unexpected upload body: %+v", obj)
	}

	// 完整外链作为 file_id（显式路由是单段参数，完整外链必须 URL 编码）
	path := "/proxy/test/anthropic/v1/files/" + url.PathEscape(id)
	if rec := doRequest(e, http.MethodGet, path, routeTestKey); rec.Code != http.StatusOK {
		t.Fatalf("retrieve status = %d (body=%s)", rec.Code, rec.Body.String())
	}
	// 未编码的完整外链会被拆成多段路径，落到 /proxy/* 兜底 404
	if rec := doRequest(e, http.MethodGet, "/proxy/test/anthropic/v1/files/"+id, routeTestKey); rec.Code != http.StatusNotFound {
		t.Fatalf("unencoded absolute id = %d, want 404", rec.Code)
	}

	// 裸 token
	token := id[strings.LastIndex(id, "/")+1:]
	if rec := doRequest(e, http.MethodGet, "/proxy/test/anthropic/v1/files/"+token, routeTestKey); rec.Code != http.StatusOK {
		t.Fatalf("retrieve by token = %d", rec.Code)
	}

	// content
	rec = doRequest(e, http.MethodGet, path+"/content", routeTestKey)
	if rec.Code != http.StatusOK {
		t.Fatalf("content status = %d (body=%s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("content-type = %q", ct)
	}
	if rec.Body.Len() == 0 {
		t.Fatalf("content should not be empty")
	}

	// 跨用户 404
	if rec := doRequest(e, http.MethodGet, path, routeTestKey2); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-owner = %d, want 404", rec.Code)
	}

	// 删除
	if rec := doRequest(e, http.MethodDelete, path, routeTestKey); rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d (body=%s)", rec.Code, rec.Body.String())
	}
	if rec := doRequest(e, http.MethodGet, path, routeTestKey); rec.Code != http.StatusNotFound {
		t.Fatalf("after delete = %d, want 404", rec.Code)
	}
}

func TestFileRouteAuthAndList(t *testing.T) {
	setupRouterTest(t)
	e := newRouterEcho()

	// 无 key
	if rec := doUpload(t, e, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("no key upload = %d, want 401", rec.Code)
	}
	// 列表显式 404，不能落到 directProcess
	if rec := doRequest(e, http.MethodGet, "/proxy/test/anthropic/v1/files", routeTestKey); rec.Code != http.StatusNotFound {
		t.Fatalf("list = %d, want 404", rec.Code)
	}
	// 未支持的文件协议
	if rec := doRequest(e, http.MethodGet, "/proxy/test/openai/v1/files", routeTestKey); rec.Code != http.StatusNotFound {
		t.Fatalf("unsupported format = %d, want 404", rec.Code)
	}
}

func TestFileRouteRequiresBaseURL(t *testing.T) {
	setupRouterTest(t)
	if err := store.C().Setting().UpdateValue(constant.SettingKeyFileHostPublicBaseURL, ""); err != nil {
		t.Fatalf("clear base url: %v", err)
	}
	refreshSettings(t)
	rec := doUpload(t, newRouterEcho(), routeTestKey)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
	var body struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Error.Message != "service unavailable" {
		t.Fatalf("message = %q", body.Error.Message)
	}
}

func TestFileProxySwitch(t *testing.T) {
	setupRouterTest(t)
	e := newRouterEcho()

	// 默认开启：上传成功
	rec := doUpload(t, e, routeTestKey)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload with default switch = %d (body=%s)", rec.Code, rec.Body.String())
	}
	id := decodeID(t, rec)
	path := "/proxy/test/anthropic/v1/files/" + url.PathEscape(id)

	// 关闭文件接口总开关
	if err := store.C().Setting().UpdateValue(constant.SettingKeyProxyFileEnabled, "false"); err != nil {
		t.Fatalf("disable proxy file api: %v", err)
	}
	refreshSettings(t)

	// 上传、查询元数据、下载内容、删除全部 404
	if rec := doUpload(t, e, routeTestKey); rec.Code != http.StatusNotFound {
		t.Fatalf("upload when disabled = %d, want 404 (body=%s)", rec.Code, rec.Body.String())
	} else {
		var body struct {
			Type  string `json:"type"`
			Error struct {
				Type string `json:"type"`
			} `json:"error"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode disabled body: %v", err)
		}
		if body.Type != "error" || body.Error.Type != "not_found_error" {
			t.Fatalf("disabled error body = %+v", body)
		}
	}
	if rec := doRequest(e, http.MethodGet, path, routeTestKey); rec.Code != http.StatusNotFound {
		t.Fatalf("retrieve when disabled = %d, want 404", rec.Code)
	}
	if rec := doRequest(e, http.MethodGet, path+"/content", routeTestKey); rec.Code != http.StatusNotFound {
		t.Fatalf("content when disabled = %d, want 404", rec.Code)
	}
	if rec := doRequest(e, http.MethodDelete, path, routeTestKey); rec.Code != http.StatusNotFound {
		t.Fatalf("delete when disabled = %d, want 404", rec.Code)
	}

	// 重新开启后恢复
	if err := store.C().Setting().UpdateValue(constant.SettingKeyProxyFileEnabled, "true"); err != nil {
		t.Fatalf("enable proxy file api: %v", err)
	}
	refreshSettings(t)
	if rec := doRequest(e, http.MethodGet, path, routeTestKey); rec.Code != http.StatusOK {
		t.Fatalf("retrieve after re-enable = %d, want 200", rec.Code)
	}
}

func TestFileUploadInvalidMultipart(t *testing.T) {
	setupRouterTest(t)
	e := newRouterEcho()

	req := httptest.NewRequest(http.MethodPost, "/proxy/test/anthropic/v1/files", strings.NewReader(`{"file":"x"}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("x-api-key", routeTestKey)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
	var body struct {
		Type  string `json:"type"`
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Error.Type != "invalid_request_error" || body.Error.Message != "invalid multipart form" {
		t.Fatalf("body = %+v", body)
	}
}
