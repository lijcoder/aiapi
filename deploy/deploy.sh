#!/bin/sh
#
# 把「指定的镜像 tag」拉到本机并替换容器。
#
#   ./deploy.sh v1.0.0
#
# 只做五件事：pull → 数据目录可写性检查 → 证书就位检查 → 库结构版本比对 → up -d 并等健康检查。
# **不迁移、不备份、不回滚**：数据库结构变更必须人工完成（见 docs/deployment.md）。
# 检查不通过时脚本直接退出，旧容器继续对外服务。
set -eu

cd "$(dirname "$0")"

TAG="${1:-}"
if [ -z "$TAG" ]; then
	echo "用法: $0 <镜像 tag>    例：$0 v1.0.0" >&2
	exit 2
fi
if [ ! -f .env ]; then
	echo "缺少 .env：先 cp .env.example .env 并填写" >&2
	exit 2
fi

set -a
. ./.env
set +a

: "${ACR_IMAGE:?ACR_IMAGE 未在 .env 配置}"
DATA_DIR="${DATA_DIR:-/data/aiapi/data}"
CERT_DIR="${CERT_DIR:-/opt/aiapi/certs}"
APP_UID="${APP_UID:-10001}"
APP_GID="${APP_GID:-10001}"
DOMAIN="${DOMAIN:-<域名>}"
IMAGE="$ACR_IMAGE/aiapi:$TAG"

# 供 docker-compose.yml 插值：命令行 tag 优先于 .env 里的 IMAGE_TAG
export IMAGE_TAG="$TAG" DATA_DIR CERT_DIR APP_UID APP_GID

if [ ! -f "$DATA_DIR/db/aiapi.db" ]; then
	echo "数据库不存在：$DATA_DIR/db/aiapi.db" >&2
	echo "首次部署须手工初始化（sql/sqlite.sql + sql/init-data.sql），见 docs/deployment.md" >&2
	exit 1
fi

for f in fullchain.pem privkey.pem; do
	if [ ! -r "$CERT_DIR/$f" ]; then
		echo "证书缺失：$CERT_DIR/$f" >&2
		echo "自己申请的证书放到 CERT_DIR（见 docs/deployment.md「HTTPS 与反向代理」）" >&2
		exit 1
	fi
done

echo "==> 拉取镜像 $IMAGE"
docker compose pull --quiet app

echo "==> 检查数据目录可写（容器以 $APP_UID:$APP_GID 运行）"
if ! docker run --rm -u "$APP_UID:$APP_GID" -v "$DATA_DIR:/data" \
	--entrypoint sh "$IMAGE" \
	-c ': > /data/db/.write-test && rm -f /data/db/.write-test && test -w /data/db/aiapi.db'; then
	echo "数据目录或数据库文件不可写：执行 chown -R $APP_UID:$APP_GID $DATA_DIR 后重试" >&2
	exit 1
fi

echo "==> 比对数据库结构版本"
want=$(docker image inspect -f '{{index .Config.Labels "org.aiapi.db-schema-version"}}' "$IMAGE" 2>/dev/null || true)
have=$(docker run --rm -u "$APP_UID:$APP_GID" -v "$DATA_DIR:/data" \
	--entrypoint sqlite3 "$IMAGE" /data/db/aiapi.db \
	"SELECT version FROM schema_meta WHERE id = 1;" 2>/dev/null || true)

if [ -z "$want" ] || [ "$want" = "<no value>" ] || [ "$want" = "0" ]; then
	echo "    镜像未声明结构版本（未由 release.yml 构建），跳过比对"
elif [ "$have" != "$want" ]; then
	cat >&2 <<EOF
数据库结构版本不匹配：镜像要求 v$want，库里是 v${have:-未知}。

本次升级涉及表结构，脚本不会代做迁移。按 docs/deployment.md 的「升级 · B 类」执行：
  1. 备份：sqlite3 $DATA_DIR/db/aiapi.db ".backup '<备份文件>'"
  2. 停容器：docker compose down
  3. 按 CHANGELOG 与 sql/migrations/README.md 执行缺失迁移，并更新 schema_meta
  4. 重新执行 ./deploy.sh $TAG

旧容器未被改动，仍在按原版本运行。
EOF
	exit 1
fi

echo "==> 启动 $TAG"
docker compose up -d --remove-orphans

echo "==> 等待健康检查"
status=unknown
i=0
while [ "$i" -lt 60 ]; do
	status=$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' aiapi 2>/dev/null || echo missing)
	case "$status" in
	healthy | running) break ;;
	exited | dead) break ;;
	esac
	i=$((i + 1))
	sleep 1
done

if [ "$status" != healthy ] && [ "$status" != running ]; then
	echo "启动失败（容器状态：$status），最近日志：" >&2
	docker compose logs --tail=80 app >&2 || true
	exit 1
fi

if [ "$(docker inspect -f '{{.State.Running}}' aiapi-nginx 2>/dev/null || echo false)" != "true" ]; then
	echo "nginx 未运行（证书不匹配、配置有误或 80/443 被占用），最近日志：" >&2
	docker compose logs --tail=40 nginx >&2 || true
	echo "改过 nginx/aiapi.conf 或换过证书后可只 reload：docker exec aiapi-nginx nginx -s reload" >&2
	exit 1
fi

echo "已就绪：https://$DOMAIN"
echo "  镜像：$IMAGE"
echo "  库结构：v${have:-未标记}"
