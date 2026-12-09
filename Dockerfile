# syntax=docker/dockerfile:1
#
# 三段构建：前端产物 → Go 二进制（含 go:embed 的管理台）→ 运行镜像。
# 前端产物不入库（frontend/dist/assets 被 .gitignore 忽略），所以必须在这里重新构建，
# 否则镜像里的管理台是空壳（JS/CSS 落到 SPA fallback 返回 HTML，页面白屏）。
#
# 构建参数由 .github/workflows/release.yml 传入：
#   GIT_SHA            提交号，写进 OCI revision 标签
#   DB_SCHEMA_VERSION  二进制内置的 constant.SchemaVersion，写进自定义标签，
#                      供 deploy/deploy.sh 在启动前与库里的 schema_meta 比对

# 与仓库根 .nvmrc 保持一致（Dockerfile 读不到它，升版本时两处一起改）
ARG NODE_IMAGE=node:24-bookworm-slim
ARG GO_IMAGE=golang:1.25.4-bookworm

FROM ${NODE_IMAGE} AS web
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM ${GO_IMAGE} AS build
WORKDIR /src
# mattn/go-sqlite3 依赖 cgo，必须带 gcc 编译；不装 gcc 的镜像会在 go build 阶段报错。
RUN apt-get update \
 && apt-get install -y --no-install-recommends gcc libc6-dev \
 && rm -rf /var/lib/apt/lists/*
ENV CGO_ENABLED=1
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# 用前端阶段构建出的 dist 覆盖上下文里的空壳（上下文里已被 .dockerignore 排除）
COPY --from=web /src/frontend/dist ./frontend/dist
RUN go build -buildvcs=false -trimpath -ldflags="-s -w" -o /out/aiapi .

FROM debian:bookworm-slim

ARG GIT_SHA=unknown
ARG DB_SCHEMA_VERSION=0

LABEL org.opencontainers.image.title="aiapi" \
      org.opencontainers.image.source="https://github.com/lijcoder/aiapi" \
      org.opencontainers.image.revision="${GIT_SHA}" \
      org.aiapi.db-schema-version="${DB_SCHEMA_VERSION}"

# curl：容器 HEALTHCHECK 用；sqlite3：手工迁移与备份可以直接在容器里执行；
# tzdata：日志轮转与每日 02:00 的图床清理按本地时间跑，缺时区会退化成 UTC。
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates curl sqlite3 tzdata \
 && rm -rf /var/lib/apt/lists/*

ENV TZ=Asia/Shanghai

WORKDIR /app
COPY --from=build /out/aiapi /app/aiapi
# 迁移 SQL 随镜像发布：版本不匹配的启动报错里指向的台账要能在容器里读到
COPY --from=build /src/sql /app/sql

# 用数值 UID 而不是在镜像里建用户：绑定宿主数据目录时只要求属主对齐（见 deploy/.env.example）。
# 宿主的 /data/aiapi/data 必须 chown 成同一个 UID，否则 SQLite 写不了 WAL 而启动失败。
USER 10001:10001

EXPOSE 8888

# 只做存活探针（能返回 SPA index 即进程活着）；数据库不可用时进程会在启动阶段 panic 退出，
# 不依赖这个探针发现。不要改成探数据库，否则健康检查会变成第二个写入方。
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD curl -fsS -o /dev/null http://127.0.0.1:8888/ || exit 1

ENTRYPOINT ["/app/aiapi"]
CMD ["--data-dir", "/data", "--port", "8888"]
