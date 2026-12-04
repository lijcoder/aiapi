package service

import (
	"encoding/json"
	"log/slog"
	"strings"

	"github.com/lijcoder/aiapi/constant"
)

// LocalCacheSettingService 管理系统配置的本地内存缓存（按需重刷、读取、清理）。
// 业务方通过 GetString / GetBool / GetInt / GetInt64 等通用方法按键取值，不耦合具体业务开关。
type LocalCacheSettingService struct {
	cache   *LocalCacheService
	setting *SettingService
}

// NewLocalCacheSettingService 创建 LocalCacheSettingService。
func NewLocalCacheSettingService() *LocalCacheSettingService {
	return &LocalCacheSettingService{
		cache:   NewLocalCacheService(),
		setting: NewSettingService(),
	}
}

// Get 从本地缓存读取指定 key 的原始配置值。
func (s *LocalCacheSettingService) Get(key string) (any, bool) {
	return s.cache.Get(CacheNameSystemSettings, key)
}

// GetString 从本地缓存读取字符串配置；未命中时返回 defaultVal。
func (s *LocalCacheSettingService) GetString(key, defaultVal string) string {
	return s.cache.GetString(CacheNameSystemSettings, key, defaultVal)
}

// GetBool 从本地缓存读取布尔配置；未命中或解析失败时返回 defaultVal。
func (s *LocalCacheSettingService) GetBool(key string, defaultVal bool) bool {
	return s.cache.GetBool(CacheNameSystemSettings, key, defaultVal)
}

// GetInt 从本地缓存读取整数配置；未命中或解析失败时返回 defaultVal。
func (s *LocalCacheSettingService) GetInt(key string, defaultVal int) int {
	return s.cache.GetInt(CacheNameSystemSettings, key, defaultVal)
}

// GetInt64 从本地缓存读取 int64 配置；未命中或解析失败时返回 defaultVal。
func (s *LocalCacheSettingService) GetInt64(key string, defaultVal int64) int64 {
	return s.cache.GetInt64(CacheNameSystemSettings, key, defaultVal)
}

// Clear 清空系统配置本地缓存。
func (s *LocalCacheSettingService) Clear() {
	s.cache.Clear(CacheNameSystemSettings)
}

// Refresh 按 cache_sync_keys 配置从数据库按需拉取系统配置并原子替换本地缓存。
// 查询或解析失败时保留上一次成功同步的缓存快照，避免影响代理主链路。
func (s *LocalCacheSettingService) Refresh() error {
	keysCfg, err := s.setting.Get(constant.SettingKeyCacheSyncKeys)
	if err != nil {
		slog.Error("[SettingCache] load cache_sync_keys failed", "err", err)
		return err
	}
	if keysCfg == nil || strings.TrimSpace(keysCfg.Value) == "" {
		s.cache.ReplaceAll(CacheNameSystemSettings, nil)
		return nil
	}

	var rawKeys []string
	if err := json.Unmarshal([]byte(keysCfg.Value), &rawKeys); err != nil {
		slog.Error("[SettingCache] parse cache_sync_keys failed", "err", err, "value", keysCfg.Value)
		return err
	}

	keys := make([]string, 0, len(rawKeys))
	seen := make(map[string]struct{}, len(rawKeys))
	for _, k := range rawKeys {
		k = strings.TrimSpace(k)
		if k == "" || k == constant.SettingKeyCacheSyncKeys {
			continue
		}
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		keys = append(keys, k)
	}

	if len(keys) == 0 {
		s.cache.ReplaceAll(CacheNameSystemSettings, nil)
		return nil
	}

	items, err := s.setting.GetByKeys(keys)
	if err != nil {
		slog.Error("[SettingCache] load settings by keys failed", "err", err, "keys", keys)
		return err
	}

	entries := make(map[string]any, len(items))
	for _, item := range items {
		entries[item.Key] = item.Value
	}
	s.cache.ReplaceAll(CacheNameSystemSettings, entries)
	return nil
}
