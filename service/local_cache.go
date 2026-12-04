package service

import (
	"strconv"
	"sync"
	"time"
)

// 本地缓存命名空间集中在此声明，便于统一盘点进程内所有本地内存缓存。
const (
	// CacheNameSystemSettings 系统配置本地缓存（由定时任务按 cache_sync_keys 按需同步）。
	CacheNameSystemSettings = "system_settings"
)

// LocalCacheInfo 描述单个本地缓存的元数据与当前状态。
type LocalCacheInfo struct {
	Name        string    `json:"name"`
	Description string    `json:"description"`
	ItemCount   int       `json:"item_count"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type localCacheBucket struct {
	name        string
	description string
	data        map[string]any
	updatedAt   time.Time
}

// LocalCacheService 统一管理进程内所有本地内存缓存，避免缓存散落在各业务文件中。
type LocalCacheService struct {
	mu      sync.RWMutex
	order   []string
	buckets map[string]*localCacheBucket
}

var defaultLocalCache = newDefaultLocalCache()

func newDefaultLocalCache() *LocalCacheService {
	s := &LocalCacheService{
		buckets: make(map[string]*localCacheBucket),
	}
	// 集中注册所有内置本地缓存清单
	s.Register(CacheNameSystemSettings, "系统配置本地缓存（按 cache_sync_keys 定时同步）")
	return s
}

// NewLocalCacheService 返回进程共享的本地缓存管理服务。
func NewLocalCacheService() *LocalCacheService {
	return defaultLocalCache
}

// Register 注册一个具名本地缓存空间；若已存在则更新其说明而不清空已有数据。
func (s *LocalCacheService) Register(name, description string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if b, ok := s.buckets[name]; ok {
		b.description = description
		return
	}
	s.order = append(s.order, name)
	s.buckets[name] = &localCacheBucket{
		name:        name,
		description: description,
		data:        make(map[string]any),
	}
}

// ListCaches 返回当前已注册的所有本地缓存清单及条目统计。
func (s *LocalCacheService) ListCaches() []LocalCacheInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]LocalCacheInfo, 0, len(s.order))
	for _, name := range s.order {
		b := s.buckets[name]
		out = append(out, LocalCacheInfo{
			Name:        b.name,
			Description: b.description,
			ItemCount:   len(b.data),
			UpdatedAt:   b.updatedAt,
		})
	}
	return out
}

// Get 从指定缓存读取原始值。
func (s *LocalCacheService) Get(cacheName, key string) (any, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.buckets[cacheName]
	if !ok {
		return nil, false
	}
	v, exists := b.data[key]
	return v, exists
}

// GetString 从指定缓存读取字符串值；未命中或类型不匹配时返回 defaultVal。
func (s *LocalCacheService) GetString(cacheName, key, defaultVal string) string {
	v, ok := s.Get(cacheName, key)
	if !ok {
		return defaultVal
	}
	str, ok := v.(string)
	if !ok {
		return defaultVal
	}
	return str
}

// GetBool 从指定缓存读取布尔值（兼容 bool 及 "true"/"false" 字符串）；未命中或解析失败时返回 defaultVal。
func (s *LocalCacheService) GetBool(cacheName, key string, defaultVal bool) bool {
	v, ok := s.Get(cacheName, key)
	if !ok {
		return defaultVal
	}
	switch val := v.(type) {
	case bool:
		return val
	case string:
		b, err := strconv.ParseBool(val)
		if err != nil {
			return defaultVal
		}
		return b
	default:
		return defaultVal
	}
}

// GetInt 从指定缓存读取整数值（兼容 int/int64 及数字字符串）；未命中或解析失败时返回 defaultVal。
func (s *LocalCacheService) GetInt(cacheName, key string, defaultVal int) int {
	v, ok := s.Get(cacheName, key)
	if !ok {
		return defaultVal
	}
	switch val := v.(type) {
	case int:
		return val
	case int64:
		return int(val)
	case string:
		n, err := strconv.Atoi(val)
		if err != nil {
			return defaultVal
		}
		return n
	default:
		return defaultVal
	}
}

// GetInt64 从指定缓存读取 int64 值（兼容 int/int64 及数字字符串）；未命中或解析失败时返回 defaultVal。
func (s *LocalCacheService) GetInt64(cacheName, key string, defaultVal int64) int64 {
	v, ok := s.Get(cacheName, key)
	if !ok {
		return defaultVal
	}
	switch val := v.(type) {
	case int64:
		return val
	case int:
		return int64(val)
	case string:
		n, err := strconv.ParseInt(val, 10, 64)
		if err != nil {
			return defaultVal
		}
		return n
	default:
		return defaultVal
	}
}

// Set 向指定缓存写入单个键值（若缓存尚未注册则自动创建）。
func (s *LocalCacheService) Set(cacheName, key string, val any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.ensureBucketLocked(cacheName)
	b.data[key] = val
	b.updatedAt = time.Now()
}

// Delete 从指定缓存删除单个键。
func (s *LocalCacheService) Delete(cacheName, key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.buckets[cacheName]
	if !ok {
		return
	}
	delete(b.data, key)
	b.updatedAt = time.Now()
}

// ReplaceAll 原子替换指定缓存的全部快照内容（常用于定时全量同步）。
func (s *LocalCacheService) ReplaceAll(cacheName string, entries map[string]any) {
	next := make(map[string]any, len(entries))
	for k, v := range entries {
		next[k] = v
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.ensureBucketLocked(cacheName)
	b.data = next
	b.updatedAt = time.Now()
}

// Clear 清空指定缓存的所有条目（保留缓存注册信息）。
func (s *LocalCacheService) Clear(cacheName string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.buckets[cacheName]
	if !ok {
		return
	}
	b.data = make(map[string]any)
	b.updatedAt = time.Time{}
}

func (s *LocalCacheService) ensureBucketLocked(cacheName string) *localCacheBucket {
	b, ok := s.buckets[cacheName]
	if !ok {
		s.order = append(s.order, cacheName)
		b = &localCacheBucket{
			name: cacheName,
			data: make(map[string]any),
		}
		s.buckets[cacheName] = b
	}
	return b
}
