package store

import (
	"os"
	"testing"
	"time"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/lijcoder/aiapi/store/model"
)

func setupFileTestDB(t *testing.T) {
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
	if err := Init(db); err != nil {
		t.Fatalf("store init: %v", err)
	}
}

func newTestFile(token, sha string, size int64, ownerID int64, expiresAt time.Time) *model.File {
	return &model.File{
		Token:     token,
		Sha256:    sha,
		Ext:       "png",
		Mime:      "image/png",
		Size:      size,
		Width:     10,
		Height:    10,
		OwnerID:   ownerID,
		ExpiresAt: expiresAt,
	}
}

func TestFileStoreCreateAndQuota(t *testing.T) {
	setupFileTestDB(t)
	fs := C().File()

	now := time.Now()
	// 配额 1000 字节：先插 600，再插 500 应被拒
	ok, err := fs.Create(newTestFile("tok1", "sha1", 600, 1, now.Add(time.Hour)), 1000)
	if err != nil || !ok {
		t.Fatalf("first create = (%v, %v), want (true, nil)", ok, err)
	}
	ok, err = fs.Create(newTestFile("tok2", "sha2", 500, 1, now.Add(time.Hour)), 1000)
	if err != nil {
		t.Fatalf("second create err: %v", err)
	}
	if ok {
		t.Fatalf("second create should exceed quota")
	}

	// 已过期的行不计入已用空间：用户 3 先有一条过期 600，再插 900 应成功
	ok, err = fs.Create(newTestFile("tok3", "sha3", 600, 3, now.Add(-time.Minute)), 1000)
	if err != nil || !ok {
		t.Fatalf("expired create = (%v, %v), want (true, nil)", ok, err)
	}
	if sum, _ := fs.SumActiveSize(3); sum != 0 {
		t.Fatalf("SumActiveSize(3) = %d, want 0 (expired excluded)", sum)
	}
	ok, err = fs.Create(newTestFile("tok4", "sha4", 900, 3, now.Add(time.Hour)), 1000)
	if err != nil || !ok {
		t.Fatalf("create after expired = (%v, %v), want (true, nil)", ok, err)
	}

	// 不同用户配额互不影响
	ok, err = fs.Create(newTestFile("tok5", "sha5", 900, 2, now.Add(time.Hour)), 1000)
	if err != nil || !ok {
		t.Fatalf("other owner create = (%v, %v), want (true, nil)", ok, err)
	}
}

func TestFileStoreGetAndList(t *testing.T) {
	setupFileTestDB(t)
	fs := C().File()
	now := time.Now()

	for i := 1; i <= 3; i++ {
		if ok, err := fs.Create(newTestFile("tok"+string(rune('0'+i)), "sha"+string(rune('0'+i)), 100, 1, now.Add(time.Hour)), 0); err != nil || !ok {
			t.Fatalf("create %d: %v %v", i, ok, err)
		}
	}
	// 一条过期、一条别人的
	if ok, err := fs.Create(newTestFile("expired", "shaE", 100, 1, now.Add(-time.Minute)), 0); err != nil || !ok {
		t.Fatalf("create expired: %v %v", ok, err)
	}
	if ok, err := fs.Create(newTestFile("other", "shaO", 100, 2, now.Add(time.Hour)), 0); err != nil || !ok {
		t.Fatalf("create other: %v %v", ok, err)
	}

	got, err := fs.GetByToken("tok2")
	if err != nil || got == nil || got.Sha256 != "sha2" {
		t.Fatalf("GetByToken = %+v, %v", got, err)
	}
	if got, err := fs.GetByToken("missing"); err != nil || got != nil {
		t.Fatalf("GetByToken missing = (%+v, %v), want (nil, nil)", got, err)
	}

	// 分页 + 只返回自己的、未过期的
	pc := &PageContext{Page: 1, PageSize: 2}
	items, err := C().SetPage(pc).File().ListByOwner(1)
	if err != nil {
		t.Fatalf("ListByOwner: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("ListByOwner len = %d, want 2", len(items))
	}
	if pc.Total != 3 {
		t.Fatalf("ListByOwner total = %d, want 3", pc.Total)
	}

	allPC := &PageContext{Page: 1, PageSize: 10}
	all, err := C().SetPage(allPC).File().ListAll()
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	if len(all) != 4 {
		t.Fatalf("ListAll len = %d, want 4 (3 own + 1 other, expired excluded)", len(all))
	}

	sum, err := fs.SumActiveSize(1)
	if err != nil || sum != 300 {
		t.Fatalf("SumActiveSize = %d, %v, want 300", sum, err)
	}
}

func TestFileStoreDeleteAndCount(t *testing.T) {
	setupFileTestDB(t)
	fs := C().File()
	now := time.Now()

	ok, err := fs.Create(newTestFile("tokA", "same", 100, 1, now.Add(time.Hour)), 0)
	if err != nil || !ok {
		t.Fatalf("create A: %v %v", ok, err)
	}
	a, _ := fs.GetByToken("tokA")
	ok, err = fs.Create(newTestFile("tokB", "same", 100, 2, now.Add(time.Hour)), 0)
	if err != nil || !ok {
		t.Fatalf("create B: %v %v", ok, err)
	}

	// 用户 2 不能删用户 1 的记录
	deleted, err := fs.Delete(a.ID, 2)
	if err != nil || deleted {
		t.Fatalf("cross-owner delete = (%v, %v), want (false, nil)", deleted, err)
	}
	// 本人可删
	deleted, err = fs.Delete(a.ID, 1)
	if err != nil || !deleted {
		t.Fatalf("owner delete = (%v, %v), want (true, nil)", deleted, err)
	}
	// 删除后同 sha 仍有一条引用
	n, err := fs.CountBySHA("same")
	if err != nil || n != 1 {
		t.Fatalf("CountBySHA = %d, %v, want 1", n, err)
	}
	// 再删另一条，引用归零
	b, _ := fs.GetByToken("tokB")
	if deleted, err := fs.Delete(b.ID, 0); err != nil || !deleted {
		t.Fatalf("admin delete = (%v, %v), want (true, nil)", deleted, err)
	}
	if n, _ := fs.CountBySHA("same"); n != 0 {
		t.Fatalf("CountBySHA after delete = %d, want 0", n)
	}
}

func TestFileStoreExpiredCleanupQueries(t *testing.T) {
	setupFileTestDB(t)
	fs := C().File()
	now := time.Now()

	// 两条昨天之前过期、一条刚过期、一条未过期
	for i, exp := range []time.Time{
		now.Add(-48 * time.Hour),
		now.Add(-25 * time.Hour),
		now.Add(-time.Hour),
		now.Add(time.Hour),
	} {
		tok := "tok" + string(rune('a'+i))
		if ok, err := fs.Create(newTestFile(tok, "sha"+tok, 10, 1, exp), 0); err != nil || !ok {
			t.Fatalf("create %s: %v %v", tok, ok, err)
		}
	}

	// 只有「昨天 23:59:59 之前过期」的前两条应被选中
	items, err := fs.ListExpired()
	if err != nil {
		t.Fatalf("ListExpired: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("ListExpired len = %d, want 2", len(items))
	}

	ids := []int64{items[0].ID, items[1].ID}
	n, err := fs.DeleteByIDs(ids)
	if err != nil || n != 2 {
		t.Fatalf("DeleteByIDs = %d, %v, want 2", n, err)
	}
	if n, _ := fs.DeleteByIDs(nil); n != 0 {
		t.Fatalf("DeleteByIDs(nil) = %d, want 0", n)
	}
}
