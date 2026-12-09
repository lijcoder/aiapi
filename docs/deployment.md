# 部署与运维

> 首次安装与调用示例见 [`../README.md`](../README.md)；数据库结构与迁移见 [`../sql/AGENTS.md`](../sql/AGENTS.md) 与 [`../sql/migrations/README.md`](../sql/migrations/README.md)。
>
> 按步骤执行的部署手册（环境准备、首次启动、升级、故障处置）见 [`deploy-runbook.md`](deploy-runbook.md)。

## 部署形态

生产部署是单实例、两容器，数据在宿主的 bind mount 里，**容器无状态、升级只换镜像**：

```
/opt/aiapi/app/        # git clone 的控制面：deploy/（compose、nginx 配置、deploy.sh）与 sql/
/data/aiapi/data/      # 数据目录，挂到容器 /data，升级不碰
```

- **app**：Go 二进制（管理台已 `go:embed`），只监听容器内 8888，不映射到宿主。
- **nginx**：官方 `nginx:1.28-alpine`，反代到 `app:8888`；TLS 证书由你自己申请后挂进来，**不自动签发、不自动续期**。
- **镜像**：GitHub Actions 在打 tag 时构建（[`../.github/workflows/release.yml`](../.github/workflows/release.yml)），推到阿里云 ACR 个人版；ECS 只 `docker pull`，**不在 ECS 上构建**——2C2G 编译 Go + 前端会 OOM。

## 数据目录

```
<数据目录>/                     # 默认 ~/.aiapi；Docker 部署固定为 /data（宿主 /data/aiapi/data）
├── db/aiapi.db                # SQLite（WAL，busy_timeout=5000）；应用不自动创建，须手工初始化
├── logs/app.log               # 应用日志（同时输出 stdout）
├── files/                     # 图床物理文件（按 sha256 两级目录组织）；每天 02:00 清理过期文件
└── keys/
    ├── jwt.key                # 签名密钥（0600）
    └── crypto.key             # 加密密钥（0600）
```

只有 `db/aiapi.db` 必须手工创建；`logs/`、`files/`、`keys/` 由应用在需要时自动创建（权限 0700/0600）。密钥加载优先级：**环境变量 > 密钥文件 > 自动生成**。

> ⚠️ **轮换密钥的后果**：签名密钥轮换 → 所有登录会话失效（用户重登）；加密密钥轮换 → 历史密文（2FA 密钥、Provider 配置、API Key 原文）无法解密，需重新绑定/保存。**不要用环境变量覆盖 `keys/`**（`deploy/.env.example` 有说明），备份数据库时也不要带上 `keys/`。

## 首次部署

```bash
# 1. 控制面与数据目录（安全组：22 限源 IP、80、443；域名 A 记录指向本机）
git clone --depth 1 https://github.com/lijcoder/aiapi /opt/aiapi/app
mkdir -p /data/aiapi/data/db

# 2. 初始化数据库（只在新建库时执行）
cd /opt/aiapi/app
sqlite3 /data/aiapi/data/db/aiapi.db < sql/sqlite.sql      # 建表，并写入 schema_meta 版本行
sqlite3 /data/aiapi/data/db/aiapi.db < sql/init-data.sql   # 角色/权限/菜单/默认配置（INSERT OR IGNORE，可重复执行）
# 初始化出来的文件属主是 root；容器以 APP_UID 运行，必须改回去，否则写不了 WAL
chown -R 10001:10001 /data/aiapi/data

# 3. 配置
cd deploy && cp .env.example .env && chmod 600 .env
# 编辑 .env：ACR_IMAGE（含命名空间）、DOMAIN、DATA_DIR、CERT_DIR

# 4. 登录 ACR（个人版用控制台设的固定密码，只需一次；之后由 ~/.docker/config.json 复用）
docker login registry.cn-hangzhou.aliyuncs.com

# 5. 放证书（自己申请，两个文件名固定：fullchain.pem / privkey.pem）
mkdir -p /opt/aiapi/certs && cp <证书文件> /opt/aiapi/certs/fullchain.pem
cp <私钥文件> /opt/aiapi/certs/privkey.pem
```

