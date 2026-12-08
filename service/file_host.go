package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/lijcoder/aiapi/constant"
	"github.com/lijcoder/aiapi/store"
	"github.com/lijcoder/aiapi/store/model"
)

// 图床业务错误。handler 按错误映射为中文业务码。
var (
	ErrFileHostDisabled  = errors.New("file host disabled")
	ErrFileNotFound      = errors.New("file not found")
	ErrFileTooLarge      = errors.New("file too large")
	ErrFileUnsupported   = errors.New("unsupported image type")
	ErrFileQuotaExceeded = errors.New("file quota exceeded")
	// ErrFileHostBaseURLMissing 表示未配置 file_host_public_base_url，无法生成可供外部访问的绝对外链。
	ErrFileHostBaseURLMissing = errors.New("file host public base url not configured")
)

const (
	fileTokenBytes = 16 // 16 字节随机数 → base64url 22 字符
	fileTokenLen   = 22
	fileMaxPixels  = 50_000_000 // 单图总像素上限，防解压炸弹
)

var defaultAllowedMimes = map[string]bool{
	"image/png":  true,
	"image/jpeg": true,
	"image/gif":  true,
}

// FileHostService 负责临时图床的校验、落盘、配额与过期清理。
// 物理文件按 sha256 存放在 constant.FilesDir()，数据库 files 表只存索引。
type FileHostService struct{}

// NewFileHostService 创建 FileHostService。
func NewFileHostService() *FileHostService { return &FileHostService{} }

// fileHostConfig 是从系统配置表解析出的图床上传约束。
type fileHostConfig struct {
	enabled     bool
	ttlHours    int
	maxSize     int64 // 字节
	quota       int64 // 字节；0 表示不限制
	publicBase  string
	allowedMime map[string]bool
}

// Upload 校验并保存一张图片，返回已写入的文件记录。
func (s *FileHostService) Upload(ownerID int64, r io.Reader) (*model.File, error) {
	return s.UploadNamed(ownerID, "", r)
}

// UploadNamed 与 Upload 相同，但保留上传时的原始文件名。
func (s *FileHostService) UploadNamed(ownerID int64, filename string, r io.Reader) (*model.File, error) {
	cfg, err := s.loadConfig()
	if err != nil {
		return nil, err
	}
	if !cfg.enabled {
		return nil, ErrFileHostDisabled
	}

	if err := os.MkdirAll(constant.FilesTmpDir(), 0o755); err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(constant.FilesTmpDir(), "upload-*")
	if err != nil {
		return nil, err
	}
	tmpPath := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}()

	hasher := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, hasher), io.LimitReader(r, cfg.maxSize+1))
	if err != nil {
		return nil, err
	}
	if size > cfg.maxSize {
		return nil, ErrFileTooLarge
	}
	if size == 0 {
		return nil, ErrFileUnsupported
	}
	sum := hex.EncodeToString(hasher.Sum(nil))

	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	imgCfg, format, err := image.DecodeConfig(tmp)
	if err != nil {
		return nil, ErrFileUnsupported
	}
	mime, ext, ok := imageFormatMime(format, cfg.allowedMime)
	if !ok {
		return nil, ErrFileUnsupported
	}
	if imgCfg.Width <= 0 || imgCfg.Height <= 0 ||
		int64(imgCfg.Width)*int64(imgCfg.Height) > fileMaxPixels {
		return nil, ErrFileUnsupported
	}

	// 内容寻址：同一 sha256 只保留一份物理文件。
	dst := s.objectPath(sum, ext)
	created := false
	if _, statErr := os.Stat(dst); errors.Is(statErr, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, err
		}
		if err := os.Rename(tmpPath, dst); err != nil {
			return nil, err
		}
		created = true
	}

	token, err := newFileToken()
	if err != nil {
		if created {
			_ = s.removeObject(sum, ext)
		}
		return nil, err
	}

	item := &model.File{
		Token:     token,
		Filename:  filename,
		Sha256:    sum,
		Ext:       ext,
		Mime:      mime,
		Size:      size,
		Width:     imgCfg.Width,
		Height:    imgCfg.Height,
		OwnerID:   ownerID,
		ExpiresAt: time.Now().Add(time.Duration(cfg.ttlHours) * time.Hour),
	}
	if item.Filename == "" {
		item.Filename = token + "." + ext
	}
	inserted, err := store.C().File().Create(item, cfg.quota)
	if err != nil {
		if created {
			_ = s.removeObject(sum, ext)
		}
		return nil, err
	}
	if !inserted {
		if created {
			_ = s.removeObject(sum, ext)
		}
		return nil, ErrFileQuotaExceeded
	}
	return item, nil
}

