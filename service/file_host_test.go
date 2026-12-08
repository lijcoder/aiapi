package service

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/lijcoder/aiapi/constant"
	"github.com/lijcoder/aiapi/store"
	"github.com/lijcoder/aiapi/store/model"
)

func setupFileHostTest(t *testing.T) *sqlx.DB {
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

	if err := store.C().Setting().Create(&model.SystemSetting{
		Key:       constant.SettingKeyCacheSyncKeys,
		Value:     `["file_host_enabled","file_host_ttl_hours","file_host_max_size_mb","file_host_user_quota_mb","file_host_public_base_url","file_host_allowed_mimes","proxy_file_enabled"]`,
		ValueType: "json",
	}); err != nil {
		t.Fatalf("seed cache_sync_keys: %v", err)
	}
	refreshFileSettings(t)
	return db
}

func refreshFileSettings(t *testing.T) {
	t.Helper()
	if err := NewLocalCacheSettingService().Refresh(); err != nil {
		t.Fatalf("refresh settings cache: %v", err)
	}
}

func tinyPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestProxyFileDisabledByDefault(t *testing.T) {
	setupFileHostTest(t)
	enabled, err := NewFileHostService().ProxyFileEnabled()
	if err != nil || enabled {
		t.Fatalf("ProxyFileEnabled = (%v, %v), want (false, nil)", enabled, err)
	}
}

func TestFileHostUploadOpenDelete(t *testing.T) {
	setupFileHostTest(t)
	svc := NewFileHostService()
	data := tinyPNG(t, 2, 2)

	item, err := svc.Upload(1, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if len(item.Token) != fileTokenLen {
		t.Fatalf("token len = %d, want %d", len(item.Token), fileTokenLen)
	}
	if item.Mime != "image/png" || item.Width != 2 || item.Height != 2 {
		t.Fatalf("unexpected item: %+v", item)
	}
	path := svc.objectPath(item.Sha256, item.Ext)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("object file missing: %v", err)
	}

	got, f, err := svc.Open(item.Token)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		t.Fatalf("read object: %v", err)
	}
	if !bytes.Equal(b, data) {
		t.Fatalf("object content mismatch")
	}
	if got.ID != item.ID {
		t.Fatalf("open id = %d, want %d", got.ID, item.ID)
	}

	url, err := svc.PublicURL(item.Token)
	if err != nil || url != "/i/"+item.Token {
		t.Fatalf("PublicURL = %q, %v", url, err)
	}

	if err := svc.Delete(item.ID, 1); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, _, err := svc.Open(item.Token); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("open after delete = %v, want ErrFileNotFound", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("object should be removed, stat err = %v", err)
	}
}

func TestFileHostDedup(t *testing.T) {
	setupFileHostTest(t)
	svc := NewFileHostService()
	data := tinyPNG(t, 3, 3)

	a, err := svc.Upload(1, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("upload a: %v", err)
	}
	b, err := svc.Upload(1, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("upload b: %v", err)
	}
	if a.Sha256 != b.Sha256 {
		t.Fatalf("same content should share sha256")
	}
	path := svc.objectPath(a.Sha256, a.Ext)

	if err := svc.Delete(a.ID, 1); err != nil {
		t.Fatalf("delete a: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("object should remain while b references it: %v", err)
	}
	if err := svc.Delete(b.ID, 1); err != nil {
		t.Fatalf("delete b: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("object should be removed after last reference, stat err = %v", err)
	}
}

func TestFileHostRejectsBadInput(t *testing.T) {
	setupFileHostTest(t)
	svc := NewFileHostService()

	if _, err := svc.Upload(1, bytes.NewReader([]byte("not an image"))); !errors.Is(err, ErrFileUnsupported) {
		t.Fatalf("text upload = %v, want ErrFileUnsupported", err)
	}
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	if _, err := svc.Upload(1, bytes.NewReader(svg)); !errors.Is(err, ErrFileUnsupported) {
		t.Fatalf("svg upload = %v, want ErrFileUnsupported", err)
	}

	if err := store.C().Setting().Create(&model.SystemSetting{
		Key: constant.SettingKeyFileHostMaxSizeMB, Value: "1", ValueType: "int",
	}); err != nil {
		t.Fatalf("set max size: %v", err)
	}
	refreshFileSettings(t)
	if _, err := svc.Upload(1, bytes.NewReader(bytes.Repeat([]byte("a"), 2<<20))); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("large upload = %v, want ErrFileTooLarge", err)
	}
}

func TestFileHostDisabled(t *testing.T) {
	setupFileHostTest(t)
	if err := store.C().Setting().Create(&model.SystemSetting{
		Key: constant.SettingKeyFileHostEnabled, Value: "false", ValueType: "bool",
	}); err != nil {
		t.Fatalf("disable: %v", err)
	}
	refreshFileSettings(t)
	if _, err := NewFileHostService().Upload(1, bytes.NewReader(tinyPNG(t, 1, 1))); !errors.Is(err, ErrFileHostDisabled) {
		t.Fatalf("upload when disabled = %v, want ErrFileHostDisabled", err)
	}
}

func TestFileHostExpiredNotReadable(t *testing.T) {
	db := setupFileHostTest(t)
	svc := NewFileHostService()

	item, err := svc.Upload(1, bytes.NewReader(tinyPNG(t, 1, 1)))
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	if _, err := db.Exec(`UPDATE files SET expires_at = ? WHERE id = ?`, time.Now().Add(-time.Second), item.ID); err != nil {
		t.Fatalf("expire row: %v", err)
	}
	if _, _, err := svc.Open(item.Token); !errors.Is(err, ErrFileNotFound) {
		t.Fatalf("open expired = %v, want ErrFileNotFound", err)
	}
}

func TestFileHostCleanupExpired(t *testing.T) {
	db := setupFileHostTest(t)
	svc := NewFileHostService()

	old, err := svc.Upload(1, bytes.NewReader(tinyPNG(t, 1, 1)))
	if err != nil {
		t.Fatalf("upload old: %v", err)
	}
	fresh, err := svc.Upload(2, bytes.NewReader(tinyPNG(t, 2, 2)))
	if err != nil {
		t.Fatalf("upload fresh: %v", err)
	}
	oldPath := svc.objectPath(old.Sha256, old.Ext)
	// 昨天 23:59:59 之前过期
	if _, err := db.Exec(`UPDATE files SET expires_at = ? WHERE id = ?`, time.Now().Add(-48*time.Hour), old.ID); err != nil {
		t.Fatalf("expire row: %v", err)
	}

	n, err := svc.CleanupExpired()
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if n != 1 {
		t.Fatalf("cleanup removed %d rows, want 1", n)
	}
	if got, _ := store.C().File().GetByToken(old.Token); got != nil {
		t.Fatalf("expired row should be deleted")
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("expired object should be removed, stat err = %v", err)
	}
	if got, _ := store.C().File().GetByToken(fresh.Token); got == nil {
		t.Fatalf("fresh row should remain")
	}
	if _, _, err := svc.Open(fresh.Token); err != nil {
		t.Fatalf("fresh file should still be readable: %v", err)
	}
}
