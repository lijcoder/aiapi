package service

import "testing"

func TestLocalCacheServiceManageAndList(t *testing.T) {
	c := newDefaultLocalCache()
	c.Register("custom_cache", "测试缓存")

	c.Set("custom_cache", "k1", "v1")
	if got := c.GetString("custom_cache", "k1", "fallback"); got != "v1" {
		t.Fatalf("GetString k1 = %q, want v1", got)
	}
	if got := c.GetString("custom_cache", "missing", "fallback"); got != "fallback" {
		t.Fatalf("GetString missing = %q, want fallback", got)
	}

	c.ReplaceAll(CacheNameSystemSettings, map[string]any{
		"flag_true":  "true",
		"flag_false": false,
		"count_str":  "42",
		"count_int":  int64(99),
	})
	if !c.GetBool(CacheNameSystemSettings, "flag_true", false) {
		t.Fatal("flag_true = false, want true")
	}
	if c.GetBool(CacheNameSystemSettings, "flag_false", true) {
		t.Fatal("flag_false = true, want false")
	}
	if got := c.GetInt(CacheNameSystemSettings, "count_str", 0); got != 42 {
		t.Fatalf("GetInt count_str = %d, want 42", got)
	}
	if got := c.GetInt64(CacheNameSystemSettings, "count_int", 0); got != 99 {
		t.Fatalf("GetInt64 count_int = %d, want 99", got)
	}
	if got := c.GetInt(CacheNameSystemSettings, "flag_true", 7); got != 7 {
		t.Fatalf("GetInt invalid = %d, want 7", got)
	}

	list := c.ListCaches()
	if len(list) != 2 {
		t.Fatalf("ListCaches len = %d, want 2", len(list))
	}
	if list[0].Name != CacheNameSystemSettings || list[0].ItemCount != 4 || list[0].UpdatedAt.IsZero() {
		t.Fatalf("unexpected system_settings info: %+v", list[0])
	}
	if list[1].Name != "custom_cache" || list[1].ItemCount != 1 || list[1].Description != "测试缓存" {
		t.Fatalf("unexpected custom_cache info: %+v", list[1])
	}

	c.Delete("custom_cache", "k1")
	if _, ok := c.Get("custom_cache", "k1"); ok {
		t.Fatal("k1 should be deleted")
	}

	c.Clear(CacheNameSystemSettings)
	if got := c.GetBool(CacheNameSystemSettings, "flag_true", false); got {
		t.Fatal("cleared cache should return defaultVal")
	}
}
