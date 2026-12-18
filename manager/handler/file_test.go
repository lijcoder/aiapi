package handler

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v4"
	_ "github.com/mattn/go-sqlite3"

	"github.com/lijcoder/aiapi/constant"
	"github.com/lijcoder/aiapi/manager/base"
	"github.com/lijcoder/aiapi/store"
	"github.com/lijcoder/aiapi/store/model"
)

func setupFileHandlerDB(t *testing.T) {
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
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func newUploadContext(t *testing.T, content []byte, user *model.User) (echo.Context, *httptest.ResponseRecorder) {
	t.Helper()
	body := &bytes.Buffer{}
	mw := multipart.NewWriter(body)
	fw, err := mw.CreateFormFile("file", "a.png")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/manager/files/upload/self", body)
	req.Header.Set(echo.HeaderContentType, mw.FormDataContentType())
	if user != nil {
		req = req.WithContext(base.WithAuth(req.Context(), user, nil))
	}
	rec := httptest.NewRecorder()
	return echo.New().NewContext(req, rec), rec
}

func userCtx(id int64) context.Context {
	return base.WithAuth(context.Background(), &model.User{ID: id, Account: "u"}, nil)
}

func decodeEnvelope(t *testing.T, rec *httptest.ResponseRecorder) (int, map[string]any) {
	t.Helper()
	var out struct {
		Code int            `json:"code"`
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode envelope: %v (body=%s)", err, rec.Body.String())
	}
	return out.Code, out.Data
}

func TestUploadFileRequiresLogin(t *testing.T) {
	setupFileHandlerDB(t)
	c, rec := newUploadContext(t, testPNG(t), nil)
	if err := UploadFileSelf(c); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}

func TestUploadFileRejectsNonImage(t *testing.T) {
	setupFileHandlerDB(t)
	c, rec := newUploadContext(t, []byte("not an image"), &model.User{ID: 1})
	if err := UploadFileSelf(c); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestUploadFileAcceptsVideo(t *testing.T) {
	setupFileHandlerDB(t)

	data := make([]byte, 20)
	binary.BigEndian.PutUint32(data[:4], 20)
	copy(data[4:8], "ftyp")
	copy(data[8:12], "isom")
	copy(data[16:20], "mp41")
	c, rec := newUploadContext(t, data, &model.User{ID: 1})
	if err := UploadFileSelf(c); err != nil {
		t.Fatalf("handler: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	code, dataOut := decodeEnvelope(t, rec)
	if code != 0 {
		t.Fatalf("upload code = %d, want 0", code)
	}
	item := dataOut["item"].(map[string]any)
	if item["mime"] != "video/mp4" || item["width"].(float64) != 0 || item["height"].(float64) != 0 {
		t.Fatalf("unexpected video item: %+v", item)
	}
}

func TestFileHandlersLifecycle(t *testing.T) {
	setupFileHandlerDB(t)

	// 上传
	c, rec := newUploadContext(t, testPNG(t), &model.User{ID: 1})
	if err := UploadFileSelf(c); err != nil {
		t.Fatalf("upload: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	code, data := decodeEnvelope(t, rec)
	if code != 0 {
		t.Fatalf("upload code = %d, want 0", code)
	}
	item := data["item"].(map[string]any)
	url := item["url"].(string)
	if len(url) < 4 || url[:3] != "/i/" {
		t.Fatalf("item.url = %q, want /i/ prefix", url)
	}
	id := int64(item["id"].(float64))

	// 自己列表
	resp, bizErr := ListFilesSelf(userCtx(1), &listFilesReq{})
	if bizErr != nil || len(resp.Items) != 1 || resp.Total != 1 {
		t.Fatalf("ListFilesSelf = %+v, %v", resp, bizErr)
	}
	if resp.UsedBytes <= 0 || resp.QuotaBytes <= 0 || resp.MaxSizeBytes <= 0 {
		t.Fatalf("unexpected usage fields: %+v", resp)
	}

	// 越权删除返回 404
	if _, bizErr := DeleteFileSelf(userCtx(2), &deleteFileReq{ID: id}); bizErr == nil || bizErr.Code != base.CodeNotFound {
		t.Fatalf("cross-owner delete = %+v, want CodeNotFound", bizErr)
	}

	// 本人删除
	if _, bizErr := DeleteFileSelf(userCtx(1), &deleteFileReq{ID: id}); bizErr != nil {
		t.Fatalf("owner delete = %+v", bizErr)
	}
	// 再删返回 404
	if _, bizErr := DeleteFileSelf(userCtx(1), &deleteFileReq{ID: id}); bizErr == nil || bizErr.Code != base.CodeNotFound {
		t.Fatalf("delete missing = %+v, want CodeNotFound", bizErr)
	}
}

func TestListFilesRequiresLogin(t *testing.T) {
	setupFileHandlerDB(t)
	if _, bizErr := ListFilesSelf(context.Background(), &listFilesReq{}); bizErr == nil || bizErr.Code != base.CodeUnauthorized {
		t.Fatalf("list without login = %+v, want CodeUnauthorized", bizErr)
	}
}
