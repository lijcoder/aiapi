# ECS 部署 Runbook（Docker）

> 按顺序执行的**操作手册**，记录本项目在阿里云 ECS 上的实际部署路径与踩过的坑。
> 概念与策略（数据目录、备份规则、升级语义、数据表）见 [`deployment.md`](deployment.md)；迁移 SQL 见 [`../sql/migrations/README.md`](../sql/migrations/README.md)。

## 0. 固定信息

| 项 | 值 |
|---|---|
| ECS | Alibaba Cloud Linux 4，2 vCPU / 1.6 GiB 可见内存 / 40 G |
| 数据目录 | `/data/aiapi/data`（`db/`、`logs/`、`keys/`、`files/`） |
| 控制面 | `/opt/aiapi/app`（git clone，提供 `deploy/` 与 `sql/`） |
| 证书 | `/opt/aiapi/certs`（`fullchain.pem` + `privkey.pem`） |
| 备份 | `/opt/aiapi/backup` |
| 镜像 | `crpi-<实例ID>-vpc.cn-hangzhou.personal.cr.aliyuncs.com/<命名空间>/aiapi:<tag>` |
| 容器用户 | UID/GID `10001`（数值，宿主机不需要有同名账号） |
| 当前对外入口 | `http://<IP>:6543`（`-p 6543:8888`，待换成 nginx 的 443） |

## 1. 一次性准备

### 1.1 安装 Docker

```bash
dnf install -y docker docker-compose-plugin
systemctl enable --now docker
```

两个不要：

- **不要用 `get.docker.com`**：该脚本只认固定几个发行版，Alinux 的 `ID_LIKE="anolis"` 不在表里，会直接 `ERROR: Unsupported distribution` 退出。
- **不要再加 `docker-ce.repo`**：Alinux 仓库自带 `docker` + `docker-compose-plugin`，第三方源两个包都提供 `/usr/bin/docker`，会冲突。

### 1.2 daemon.json

```bash
cat > /etc/docker/daemon.json <<'EOF'
{
  "registry-mirrors": ["https://<加速器ID>.mirror.aliyuncs.com"],
  "log-driver": "json-file",
  "log-opts": { "max-size": "10m", "max-file": "2" }
}
EOF
systemctl restart docker
```

- `registry-mirrors` 只加速**已缓存**的公共镜像；未缓存的（如 `nginx:1.28-alpine`）会回退直连 Docker Hub 并 15 秒超时，所以 nginx 镜像需要提前同步进 ACR。
- `log-opts` 把每个容器日志限制在约 20 MB；不设的话 40 G 盘会被日志吃满。

### 1.3 其余依赖

```bash
dnf install -y sqlite git
timedatectl set-timezone Asia/Shanghai
free -h | grep -i swap        # 为 0 时建议加 2G swap
```

`sqlite` 用于建库、备份、迁移；`git` 用于 clone 控制面。

### 1.4 登录 ACR

```bash
docker login crpi-<实例ID>-vpc.cn-hangzhou.personal.cr.aliyuncs.com
```

- 用户名：阿里云账号名；RAM 用户去掉 `@<账号>.onaliyun.com` 后缀。
- 密码：控制台「仓库管理 → 访问凭证」设置的固定密码。
- **公网域名与 VPC 域名的凭据分别记录**：ECS 用 `-vpc` 域名，GitHub Actions 用公网域名，`docker login` 是按域名存的。

## 2. 数据准备

### 2.1 复用已有数据

```bash
mkdir -p /opt/aiapi/backup
sqlite3 /data/aiapi/data/db/aiapi.db ".backup '/opt/aiapi/backup/aiapi-$(date +%F-%H%M).db'"
sqlite3 /opt/aiapi/backup/aiapi-*.db "PRAGMA integrity_check;"
chown -R 10001:10001 /data/aiapi/data
```

### 2.2 全新机器建库

```bash
mkdir -p /data/aiapi/data/db
sqlite3 /data/aiapi/data/db/aiapi.db < /opt/aiapi/app/sql/sqlite.sql
sqlite3 /data/aiapi/data/db/aiapi.db < /opt/aiapi/app/sql/init-data.sql
chown -R 10001:10001 /data/aiapi/data
sqlite3 /data/aiapi/data/db/aiapi.db "SELECT version FROM schema_meta WHERE id = 1;"   # 期望 4
```

三条硬约束：

1. **不要用 `cp -r` 拷运行中的库**。WAL 模式下主文件与 `-wal` 可能来自不同时刻，轻则丢最近写入，重则 `database disk image is malformed`；一律用 `sqlite3 .backup`（在线、时间点一致）。
2. **`chown` 必须在建库之后**。先 chown 再建库，建出来的文件属主是 root，容器以 10001 运行会写不了 WAL。
3. **不要设置** `AIAPI_JWT_SECRET` / `AIAPI_CRYPTO_SECRET`。环境变量优先级高于 `keys/` 文件，设置它们等于轮换密钥：登录会话全失效，历史密文（2FA、Provider 配置、API Key 原文）永久解不开。

## 3. 首次启动

### 3.1 当前形态（nginx 未就绪）

```bash
docker run -d --name aiapi \
  --restart unless-stopped \
  -p 6543:8888 \
  -v /data/aiapi/data:/data \
  crpi-<实例ID>-vpc.cn-hangzhou.personal.cr.aliyuncs.com/<命名空间>/aiapi:<tag>
```

镜像 `CMD` 已带 `--data-dir /data --port 8888`，不用额外传参。