// Open 按公开 token 返回可访问的文件记录与已打开的文件句柄。
// token 非法、记录不存在、已过期或物理文件缺失时返回 ErrFileNotFound。
func (s *FileHostService) Open(token string) (*model.File, *os.File, error) {
	if !validFileToken(token) {
		return nil, nil, ErrFileNotFound
	}
	item, err := store.C().File().GetByToken(token)
	if err != nil {
		return nil, nil, err
	}
	if item == nil {
		return nil, nil, ErrFileNotFound
	}
	f, err := os.Open(s.objectPath(item.Sha256, item.Ext))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, ErrFileNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	return item, f, nil
}

// Delete 删除一条文件记录；ownerID > 0 时只能删自己的。
// 记录删除后，若没有任何其他记录引用同一物理文件，则一并删除物理文件。
func (s *FileHostService) Delete(id, ownerID int64) error {
	item, err := store.C().File().GetByID(id)
	if err != nil {
		return err
	}
	if item == nil {
		return ErrFileNotFound
	}
	if ownerID > 0 && item.OwnerID != ownerID {
		return ErrFileNotFound
	}
	deleted, err := store.C().File().Delete(id, ownerID)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrFileNotFound
	}
	s.deleteObjectIfUnreferenced(item)
	return nil
}

// CleanupExpired 删除「昨天 23:59:59 之前过期」的记录与无引用物理文件，返回删除的记录数。
func (s *FileHostService) CleanupExpired() (int, error) {
	var expired []model.File
	err := store.C().T(func(ss *store.Session) error {
		items, err := ss.File().ListExpired()
		if err != nil {
			return err
		}
		expired = items
		if len(items) == 0 {
			return nil
		}
		ids := make([]int64, 0, len(items))
		for _, it := range items {
			ids = append(ids, it.ID)
		}
		_, err = ss.File().DeleteByIDs(ids)
		return err
	})
	if err != nil {
		return 0, err
	}

	seen := make(map[string]struct{}, len(expired))
	for i := range expired {
		key := expired[i].Sha256 + "." + expired[i].Ext
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		s.deleteObjectIfUnreferenced(&expired[i])
	}
	if len(expired) > 0 {
		slog.Info("[FileHost] expired cleanup done", "records", len(expired))
	}
	return len(expired), nil
}

// UsedBytes 返回某用户已用字节数与配额字节数（配额 0 表示不限制）。
func (s *FileHostService) UsedBytes(ownerID int64) (used, quota int64, err error) {
	cfg, err := s.loadConfig()
	if err != nil {
		return 0, 0, err
	}
	used, err = store.C().File().SumActiveSize(ownerID)
	if err != nil {
		return 0, 0, err
	}
	return used, cfg.quota, nil
}

// FileHostStatus 是图床的用量与展示配置。
type FileHostStatus struct {
	UsedBytes    int64
	QuotaBytes   int64
	TTLHours     int
	MaxSizeBytes int64
	PublicBase   string
}

