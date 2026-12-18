package filehost

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jmoiron/sqlx"
	"github.com/labstack/echo/v4"
	_ "github.com/mattn/go-sqlite3"

	"github.com/lijcoder/aiapi/constant"
	"github.com/lijcoder/aiapi/service"
	"github.com/lijcoder/aiapi/store"
)

func setupFileHost(t *testing.T) {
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
}

func serveToken(t *testing.T, token string) *httptest.ResponseRecorder {
	t.Helper()
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/i/"+token, nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetPath("/i/:token")
	c.SetParamNames("token")
	c.SetParamValues(token)
	if err := publicFile(c); err != nil {
		t.Fatalf("publicFile: %v", err)
	}
	return rec
}

func TestPublicFileNotFound(t *testing.T) {
	setupFileHost(t)
	if rec := serveToken(t, "invalid"); rec.Code != http.StatusNotFound {
		t.Fatalf("invalid token status = %d, want 404", rec.Code)
	}
	// 合法格式但不存在的 token
	if rec := serveToken(t, "AAAAAAAAAAAAAAAAAAAAAA"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown token status = %d, want 404", rec.Code)
	}
}

func TestPublicFileServesImage(t *testing.T) {
	setupFileHost(t)

	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	item, err := service.NewFileHostService().Upload(1, bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}

	rec := serveToken(t, item.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("Content-Type = %q, want image/png", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := rec.Header().Get("Cache-Control"); got == "" {
		t.Fatalf("Cache-Control should be set")
	}
	if !bytes.Equal(rec.Body.Bytes(), buf.Bytes()) {
		t.Fatalf("served body mismatch")
	}
}

func TestPublicFileServesVideo(t *testing.T) {
	setupFileHost(t)

	data := make([]byte, 20)
	binary.BigEndian.PutUint32(data[:4], 20)
	copy(data[4:8], "ftyp")
	copy(data[8:12], "isom")
	copy(data[16:20], "mp41")
	item, err := service.NewFileHostService().Upload(1, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("upload video: %v", err)
	}

	rec := serveToken(t, item.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "video/mp4" {
		t.Fatalf("Content-Type = %q, want video/mp4", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q, want nosniff", got)
	}
	if !bytes.Equal(rec.Body.Bytes(), data) {
		t.Fatalf("served video body mismatch")
	}
}