| 变量 | 说明 |
|------|------|
| `ACR_IMAGE` | 镜像仓库前缀（含命名空间）；ECS 与 ACR 同地域时用 `registry-vpc.<region>.aliyuncs.com/<命名空间>` 走内网 |
| `CERT_DIR` | 证书目录，需含 `fullchain.pem` 与 `privkey.pem` |
| `DATA_DIR` | 宿主数据目录绝对路径 |
| `DOMAIN` | 站点域名，只用于脚本打印访问地址（nginx 是默认站点，不校验 Host） |
| `APP_UID` / `APP_GID` | 容器运行用户，须与数据目录属主一致 |

```bash
# 6. 拉起（tag 由 release.yml 产出）
./deploy.sh v1.0.0
```

管理员账号在初始化后手工插入（`password` 填 bcrypt 哈希，生成方式见 [`../README.md`](../README.md)）。首次登录后改密码、按需开 2FA。

`deploy.sh` 只做五件事：`pull` → 数据目录可写性检查 → 证书就位检查 → 库结构版本比对 → `up -d` 并等健康检查。**它不迁移、不备份、不回滚**；检查不通过时直接退出，旧容器继续服务。

## HTTPS 与反向代理

证书自己申请（阿里云免费证书、其他 CA 或自签都行），把**证书链**和**私钥**分别放成 `$CERT_DIR/fullchain.pem`、`$CERT_DIR/privkey.pem`；compose 把该目录只读挂到 `/etc/nginx/certs`。站点配置是 [`../deploy/nginx/aiapi.conf`](../deploy/nginx/aiapi.conf)，挂到 `/etc/nginx/conf.d/default.conf`。

配置里有四处不能删：

- `X-Forwarded-Proto $scheme`：后端 `c.Scheme()` 靠它决定 refresh cookie 的 `Secure` 标记（`manager/handler/login.go`），漏了会让 HTTPS 部署下发不带 Secure 的 cookie；
- `proxy_buffering off` 与 `proxy_read_timeout 3600s`：SSE 不能被攒住，也不能被默认 60 秒读超时切断；
- `client_max_body_size 30m`：与后端 `BodyLimit("30M")` 对齐，否则图床/文件上传在反代层就被 413。

**换证书**（续期后）只需替换两个文件再 reload，不用重启容器：

```bash
docker exec aiapi-nginx nginx -s reload
```

证书放在宿主、不放进镜像，所以续期与换 CA 都不涉及重新构建。改 `aiapi.conf` 后同样 reload。

拉不到 Docker Hub 时，把官方 nginx 镜像同步到自己的 ACR，再把 `.env` 的 `NGINX_IMAGE` 指过去。

暂时没有证书：放开 `deploy/docker-compose.yml` 里注释掉的 `ports`（只映射 `127.0.0.1`），安全组把 8888 限到你的出口 IP。这是明文 HTTP，只用于调试。

## 生产检查清单

- [ ] 数据库已初始化并备份，`keys/` 不随数据一起备份
- [ ] `deploy/.env` 权限 600，未设置任何密钥环境变量（密钥沿用 `keys/`）
- [ ] 安全组只开 22/80/443，8888 未暴露公网
- [ ] 域名已备案、HTTPS 可访问、证书有效期已确认（`docker exec aiapi-nginx nginx -T | grep ssl_certificate`）
- [ ] 证书续期已排期：换文件后 `docker exec aiapi-nginx nginx -s reload`
- [ ] 初始管理员密码已改，按需开启 2FA
- [ ] 登录接口无限流，已在 nginx 或安全组层做限流/封禁
- [ ] 备份 cron 与异地同步已就绪（见下）

## 日志

同时输出到 stdout 与 `<数据目录>/logs/app.log`，按大小轮转：单文件 100MB、保留 10 个备份、最长 30 天。级别固定为 Info（不可配置）。管理台「日志」页可查看最近 100 行；容器侧 `docker compose logs -f app`（`nginx` 同理看访问日志），json-file 驱动另限 10MB×2。

镜像固定 `TZ=Asia/Shanghai`，所以 02:00 的图床清理按本地时间触发（容器默认 UTC 时会偏 8 小时）。

## 备份

```bash
sqlite3 /data/aiapi/data/db/aiapi.db ".backup '/backup/aiapi-$(date +%F).db'"
sqlite3 /backup/aiapi-$(date +%F).db "PRAGMA integrity_check;"
```

宿主没有 `sqlite3` 时用镜像里的 CLI（`--entrypoint` 覆盖掉服务入口）：