// Status 返回某用户的图床用量、配额、默认有效期与外链前缀（一次读取全部配置）。
func (s *FileHostService) Status(ownerID int64) (*FileHostStatus, error) {
	cfg, err := s.loadConfig()
	if err != nil {
		return nil, err
	}
	used, err := store.C().File().SumActiveSize(ownerID)
	if err != nil {
		return nil, err
	}
	return &FileHostStatus{
		UsedBytes:    used,
		QuotaBytes:   cfg.quota,
		TTLHours:     cfg.ttlHours,
		MaxSizeBytes: cfg.maxSize,
		PublicBase:   strings.TrimRight(cfg.publicBase, "/"),
	}, nil
}

// PublicURL 返回文件的外链。配置了外链前缀时返回绝对地址，否则返回相对路径。
func (s *FileHostService) PublicURL(token string) (string, error) {
	cfg, err := s.loadConfig()
	if err != nil {
		return "", err
	}
	return strings.TrimRight(cfg.publicBase, "/") + "/i/" + token, nil
}

// PublicBase 返回配置的外链前缀（不含结尾斜杠）；未配置时返回空串。
func (s *FileHostService) PublicBase() (string, error) {
	cfg, err := s.loadConfig()
	if err != nil {
		return "", err
	}
	return strings.TrimRight(cfg.publicBase, "/"), nil
}

// ProxyUploadEnabled 返回是否允许通过 /proxy 文件接口上传；未配置时默认允许。
func (s *FileHostService) ProxyUploadEnabled() (bool, error) {
	item, err := store.C().Setting().Get(constant.SettingKeyProxyFileUploadEnabled)
	if err != nil {
		return false, err
	}
	if item == nil {
		return true, nil
	}
	return strings.EqualFold(strings.TrimSpace(item.Value), "true"), nil
}

// RequirePublicURL 返回绝对外链；未配置 file_host_public_base_url 时返回 ErrFileHostBaseURLMissing。
func (s *FileHostService) RequirePublicURL(token string) (string, error) {
	base, err := s.PublicBase()
	if err != nil {
		return "", err
	}
	if base == "" {
		return "", ErrFileHostBaseURLMissing
	}
	return base + "/i/" + token, nil
}

// ResolveFileToken 从 file_id 中解析出 token。
// 接受完整外链（https://host/i/<token>）、/i/<token>、裸 token 与 file_<token>。
func ResolveFileToken(fileID string) (string, error) {
	v := strings.TrimSpace(fileID)
	if unescaped, err := url.PathUnescape(v); err == nil {
		v = unescaped
	}
	if i := strings.IndexAny(v, "?#"); i >= 0 {
		v = v[:i]
	}
	v = strings.TrimRight(v, "/")
	if i := strings.LastIndex(v, "/"); i >= 0 {
		v = v[i+1:]
	}
	v = strings.TrimPrefix(v, "file_")
	if !validFileToken(v) {
		return "", ErrFileNotFound
	}
	return v, nil
}

// GetByFileID 解析 file_id 并返回属于 ownerID 的未过期文件；ownerID=0 表示不限。
func (s *FileHostService) GetByFileID(fileID string, ownerID int64) (*model.File, error) {
	token, err := ResolveFileToken(fileID)
	if err != nil {
		return nil, err
	}
	item, err := store.C().File().GetByToken(token)
	if err != nil {
		return nil, err
	}
	if item == nil || (ownerID > 0 && item.OwnerID != ownerID) {
		return nil, ErrFileNotFound
	}
	return item, nil
}

// OpenByFileID 解析 file_id 并打开文件内容。
func (s *FileHostService) OpenByFileID(fileID string, ownerID int64) (*model.File, *os.File, error) {
	item, err := s.GetByFileID(fileID, ownerID)
	if err != nil {
		return nil, nil, err
	}
	f, err := os.Open(s.objectPath(item.Sha256, item.Ext))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, ErrFileNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	return item, f, nil
}