### 3.2 目标形态（compose + nginx）

```bash
cd /opt/aiapi/app && git pull --ff-only
cd deploy && cp .env.example .env && chmod 600 .env    # 首次
./deploy.sh v1.0.0
```

`deploy.sh` 依次做：`pull` → 数据目录可写性 → 证书就位 → 库结构版本比对 → `up -d` → 等健康检查。任一不通过就退出，旧容器不动。

### 3.3 验收

```bash
sleep 35
docker inspect --format 'health={{.State.Health.Status}}' aiapi    # healthy
docker logs --tail=10 aiapi                                       # secret loaded / store init success / server starting
curl -s -o /dev/null -w '%{http_code}\n' http://127.0.0.1:6543/   # 200
docker image inspect <镜像> --format 'schema={{index .Config.Labels "org.aiapi.db-schema-version"}} arch={{.Os}}/{{.Architecture}}'
```

浏览器再确认三项：能登录、Provider 列表能显示（说明 `crypto.key` 解密正常）、模型与 API Key 页有数据。

`curl -I` 会返回 **405**，因为 `-I` 发的是 HEAD，而 SPA 路由只注册 GET；用 `-o /dev/null -w '%{http_code}'` 才是正确测法。

## 4. 日常升级

版本由镜像 tag 决定。**先看 `constant.SchemaVersion` 有没有变**，再选路径。

### A 类：表结构未变（绝大多数）

```bash
# 当前形态
docker pull <镜像>:v1.1.0
docker rm -f aiapi && docker run -d --name aiapi ... <镜像>:v1.1.0

# 目标形态
cd /opt/aiapi/app/deploy && ./deploy.sh v1.1.0
```

### B 类：`SchemaVersion` 变了

```bash
sqlite3 /data/aiapi/data/db/aiapi.db ".backup '/opt/aiapi/backup/before-v5-$(date +%F).db'"
docker stop aiapi
# 按 CHANGELOG 与 sql/migrations/README.md 执行缺失迁移，重跑 init-data.sql
sqlite3 /data/aiapi/data/db/aiapi.db \
  "UPDATE schema_meta SET version = <N>, applied_at = datetime('now','localtime') WHERE id = 1;"
docker start aiapi
```

**回滚语义**：没跑迁移 → 换回旧 tag 即可；已跑迁移 → 旧镜像会被判「库比二进制新」而拒绝启动，只能「停容器 + 恢复备份 + 旧 tag」。所以备份是回滚的唯一依据。

## 5. 故障与回滚

| 现象 | 原因与处理 |
|---|---|
| 容器反复重启，日志 `database schema vN is older/newer` | 库版本与镜像标签不一致；跑迁移或换标签 |
| `permission denied` / `unable to open database file` | 漏了 `chown`；或 SELinux enforcing 拦了 bind mount |
| `database is locked` | 同一库被两个进程写（旧服务没停干净） |
| 健康检查长期 `starting` | 端口没绑上，看 `docker logs` 是否有 `server starting` |
| 拉镜像 `unauthorized` | 登录名/密码错；或登录的是公网域名却用 VPC 域名拉 |
| 拉镜像超时 | 用了公网域名；或该镜像不在加速器缓存里 |
| 浏览器一直跳回登录页 | 反代没传 `X-Forwarded-Proto`（改用 nginx 后由配置保证） |

回滚到旧二进制（`/data/aiapi/bin/aiapi` 仍保留时）：

```bash
docker rm -f aiapi
nohup /data/aiapi/bin/aiapi -port 6543 -data-dir /data/aiapi/data >/tmp/aiapi.log 2>&1 &
```

## 6. 尚未完成

| 项 | 说明 |
|---|---|
| nginx 镜像进 ACR | ECS 拉不到 Docker Hub，需由 CI 从官方源拉取后推送 |
| HTTPS 与证书 | 证书放 `/opt/aiapi/certs`；大陆地域 80/443 需备案 |
| 证书自动续期 | 宿主机 acme.sh（DNS-01 或 HTTP-01）+ `nginx -s reload` |
| 切到 compose | 之后 `deploy.sh` 才可用（含版本预检） |
| 备份 cron + 异地 | 每日 `.backup` 同步 OSS；**排除 `keys/`**，`files/` 与库同备 |
| 登录限流 | 应用无内置限流，需在 nginx 加 `limit_req` |
| 安全组收口 | 最终只留 80/443，停用 6543 |
| 优雅停机 | 升级会切断进行中的 SSE，见 [`../TODO.md`](../TODO.md) 第 11 项 |
| 合并 PR | 合并后 ECS 控制面切回 `main` |

## 7. 踩过的坑

1. `get.docker.com` 不认 Alinux（`ID_LIKE=anolis`）→ 用系统包。
2. Alinux 自带的就是真 Docker，不需要 `docker-ce.repo`。
3. Docker Hub 直连超时；加速器只对缓存镜像有效，未缓存的要手动同步。
4. ACR 公网域名与 VPC 域名的登录凭据分开存。
5. `curl -I` 对 SPA 返回 405，不是服务坏了。
6. `chown -R` 在大 `files/` 目录上较慢，可在旧服务运行时先做以压缩停机时间。
7. 拷 SQLite 库一律用 `.backup`，不用 `cp`。
8. 不备份 `keys/`，也不用环境变量注入密钥。
9. `docker stop` 会直接杀掉进程（无 SIGTERM 处理），升级会截断进行中的流式请求。
