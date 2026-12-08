# 图床采用本地磁盘 + 匿名随机链接 + 24 小时 TTL

- **状态**：已实施
- **日期**：2026-12-08
- **相关**：[README.md](../../README.md)、[sql/sqlite.sql](../../sql/sqlite.sql)、[docs/api.md](../api.md)、
  [store/files.go](../../store/files.go)、[service/file_host.go](../../service/file_host.go)、
  [filehost/router.go](../../filehost/router.go)、[manager/handler/file.go](../../manager/handler/file.go)

## 背景

- 图片生成接口返回的上游图片 URL 约 24 小时失效（H3 文档表述为"不保证长期可用"），生成结果无法长期分享。
- 项目是单机部署，数据目录 `--data-dir` 下已有 `db/`、`logs/`、`keys/`，没有对象存储依赖。
- 需求：登录用户上传图片拿到可外链的 URL；所有图片统一有效期（默认 24 小时），过期即不可访问；每天凌晨回收磁盘。

## 决定

1. **本地磁盘 + 内容寻址**：物理文件放 `<DataDir>/files/<sha256 前两位>/<sha256>.<ext>`，数据库 `files` 表只存元数据。同一内容只有一份物理文件（去重），上传记录按行独立（配额按行算）。
2. **匿名公开读**：`GET /i/:token`，token 是 22 字符 base64url 随机值，不可枚举。不做签名 URL。
3. **TTL 统一配置**：系统配置 `file_host_ttl_hours`（默认 24）决定有效期，上传接口不接收 TTL 参数；`expires_at = 上传时间 + TTL`。修改配置只影响之后的上传。
4. **访问与回收分离**：访问层按 `expires_at` 精确 404；物理层每天 02:00 清理 `expires_at <= 昨天 23:59:59` 的行与文件（按 sha256 引用计数，删文件失败由孤儿扫描兜底）。
   用户主动删除时立即删行，并在没有其他行引用该 sha256 时删除物理文件；过期清理是批量兜底。
5. **自动转存放二期**：本期不碰 proxy 的 `Forward`，AI 生成结果转存与响应 URL 改写后续在同一存储底座上实现。
6. **文件接口协议化**：文件接口挂在 `/proxy/:provider/:format/v1/files*`，由 `parser.FileParser` 按 format 分发（当前 Anthropic；openai/gemini 后续只加实现，不改路由）。`ProxyFileRequest` / `FileContext` / `FilePipeline` 独立于转发链路，鉴权与代理共用 `service.ApiKeyService.Authenticate`。响应 `id` 是外链 URL；`<id>` 兼容完整外链、`/i/<token>`、裸 token 与 `file_<token>`；不实现列表。

## 否决的方案

- **图片存 SQLite BLOB**：单库体积膨胀，备份、恢复与并发写都会变差；文件系统更适合大二进制。
- **一期接对象存储（S3/OSS）**：要引入 SDK、凭证管理与签名逻辑，和当前单机部署不匹配。物理路径与落盘逻辑集中在 `service/file_host.go`，替换后端时只改这一处。
- **签名 URL**：链接带有效期会随 TTL 失效，把图片嵌进文档/第三方应用后必然全挂；随机 token + 24 小时窗口已经把泄露风险压到可接受范围。
- **按 `now` 实时触发清理**：需要高频扫描；访问层已经精确 404，磁盘按天回收对单机足够。
- **上传接口传 TTL / 前端选择有效期**：需求是统一 24 小时，多一个参数只会增加滥用面与前端复杂度。
- **清理任务启动即执行**：会拖慢启动，也把"每天 02:00"变成"每次重启都扫一遍"；错过的窗口不补跑，漏一天无害（访问层已 404）。
- **透传上游 Anthropic Files API**：文件会存在上游，图床的 TTL、配额与管理台全部失效；且 multipart 二进制会被 `request_logs` 全量入库。
- **Files API 使用官方短 `file_id`**：与"id 即外链、LLM 可直接请求"的目标冲突；改短 ID 还要额外提供 `/content`，见下。

## 代价与后果

- 物理删除最多滞后约一天，磁盘峰值约等于日上传量；配额（默认每用户 1GB）只防滥用。
- 匿名链接在有效期内可被任何拿到链接的人访问，token 本身就是访问凭证。
- 单机本地盘；多实例部署前必须实现共享存储后端，否则节点间读不到文件。
- 清理任务依赖进程持续运行；错过 02:00 的窗口不会补跑。
- 孤儿文件扫描是兜底，不保证文件系统与数据库强一致。
- Files API 的 `id` 是 URL 而非官方短 ID，标准 Anthropic SDK 的 retrieve/delete 可能因路径编码或反代把 `//` 规范化而失败；当前形态适合自定义客户端，不保证官方 SDK 完全兼容。