// objectPath 返回物理文件路径：<FilesDir>/<sha 前两位>/<sha>.<ext>
func (s *FileHostService) objectPath(sha, ext string) string {
	if len(sha) < 2 {
		return filepath.Join(constant.FilesDir(), "invalid")
	}
	return filepath.Join(constant.FilesDir(), sha[:2], sha+"."+ext)
}

func (s *FileHostService) deleteObjectIfUnreferenced(item *model.File) {
	n, err := store.C().File().CountBySHA(item.Sha256)
	if err != nil {
		slog.Error("[FileHost] count references failed", "sha256", item.Sha256, "err", err)
		return
	}
	if n > 0 {
		return
	}
	if err := s.removeObject(item.Sha256, item.Ext); err != nil {
		slog.Error("[FileHost] remove object failed", "sha256", item.Sha256, "err", err)
	}
}

func (s *FileHostService) removeObject(sha, ext string) error {
	if len(sha) < 2 {
		return nil
	}
	err := os.Remove(s.objectPath(sha, ext))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *FileHostService) loadConfig() (*fileHostConfig, error) {
	keys := []string{
		constant.SettingKeyFileHostEnabled,
		constant.SettingKeyFileHostTTLHours,
		constant.SettingKeyFileHostMaxSizeMB,
		constant.SettingKeyFileHostUserQuotaMB,
		constant.SettingKeyFileHostPublicBaseURL,
		constant.SettingKeyFileHostAllowedMimes,
	}
	items, err := store.C().Setting().GetByKeys(keys)
	if err != nil {
		return nil, err
	}
	raw := make(map[string]string, len(items))
	for _, it := range items {
		raw[it.Key] = it.Value
	}

	cfg := &fileHostConfig{
		enabled:     true,
		ttlHours:    24,
		maxSize:     10 << 20,
		quota:       1024 << 20,
		allowedMime: defaultAllowedMimes,
	}
	if v, ok := raw[constant.SettingKeyFileHostEnabled]; ok {
		cfg.enabled = strings.EqualFold(strings.TrimSpace(v), "true")
	}
	if v, ok := raw[constant.SettingKeyFileHostTTLHours]; ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.ttlHours = clampInt(n, 1, 24*365)
		}
	}
	if v, ok := raw[constant.SettingKeyFileHostMaxSizeMB]; ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			cfg.maxSize = int64(clampInt(n, 1, 100)) << 20
		}
	}
	if v, ok := raw[constant.SettingKeyFileHostUserQuotaMB]; ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			if n <= 0 {
				cfg.quota = 0
			} else {
				cfg.quota = int64(n) << 20
			}
		}
	}
	if v, ok := raw[constant.SettingKeyFileHostPublicBaseURL]; ok {
		cfg.publicBase = strings.TrimSpace(v)
	}
	if v, ok := raw[constant.SettingKeyFileHostAllowedMimes]; ok && strings.TrimSpace(v) != "" {
		var list []string
		if err := json.Unmarshal([]byte(v), &list); err == nil && len(list) > 0 {
			allowed := make(map[string]bool, len(list))
			for _, m := range list {
				if m = strings.TrimSpace(m); m != "" {
					allowed[m] = true
				}
			}
			cfg.allowedMime = allowed
		}
	}
	return cfg, nil
}

func imageFormatMime(format string, allowed map[string]bool) (mime, ext string, ok bool) {
	switch format {
	case "png":
		mime, ext = "image/png", "png"
	case "jpeg":
		mime, ext = "image/jpeg", "jpg"
	case "gif":
		mime, ext = "image/gif", "gif"
	default:
		return "", "", false
	}
	if !allowed[mime] {
		return "", "", false
	}
	return mime, ext, true
}

func newFileToken() (string, error) {
	b := make([]byte, fileTokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func validFileToken(token string) bool {
	if len(token) != fileTokenLen {
		return false
	}
	b, err := base64.RawURLEncoding.DecodeString(token)
	return err == nil && len(b) == fileTokenBytes
}

func clampInt(v, min, max int) int {
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}
