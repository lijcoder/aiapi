# 系统配置以代码为准，数据库多余的 Key 视为脏数据

- **状态**：已实施
- **日期**：2026-12-08
- **相关**：[`constant/setting.go`](../../constant/setting.go)、[`service/setting.go`](../../service/setting.go)、[`docs/api.md`](../api.md)

## 背景

`system_settings` 是通用 KV 表，运维或历史版本可能直接写入代码未定义的 Key。管理台此前会把这类行追加到列表末尾：没有名称和分类、用原始 Key 当标题、多个 Key 之间的顺序随 Go map 遍历变化，而且还能通过 `/manager/settings/update` 修改。它们没有代码调用方，也不会进入本地缓存，展示出来只会让「系统设置」页出现无法解释的条目。

## 决定

- `SettingService.List` 只输出 `constant.BuiltinSettings` 中定义的 Key，按代码顺序排列；数据库里其余行不再返回。
- `SettingService.Update` 先查内置元数据，代码未定义的 Key 直接返回 `ErrSettingNotFound`（HTTP 404），即使数据库有行也不允许修改。
- 删除 `IsRetiredSettingKey` 特判：`cache_sync_keys` 只是「代码未定义 Key」的一个例子，不再需要单独的退场机制。
- 管理台不做额外过滤，后端返回什么就展示什么。

## 否决的方案

- **归入「其他」折叠分组**：仍然把脏数据呈现成可管理的配置，容易被误改；还要额外定义「未识别」状态与排序规则。
- **保留只读展示**：能看见但不能删除，也没有代码会读取，价值有限。
- **启动时自动删除脏行**：应用不自动迁移或清理数据（见根 `AGENTS.md` RED-14），删除属于运维动作。

## 代价与后果

- 新增系统配置必须同时加入 `constant.BuiltinSettings`，否则管理台看不到、也改不了。
- 数据库里的历史脏行不会被应用清理，只会在页面上消失；需要时由运维手工 `DELETE`。
- 如果将来要做通用 KV 管理页，应另建界面，不要放宽「系统设置」的入口。