```bash
docker run --rm -v /data/aiapi/data:/data --entrypoint sqlite3 <镜像> \
  /data/db/aiapi.db ".backup '/data/db/backup.db'"
```

`files/` 与数据库要一起保留（记录指向物理文件）；**不要把 `keys/` 一起备份**：密钥与数据分离，丢失密钥会导致密文字段永久无法解密。

## 升级

版本由镜像 tag 决定，升级就是换 tag。按是否涉及表结构分两类，**能否跳过手工步骤只看 `constant.SchemaVersion` 有没有变**。

### A 类：表结构没变（绝大多数）

```bash
cd /opt/aiapi/app && git pull --ff-only    # 控制面：compose、脚本、迁移 SQL
cd deploy && ./deploy.sh v1.1.0
```

回滚即换回旧 tag 再跑一次。停机时间只有「旧进程退出 + 新进程启动」那零点几秒。

### B 类：`SchemaVersion` 变了

```bash
cd /opt/aiapi/app/deploy

# 1. 备份（回滚全靠它，文件名带上旧版本号）
sqlite3 /data/aiapi/data/db/aiapi.db ".backup '/opt/aiapi/backup/before-v5-$(date +%F).db'"

# 2. 停容器，避免旧进程继续写库
docker compose down

# 3. 按 CHANGELOG 与 sql/migrations/README.md 手工执行缺失迁移
cd .. && sqlite3 /data/aiapi/data/db/aiapi.db < sql/migrations/v5-xxx.sql
sqlite3 /data/aiapi/data/db/aiapi.db < sql/init-data.sql    # 幂等，补齐菜单/权限/默认配置

# 4. 标记目标版本（行已存在；不存在时用 INSERT，见迁移台账）
sqlite3 /data/aiapi/data/db/aiapi.db \
  "UPDATE schema_meta SET version = <新版本>, applied_at = datetime('now','localtime') WHERE id = 1;"

# 5. 起新版本
cd deploy && ./deploy.sh v1.2.0
```

`deploy.sh` 会比对「镜像标签 `org.aiapi.db-schema-version`」与「库里 `schema_meta`」，不一致就退出。**迁移永远由人执行**，脚本只负责发现。

**schema 版本校验**：数据库结构版本记录在 `schema_meta` 表（单行，跨数据库通用），启动时与二进制内置的 `constant.SchemaVersion` 比对：

| 库里的版本 | 行为 |
|------------|------|
| 与二进制一致 | 正常启动 |
| 比二进制旧 | **拒绝启动**，提示要执行哪些迁移 |
| 比二进制新 | **拒绝启动**（二进制过旧，降级会丢列丢数据） |
| 没有版本标记（老库缺表） | 告警但允许启动 |

查询与补标记的具体语句见 [`../sql/migrations/README.md`](../sql/migrations/README.md)。

**回滚语义**：没跑迁移 → 换 tag；已经跑过迁移 → 旧镜像会被判「库比二进制新」而拒绝启动，只能「停容器 + 恢复备份 + 旧 tag」。所以第 1 步的备份不能省。

**升级会切断进行中的流式请求**：应用还没处理 `SIGTERM`（`docker stop` 直接杀进程），建议在低峰期升级，并提前告知流式调用方重试。

## 数据表

| 表 | 用途 |
|----|------|
| `providers` | 上游 Provider 配置（`config` 加密存储） |
| `api_keys` / `apikey_model_access` | 调用方 Key（哈希 + 密文 + 展示串）与模型白名单 |
| `models` | 模型、上游模型名、计费配置 |
| `usage_records` / `request_logs` | 计费用量（仅成功请求） / 请求日志（成败都记） |
| `recharge_records` | 充值流水（财务凭证，不建议清理） |
| `users` / `roles` / `user_roles` / `role_permission` | 用户、角色、接口级权限 |
| `menus` / `role_menus` | 菜单与角色菜单 |
| `user_sessions` | refresh token 会话（仅存哈希） |
| `system_settings` | 通用系统配置（KV 存储，如 `request_log_enabled`、`file_host_*`） |
| `schema_meta` | 数据库结构版本（单行） |

完整 DDL 见 [`../sql/sqlite.sql`](../sql/sqlite.sql)，种子数据见 [`../sql/init-data.sql`](../sql/init-data.sql)。
