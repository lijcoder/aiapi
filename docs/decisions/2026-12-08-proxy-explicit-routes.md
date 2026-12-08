# 代理入口用显式全路径白名单，未登记路径 404

- **状态**：已实施
- **日期**：2026-12-08
- **相关**：[`proxy/router/routes.go`](../../proxy/router/routes.go)、[`proxy/router/router.go`](../../proxy/router/router.go)、[`README.md`](../../README.md)、[`docs/architecture.md`](../architecture.md)、[`proxy/AGENTS.md`](../../proxy/AGENTS.md)

## 背景

升级前 `/proxy` 只有一条兜底路由 `ANY /:provider/:format/*`：`:format` 不校验，`*` 之后的任意路径都会拼到 `Provider.config.domain` 后面透传到上游。这带来三个问题：

1. 拼错的路径、未支持的端点、未实现的协议也会打到上游，错误由上游而不是网关承担；
2. `format` 是自由字符串，`gemini` 等未实现协议只能靠 `GetParser` 返回 `nil` 后以 401 暴露，语义混乱；
3. 文件接口的 `<id>` 依赖 `*` 捕获完整外链（含 `/`），无法改成单段路径参数。

另外，未匹配的 **GET** 请求会被最后注册的 SPA fallback `GET /*` 接住并返回 `index.html` 200，即使移除通配透传，也必须显式挡住。

## 决定

1. **路由表即白名单**：`proxy/router/routes.go` 的 `proxyRoutes` 逐条声明 `method`、`format`、`path` 与目标链路；`Register` 按 `/:provider/<format>/<path>` 注册，`format` 一律用 `parser.Format*` 常量并直接作为 URL 前缀，不再从 URL 取，也不维护额外的前缀映射。未登记路径或方法由 group 级 `/proxy/*` 返回 JSON 404，不鉴权、不调上游、不写 `request_logs`。
2. **确定性路由方法显式**：每个入口只登记协议需要的方法，未登记方法同样 404；`/proxy/*` 404 兜底用 `g.Any`，它不是透传入口，只统一返回 404 并挡住 SPA fallback。
3. **上游路径从请求 URL 截取**：显式路由没有通配参数，`upstreamPath` 用解码后的 `URL.Path` 去掉 `/proxy/<provider>/<format>/`，文件完整外链解码后仍能交给文件解析器。
4. **视频/图片也收窄**：只登记文档里的固定路径（`video-generation/v1/videos`、`video-generation/v1/video/generations/:taskID`、`image-generation/v1/images/generations`、`image-generation/v1/images/edits`）。生成与查询共用 `video-generation` 前缀，由完整路径 + method 区分；通用视频协议原先“路径由上游决定”的能力取消，新增 provider 路径必须补表。
5. **文件 ID**：只支持裸 token、`file_<token>` 与 URL 编码后的完整外链；未编码外链含 `/` 会被拆成多段，返回 404。
6. **Gemini 暂不登记**：`GetParser(gemini)` 仍返回 `nil`，登记路由只会得到 401；等解析器（URL path 模型名、path 改写、SSE 用量）一起实现时再加路由。

## 否决的方案

- **保留 `*`，在 handler 里按 path 校验**：仍然先匹配到通配路由，`format` 与路径的非法组合要在运行时判断，且无法阻止 SPA fallback 之前的误命中；白名单应该由路由层表达。
- **把路由表放数据库、由管理台配置**：入口集合是协议契约，随代码发布才可控；DB 配置会引入“库里有路由但二进制不认识”的错配，也绕不过各协议 handler 的编译期绑定。
- **文件 ID 段保留窄通配**：能完整兼容未编码外链，但会留下唯一一个透传入口，违背本次目标；改为要求 URL 编码，并保留 token 形式。
- **在 `frontend.go` 的 SPA fallback 里跳过 `/proxy/`**：把代理语义泄漏到静态资源层，且 `/proxy` 的 404 还会散落在两个文件；group 级兜底更内聚，也已被 `frontend_route_test.go` 覆盖。

## 代价与后果

- **破坏性**：依赖任意路径透传的调用方会从“上游处理”变为 404；图片/视频 URL 从 `/image/...`、`/video/generation|status/...` 迁移到 `/image-generation/...`、`/video-generation/...`，自定义路径必须先改 `proxy/router/routes.go`。
- 未编码的完整外链、相对 `/i/<token>` 不再能作为文件接口路径参数；响应里的 `id` 仍是外链 URL，作为路径参数时需 `encodeURIComponent`。
- `gemini` 请求从 401 变为 404；`POST .../v1/models` 不再回落到转发链路（404，且不写 `request_logs`）。
- 新增端点变成“改表 + 补路由测试 + 同步 README/接口文档”的固定动作，`proxy/AGENTS.md` 已写明禁止新增 `*` 透传路由。
