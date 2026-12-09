# 系统配置的本地缓存同步范围固定进代码

- **状态**：已实施
- **日期**：2026-12-08
- **相关**：[`constant/setting.go`](../../constant/setting.go)、[`service/local_cache_setting.go`](../../service/local_cache_setting.go)、[`docs/deployment.md`](../deployment.md)、[系统配置以代码为准](2026-12-08-code-defined-settings-only.md)

## 背景

系统配置通过 `system_settings` 表持久化，代理链路（`request_log_enabled`、`file_host_*`、`proxy_file_enabled`）每 1 分钟从本地内存缓存读取，避免热路径查库。最初缓存范围由系统配置 `cache_sync_keys` 决定，管理台提供多选下拉框编辑。

问题在于：这份列表决定的是"哪些配置会被同步"，本身却是可变的系统配置。管理员误删某一项（例如 `request_log_enabled`）后，缓存刷新会跳过该 Key，代理链路静默回退到代码默认值，界面上看不出配置已失效；新增内置配置时也要记得手工把 Key 加进列表，否则同样读不到。

## 决定

- 同步范围改为代码内固定：`SettingInfo.Cached` 标记为 true 的配置才会进入 `constant.CachedSettingKeys()`，随版本发布。
- 删除 `cache_sync_keys` 内置配置项与 `sql/init-data.sql` 种子；管理台不再展示编辑控件。
- 存量库残留的 `cache_sync_keys` 行被 `service.SettingService.List` 过滤、`Update` 返回 404，避免它继续出现在页面；需要清理可执行 `DELETE FROM system_settings WHERE skey = 'cache_sync_keys';`。
- 管理台改为按 `SettingInfo.Category` 分组：无分类配置平铺，`图床` 分组折叠展示。

## 否决的方案

- **保留可编辑列表**：灵活，但上面描述的静默回退风险大于收益；缓存范围不是运营策略，而是代码与配置项的绑定关系。
- **只把默认值改全、仍允许编辑**：没有解决"误删后静默失效"，只是降低了概率。
- **启动期校验列表必须覆盖全部内置配置**：仍需管理员在页面上操作，且会让旧库因缺 Key 无法启动或报错。

## 代价与后果

- 新增需要被代理链路读取的系统配置，必须加入 `constant.BuiltinSettings` 并标记 `Cached: true` 才会进入缓存；没有标记的配置不会被缓存。
- 如果将来出现"某些内置配置不需要缓存"的真实需求，再引入 `SettingInfo.Cached` 之类的代码内标记，而不是恢复可编辑列表。
