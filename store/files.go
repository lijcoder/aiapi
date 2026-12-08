package store

import (
	"database/sql"
	"errors"
	"time"

	"github.com/lijcoder/aiapi/store/model"
)

// File 返回图床文件相关操作的命名空间。
func (s *Session) File() *FileStore {
	return &FileStore{s: s}
}

// FileStore 是图床文件相关操作的命名空间。
//
// 物理文件按 sha256 存放在数据目录，本 Store 只操作 files 表。
// 是否引用同一物理文件由 CountBySHA 判断，物理文件的读写由 service 层负责。
type FileStore struct {
	s *Session
}

// Create 插入一条文件元数据，并在同一条语句内校验用户配额。
//   - ownerID = 0 或 quota <= 0 时不校验配额
//   - 返回 false 表示配额不足，记录未插入
func (fs *FileStore) Create(item *model.File, quota int64) (bool, error) {
	if item.CreatedAt.IsZero() {
		item.CreatedAt = time.Now()
	}
	res, err := fs.s.Query(
		`INSERT INTO files (token, filename, sha256, ext, mime, size, width, height, owner_id, expires_at, created_at)
		 SELECT :token, :filename, :sha256, :ext, :mime, :size, :width, :height, :owner_id, :expires_at, :created_at
		 WHERE :quota <= 0
		    OR :owner_id = 0
		    OR (SELECT COALESCE(SUM(size), 0) FROM files
		        WHERE owner_id = :owner_id AND expires_at > datetime('now','localtime')) + :size <= :quota`,
		map[string]any{
			"token":      item.Token,
			"filename":   item.Filename,
			"sha256":     item.Sha256,
			"ext":        item.Ext,
			"mime":       item.Mime,
			"size":       item.Size,
			"width":      item.Width,
			"height":     item.Height,
			"owner_id":   item.OwnerID,
			"expires_at": item.ExpiresAt,
			"created_at": item.CreatedAt,
			"quota":      quota,
		},
	).Exec()
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	if affected == 0 {
		return false, nil
	}
	item.ID, _ = res.LastInsertId()
	return true, nil
}

// GetByToken 按公开访问 token 查询未过期文件；不存在或已过期返回 (nil, nil)。
func (fs *FileStore) GetByToken(token string) (*model.File, error) {
	var item model.File
	err := fs.s.Query(
		`SELECT * FROM files
		 WHERE token = :token AND expires_at > datetime('now','localtime')`,
		map[string]any{"token": token},
	).Get(&item)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// GetByID 按 ID 查询文件；不存在返回 (nil, nil)。
func (fs *FileStore) GetByID(id int64) (*model.File, error) {
	var item model.File
	err := fs.s.Query(
		`SELECT * FROM files WHERE id = :id`,
		map[string]any{"id": id},
	).Get(&item)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

// ListByOwner 查询某用户未过期的文件（按 id 倒序）。
func (fs *FileStore) ListByOwner(ownerID int64) ([]model.File, error) {
	var items []model.File
	err := fs.s.Query(
		`SELECT * FROM files
		 WHERE owner_id = :owner_id AND expires_at > datetime('now','localtime')
		 ORDER BY id DESC`,
		map[string]any{"owner_id": ownerID},
	).Select(&items)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.File{}
	}
	return items, nil
}

// ListAll 查询全部未过期文件（按 id 倒序）。
func (fs *FileStore) ListAll() ([]model.File, error) {
	var items []model.File
	err := fs.s.Query(
		`SELECT * FROM files
		 WHERE expires_at > datetime('now','localtime')
		 ORDER BY id DESC`,
		nil,
	).Select(&items)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.File{}
	}
	return items, nil
}

// SumActiveSize 返回某用户未过期文件的总字节数。
func (fs *FileStore) SumActiveSize(ownerID int64) (int64, error) {
	var total int64
	err := fs.s.Query(
		`SELECT COALESCE(SUM(size), 0) FROM files
		 WHERE owner_id = :owner_id AND expires_at > datetime('now','localtime')`,
		map[string]any{"owner_id": ownerID},
	).Get(&total)
	return total, err
}

// Delete 删除一条文件记录。ownerID > 0 时限定只能删自己的；ownerID = 0 表示超管。
// 返回是否确实删除了一条记录。
func (fs *FileStore) Delete(id, ownerID int64) (bool, error) {
	res, err := fs.s.Query(
		`DELETE FROM files WHERE id = :id AND (:owner_id = 0 OR owner_id = :owner_id)`,
		map[string]any{"id": id, "owner_id": ownerID},
	).Exec()
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

// CountBySHA 统计仍引用某 sha256 的记录数（含已过期但尚未清理的行）。
func (fs *FileStore) CountBySHA(sha string) (int, error) {
	var n int
	err := fs.s.Query(
		`SELECT COUNT(*) FROM files WHERE sha256 = :sha256`,
		map[string]any{"sha256": sha},
	).Get(&n)
	return n, err
}

// ListExpired 查询「昨天 23:59:59 之前过期」的记录（按 id 升序）。
func (fs *FileStore) ListExpired() ([]model.File, error) {
	var items []model.File
	err := fs.s.Query(
		`SELECT * FROM files
		 WHERE expires_at <= datetime('now','localtime','start of day','-1 second')
		 ORDER BY id ASC`,
		nil,
	).Select(&items)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []model.File{}
	}
	return items, nil
}

// DeleteByIDs 批量删除记录，返回删除行数。ids 为空时直接返回 0。
func (fs *FileStore) DeleteByIDs(ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	res, err := fs.s.Query(
		`DELETE FROM files WHERE id IN (:ids)`,
		map[string]any{"ids": ids},
	).Exec()
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
