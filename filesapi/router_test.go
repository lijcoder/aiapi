package filesapi

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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

const testAPIKey = "sk-test-files-api"

func setupAPI(t *testing.T) {
	t.Helper()
	ddl, err := os.ReadFile("../sql/sqlite.sql")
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
		id     int64
		userID int64
		key    string
	}{{1, 1, testAPIKey}, {2, 2, testAPIKey + "-2"}} {
		if _, err := db.Exec(`INSERT INTO api_keys (id, user_id, key_hash, key_show, enabled, model_policy) VALUES (?, ?, ?, ?, 1, 'all')`,
			row.id, row.userID, service.ApiKeyHash(row.key), "sk-test-files"); err != nil {
			t.Fatalf("seed api key: %v", err)
		}
	}

	if err := store.C().Setting().Create(&model.SystemSetting{
		Key: constant.SettingKeyFileHostPublicBaseURL, Value: "https://img.test", ValueType: "string",
	}); err != nil {
		t.Fatalf("seed base url: %v", err)
	}
}

func newEcho() *echo.Echo {
	e := echo.New()
	Register(e)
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
	req := httptest.NewRequest(http.MethodPost, "/anthropic/v1/files", body)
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

func parseFileObject(t *testing.T, rec *httptest.ResponseRecorder) fileObject {
	t.Helper()
	var out fileObject
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode file object: %v (body=%s)", err, rec.Body.String())
	}
	return out
}

func TestUploadRequiresAPIKey(t *testing.T) {
	setupAPI(t)
	rec := doUpload(t, newEcho(), "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body=%s)", rec.Code, rec.Body.String())
	}
	var body anthropicErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if body.Type != "error" || body.Error.Type != "authentication_error" {
		t.Fatalf("error body = %+v", body)
	}
}

func TestUploadGetContentDelete(t *testing.T) {
	setupAPI(t)
	e := newEcho()

	rec := doUpload(t, e, testAPIKey)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	obj := parseFileObject(t, rec)
	if obj.Type != "file" || obj.Filename != "cat.png" || obj.MimeType != "image/png" {
		t.Fatalf("unexpected object: %+v", obj)
	}
	if !strings.HasPrefix(obj.ID, "https://img.test/i/") {
		t.Fatalf("id = %q, want absolute url", obj.ID)
	}
	if !obj.Downloadable || obj.SizeBytes <= 0 || obj.CreatedAt == "" {
		t.Fatalf("unexpected object fields: %+v", obj)
	}

	// GET 元数据：用完整 URL 作为 file_id
	rec = doRequest(e, http.MethodGet, "/anthropic/v1/files/"+obj.ID, testAPIKey)
	if rec.Code != http.StatusOK {
		t.Fatalf("get status = %d (body=%s)", rec.Code, rec.Body.String())
	}
	if got := parseFileObject(t, rec); got.ID != obj.ID {
		t.Fatalf("get id = %q, want %q", got.ID, obj.ID)
	}

	// GET 元数据：裸 token
	token := obj.ID[strings.LastIndex(obj.ID, "/")+1:]
	if rec = doRequest(e, http.MethodGet, "/anthropic/v1/files/"+token, testAPIKey); rec.Code != http.StatusOK {
		t.Fatalf("get by token = %d", rec.Code)
	}

	// GET 内容
	rec = doRequest(e, http.MethodGet, "/anthropic/v1/files/"+obj.ID+"/content", testAPIKey)
	if rec.Code != http.StatusOK {
		t.Fatalf("content status = %d (body=%s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("content-type = %q", ct)
	}
	if rec.Body.Len() != int(obj.SizeBytes) {
		t.Fatalf("content length = %d, want %d", rec.Body.Len(), obj.SizeBytes)
	}

	// 另一个 API Key 不能读
	if rec = doRequest(e, http.MethodGet, "/anthropic/v1/files/"+token, testAPIKey+"-2"); rec.Code != http.StatusNotFound {
		t.Fatalf("cross-owner get = %d, want 404", rec.Code)
	}

	// DELETE
	rec = doRequest(e, http.MethodDelete, "/anthropic/v1/files/"+obj.ID, testAPIKey)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d (body=%s)", rec.Code, rec.Body.String())
	}
	var deleted fileDeletedObject
	if err := json.Unmarshal(rec.Body.Bytes(), &deleted); err != nil {
		t.Fatalf("decode delete: %v", err)
	}
	if !deleted.Deleted || deleted.Type != "file_deleted" || deleted.ID != obj.ID {
		t.Fatalf("delete body = %+v", deleted)
	}

	if rec = doRequest(e, http.MethodGet, "/anthropic/v1/files/"+token, testAPIKey); rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete = %d, want 404", rec.Code)
	}
}

func TestListNotSupported(t *testing.T) {
	setupAPI(t)
	rec := doRequest(newEcho(), http.MethodGet, "/anthropic/v1/files", testAPIKey)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("list status = %d, want 404", rec.Code)
	}
}

func TestUploadRejectsWhenBaseURLMissing(t *testing.T) {
	setupAPI(t)
	// 覆盖为未配置
	if err := store.C().Setting().UpdateValue(constant.SettingKeyFileHostPublicBaseURL, ""); err != nil {
		t.Fatalf("clear base url: %v", err)
	}
	rec := doUpload(t, newEcho(), testAPIKey)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
	var body anthropicErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if body.Error.Message != "service unavailable" {
		t.Fatalf("message = %q, want service unavailable", body.Error.Message)
	}
}
