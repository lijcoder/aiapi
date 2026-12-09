package constant

import "testing"

func TestCachedSettingKeysFiltersByFlag(t *testing.T) {
	original := BuiltinSettings
	t.Cleanup(func() { BuiltinSettings = original })
	BuiltinSettings = []SettingInfo{
		{Key: "cached_key", Cached: true},
		{Key: "plain_key"},
	}

	keys := CachedSettingKeys()
	if len(keys) != 1 || keys[0] != "cached_key" {
		t.Fatalf("CachedSettingKeys() = %v, want [cached_key]", keys)
	}
}
