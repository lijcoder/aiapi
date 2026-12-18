package service

import (
	"bytes"
	"encoding/binary"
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

func testMP4Header(major string, compatibles ...string) []byte {
	size := 16 + 4*len(compatibles)
	b := make([]byte, size)
	binary.BigEndian.PutUint32(b[:4], uint32(size))
	copy(b[4:8], "ftyp")
	copy(b[8:12], major)
	b[12] = 0x00
	b[13] = 0x00
	b[14] = 0x02
	b[15] = 0x00
	for i, brand := range compatibles {
		copy(b[16+4*i:], brand)
	}
	return b
}

var testWebMBytes = []byte{
	0x1A, 0x45, 0xDF, 0xA3, 0x9F, 0x42, 0x86, 0x81, 0x01, 0x42, 0xF7, 0x81, 0x01,
	0x42, 0xF2, 0x81, 0x04, 0x42, 0xF3, 0x81, 0x08, 0x42, 0x82, 0x84, 'w', 'e', 'b', 'm',
	0x42, 0x87, 0x81, 0x04, 0x42, 0x85, 0x81, 0x02,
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

func TestFileHostUploadVideo(t *testing.T) {
	setupFileHostTest(t)
	svc := NewFileHostService()
	cases := []struct {
		name string
		data []byte
		mime string
		ext  string
	}{
		{"mp4", testMP4Header("isom", "mp41"), "video/mp4", "mp4"},
		{"webm", testWebMBytes, "video/webm", "webm"},
		{"mov", testMP4Header("qt  ", "qt  "), "video/quicktime", "mov"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			item, err := svc.Upload(1, bytes.NewReader(tc.data))
			if err != nil {
				t.Fatalf("upload video: %v", err)
			}
			if item.Mime != tc.mime || item.Ext != tc.ext {
				t.Fatalf("item mime/ext = %s/%s, want %s/%s", item.Mime, item.Ext, tc.mime, tc.ext)
			}
			if item.Width != 0 || item.Height != 0 {
				t.Fatalf("video dimensions = %d×%d, want 0×0", item.Width, item.Height)
			}
			if item.Size != int64(len(tc.data)) {
				t.Fatalf("item size = %d, want %d", item.Size, len(tc.data))
			}
			_, f, err := svc.Open(item.Token)
			if err != nil {
				t.Fatalf("open video: %v", err)
			}
			defer f.Close()
			got, err := io.ReadAll(f)
			if err != nil || !bytes.Equal(got, tc.data) {
				t.Fatalf("video content mismatch, err=%v", err)
			}
		})
	}
}

func TestFileHostRejectsUnknownVideoContainer(t *testing.T) {
	setupFileHostTest(t)
	svc := NewFileHostService()
	// 合法 ftyp 但 brand 既不是 MP4 视频也不是 MOV（如 HEIC 图片）。
	if _, err := svc.Upload(1, bytes.NewReader(testMP4Header("heic", "mif1"))); !errors.Is(err, ErrFileUnsupported) {
		t.Fatalf("heic ftyp upload = %v, want ErrFileUnsupported", err)
	}
	// ftyp box 声明的长度超过实际文件，不能放行。
	truncated := testMP4Header("isom", "mp41")
	binary.BigEndian.PutUint32(truncated[:4], 64)
	if _, err := svc.Upload(1, bytes.NewReader(truncated)); !errors.Is(err, ErrFileUnsupported) {
		t.Fatalf("truncated ftyp upload = %v, want ErrFileUnsupported", err)
	}
	// 只有 4 个 EBML 魔数字节之外的随机文本不应被当作 WebM。
	if _, err := svc.Upload(1, bytes.NewReader([]byte("<html>not a video</html>"))); !errors.Is(err, ErrFileUnsupported) {
		t.Fatalf("html upload = %v, want ErrFileUnsupported", err)
	}
}

func TestFileHostVideoMimeWhitelist(t *testing.T) {
	setupFileHostTest(t)
	svc := NewFileHostService()
	if err := store.C().Setting().Create(&model.SystemSetting{
		Key:       constant.SettingKeyFileHostAllowedVideoMimes,
		Value:     `["video/mp4"]`,
		ValueType: constant.SettingValueTypeJSON,
	}); err != nil {
		t.Fatalf("set allowed video mimes: %v", err)
	}
	refreshFileSettings(t)

	if _, err := svc.Upload(1, bytes.NewReader(testMP4Header("isom", "mp41"))); err != nil {
		t.Fatalf("allowed mp4 upload: %v", err)
	}
	if _, err := svc.Upload(1, bytes.NewReader(testWebMBytes)); !errors.Is(err, ErrFileUnsupported) {
		t.Fatalf("disallowed webm upload = %v, want ErrFileUnsupported", err)
	}

	// 空数组表示明确禁止所有视频，不能回退到默认白名单。
	if err := store.C().Setting().UpdateValue(constant.SettingKeyFileHostAllowedVideoMimes, `[]`); err != nil {
		t.Fatalf("clear allowed video mimes: %v", err)
	}
	refreshFileSettings(t)
	if _, err := svc.Upload(1, bytes.NewReader(testMP4Header("isom", "mp41"))); !errors.Is(err, ErrFileUnsupported) {
		t.Fatalf("empty whitelist upload = %v, want ErrFileUnsupported", err)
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
