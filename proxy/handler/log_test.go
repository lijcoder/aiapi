package handler

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/mattn/go-sqlite3"

	"github.com/lijcoder/aiapi/constant"
	"github.com/lijcoder/aiapi/log"
	"github.com/lijcoder/aiapi/proxy/types"
	"github.com/lijcoder/aiapi/service"
	"github.com/lijcoder/aiapi/store"
	"github.com/lijcoder/aiapi/store/model"
)

func TestIsSensitiveHeader(t *testing.T) {
	sensitive := []string{
		"Authorization",       // 标准凭证头
		"Proxy-Authorization", // 代理凭证
		"X-Api-Key",           // OpenAI 风格
		"api-key",             // Azure 风格
		"X-Goog-Api-Key",      // Gemini
		"X-Auth-Token",        // 常见网关
		"Cookie",              // 会话
		"Set-Cookie",          // 会话
		"X-Refresh-Token",     // token 类
		"X-Client-Secret",     // secret 类
		"X-Api-Password",      // password 类
		"x-custom-API-KEY",    // 大小写混合
	}
	for _, h := range sensitive {
		if !isSensitiveHeader(h) {
			t.Errorf("%s should be masked", h)
		}
	}

	normal := []string{
		"Content-Type",
		"Accept",
		"User-Agent",
		"X-Request-Id",
		"OpenAI-Organization",
		"Accept-Encoding",
	}
	for _, h := range normal {
		if isSensitiveHeader(h) {
			t.Errorf("%s should NOT be masked", h)
		}
	}
}

func TestRequestLogErrorAndStatusAfterResponseWriteFailure(t *testing.T) {
	ctx := &types.Context{
		Err: log.WithStack(&url.Error{
			Op:  "Post",
			URL: "https://provider.example/v1/responses?api_key=secret",
			Err: context.Canceled,
		}),
		Code:               types.CodeUnknown,
		ErrorMessage:       "provider stream read failed",
		ResponseStatusCode: http.StatusOK,
	}

	if got := requestLogStatusCode(ctx); got != http.StatusOK {
		t.Fatalf("status code = %d, want %d", got, http.StatusOK)
	}
	detail := types.ErrorDetail(ctx.ErrorMessage, ctx.Err)
	if strings.Contains(detail, "secret") || !strings.Contains(detail, "provider stream read failed") || !strings.Contains(detail, "context canceled") {
		t.Fatalf("unexpected error detail: %q", detail)
	}
}

func TestRequestLogStatusCodeUsesResponseStatus(t *testing.T) {
	ctx := &types.Context{ResponseStatusCode: http.StatusBadGateway}
	if got := requestLogStatusCode(ctx); got != http.StatusBadGateway {
		t.Fatalf("status code = %d, want %d", got, http.StatusBadGateway)
	}
	ctx.ResponseStatusCode = 0
	ctx.HttpResp = &http.Response{StatusCode: http.StatusUnauthorized}
	if got := requestLogStatusCode(ctx); got != http.StatusUnauthorized {
		t.Fatalf("status code = %d, want %d", got, http.StatusUnauthorized)
	}
}

func setupLogHandlerTestDB(t *testing.T) *sqlx.DB {
	t.Helper()
	ddl, err := os.ReadFile("../../sql/sqlite.sql")
	if err != nil {
		t.Fatalf("read ddl: %v", err)
	}
	db, err := sqlx.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		service.NewLocalCacheSettingService().Clear()
		db.Close()
	})
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(string(ddl)); err != nil {
		t.Fatalf("apply ddl: %v", err)
	}
	if err := store.Init(db); err != nil {
		t.Fatalf("store init: %v", err)
	}
	service.NewLocalCacheSettingService().Clear()
	if err := store.C().Setting().Create(&model.SystemSetting{
		Key:         constant.SettingKeyCacheSyncKeys,
		Value:       `["request_log_enabled"]`,
		ValueType:   constant.SettingValueTypeJSON,
		Description: "缓存同步列表",
	}); err != nil {
		t.Fatalf("seed cache_sync_keys: %v", err)
	}
	if err := store.C().Setting().Create(&model.SystemSetting{
		Key:         constant.SettingKeyRequestLogEnabled,
		Value:       "true",
		ValueType:   constant.SettingValueTypeBool,
		Description: "请求日志开关",
	}); err != nil {
		t.Fatalf("seed request_log_enabled: %v", err)
	}
	if err := service.NewLocalCacheSettingService().Refresh(); err != nil {
		t.Fatalf("refresh cache: %v", err)
	}
	return db
}

func TestLogRespectsRequestLogEnabledSetting(t *testing.T) {
	db := setupLogHandlerTestDB(t)

	newCtx := func() *types.Context {
		return &types.Context{
			ApiKeyID:           1,
			Format:             "openai",
			ProviderType:       "default",
			Path:               "v1/chat/completions",
			Model:              "gpt-4o",
			ResponseStatusCode: http.StatusOK,
			OrigHeaders:        http.Header{"Content-Type": []string{"application/json"}},
		}
	}

	// 缓存为空时默认关闭（false）：不写入 request_logs
	service.NewLocalCacheSettingService().Clear()
	Log(newCtx())
	var count int
	if err := db.Get(&count, "SELECT COUNT(*) FROM request_logs"); err != nil {
		t.Fatalf("count request_logs when cache empty: %v", err)
	}
	if count != 0 {
		t.Fatalf("request_logs count = %d, want 0 when cache empty (default false)", count)
	}

	// 刷新缓存加载 true：应写入 request_logs
	if err := service.NewLocalCacheSettingService().Refresh(); err != nil {
		t.Fatalf("refresh cache: %v", err)
	}
	Log(newCtx())
	if err := db.Get(&count, "SELECT COUNT(*) FROM request_logs"); err != nil {
		t.Fatalf("count request_logs: %v", err)
	}
	if count != 1 {
		t.Fatalf("request_logs count = %d, want 1 when enabled", count)
	}

	// 关闭开关并刷新缓存：不再写入 request_logs
	if _, err := service.NewSettingService().Update(constant.SettingKeyRequestLogEnabled, "false"); err != nil {
		t.Fatalf("disable request_log_enabled: %v", err)
	}
	if err := service.NewLocalCacheSettingService().Refresh(); err != nil {
		t.Fatalf("refresh cache after disable: %v", err)
	}
	Log(newCtx())
	if err := db.Get(&count, "SELECT COUNT(*) FROM request_logs"); err != nil {
		t.Fatalf("count request_logs after disable: %v", err)
	}
	if count != 1 {
		t.Fatalf("request_logs count = %d, want 1 when disabled", count)
	}

	// 重新开启并刷新缓存：恢复写入 request_logs
	if _, err := service.NewSettingService().Update(constant.SettingKeyRequestLogEnabled, "true"); err != nil {
		t.Fatalf("enable request_log_enabled: %v", err)
	}
	if err := service.NewLocalCacheSettingService().Refresh(); err != nil {
		t.Fatalf("enable request_log_enabled: %v", err)
	}
	Log(newCtx())
	if err := db.Get(&count, "SELECT COUNT(*) FROM request_logs"); err != nil {
		t.Fatalf("count request_logs after re-enable: %v", err)
	}
	if count != 2 {
		t.Fatalf("request_logs count = %d, want 2 after re-enable", count)
	}
}
