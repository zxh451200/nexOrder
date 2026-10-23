#!/bin/sh
# 一键重新初始化（Docker Compose）：校验 -> 停服 -> 备份 -> 清库 -> 重新初始化 -> 起服务。
# 宿主机二进制部署请继续用框架自带的 deploy/reinit.sh + nexadmin-server reinit。
set -eu
DEPLOY_DIR=$(cd "$(dirname "$0")" && pwd)
. "$DEPLOY_DIR/lib.sh"
umask 077

YES=0
DRY_RUN=0
ADMIN_PASSWORD_OPT=''

usage() {
	cat <<'EOF'
用法: ./reinit.sh [选项]
  --yes                    跳过 REPLACE 确认（仍会先备份）
  --dry-run                只打印计划，不备份、不删除
  --admin-password <密码>  重新初始化时指定的管理员密码（默认随机生成）
  -h, --help               显示本帮助

会清空数据库、上传目录和初始化标记（先备份），然后重建表/种子/管理员。
EOF
}

while [ $# -gt 0 ]; do
	case "$1" in
		--yes) YES=1 ;;
		--dry-run) DRY_RUN=1 ;;
		--admin-password)
			[ $# -ge 2 ] || die "--admin-password 需要参数"
			ADMIN_PASSWORD_OPT=$2
			shift
			;;
		-h|--help) usage; exit 0 ;;
		*) die "未知参数: $1（--help 查看用法）" ;;
	esac
	shift
done

if [ ! -f "$ENV_FILE" ]; then
	if [ "$DRY_RUN" = 1 ]; then
		warn "未找到 $ENV_FILE（dry-run 使用默认值展示计划）。"
	else
		die "缺少 $ENV_FILE：数据库口令是首次部署时生成的，请先运行 install.sh / install.bat。"
	fi
fi
load_env
if [ "$DRY_RUN" != 1 ] && [ -z "$DB_PASS" ]; then
	die "POSTGRES_PASSWORD 为空，无法连接数据库。请先运行 install.sh / install.bat。"
fi

printf '%s' "$DB_USER" | grep -Eq '^[A-Za-z0-9_]+$' || die "POSTGRES_USER 只能包含字母、数字、下划线。"
printf '%s' "$DB_NAME" | grep -Eq '^[A-Za-z0-9_]+$' || die "POSTGRES_DB 只能包含字母、数字、下划线。"
admin_user_valid "$ADMIN_USER" || die "管理员账号需以字母开头，3-32 位字母/数字/下划线: $ADMIN_USER"
SITE_NAME=$(printf '%s' "$SITE_NAME" | tr -d '\r\n')
[ -n "$SITE_NAME" ] || die "站点名称不能为空。"
[ -n "$TZ_NAME" ] || die "时区不能为空（例如 Asia/Shanghai）。"

if [ -n "$ADMIN_PASSWORD_OPT" ]; then
	ADMIN_PASS=$ADMIN_PASSWORD_OPT
else
	ADMIN_PASS=$(new_admin_password)
fi
[ -n "$ADMIN_PASS" ] || die "生成管理员密码失败（请检查 openssl 或 /dev/urandom）。"
password_strong "$ADMIN_PASS" || die "管理员密码至少 8 位，且包含大写、小写、数字、符号中的至少 3 类。"

STAMP=$(date +%Y%m%d-%H%M%S)-$$
SQL_FILE="$BACKUP_DIR/reinit-$STAMP.sql"
UPLOADS_FILE="$BACKUP_DIR/reinit-$STAMP-uploads.tar.gz"

say "========== 一键重新初始化 =========="
say "数据库:     postgres 容器 / $DB_NAME"
say "将执行:"
say "  1. 校验应用数据库连接与时区，然后停止 app"
say "  2. 备份数据库 -> $SQL_FILE（失败即中止）"
say "  3. 有上传目录时备份 -> $UPLOADS_FILE"
say "  4. 删除 public schema 中的所有表、上传目录、初始化标记"
say "  5. 用新管理员密码重新初始化（迁移/种子/管理员全部重建）"
say "  6. 启动 app 并等待健康检查"
say ""
say "保留: config 卷、日志、备份文件。"
say "提醒: 远程对象存储（S3/OSS）里的文件不会被删除，需要手工清理。"
say ""

if [ "$DRY_RUN" = 1 ]; then
	say "（dry-run：以上只是计划，未执行任何操作。）"
	exit 0
fi

need_docker
compose up -d postgres || die "启动 Postgres 失败。"
wait_postgres

say "校验应用数据库连接 ..."
if ! app_db_preflight; then
	die "应用无法用当前 .env 连接数据库（口令/库名可能不一致），已中止（未改动任何数据）。"
fi
if ! tz_present "$TZ_NAME"; then
	die "时区无效或容器缺少 tzdata: $TZ_NAME，已中止（未改动任何数据）。"
fi

if ! TABLES=$(compose exec -T postgres psql -U "$DB_USER" -d "$DB_NAME" -tAc "SELECT count(*) FROM information_schema.tables WHERE table_schema='public'"); then
	die "无法读取数据库表数量，已中止（未改动任何数据）。"
fi
TABLES=$(printf '%s' "$TABLES" | tr -d '[:space:]')
say "当前数据库共 $TABLES 张表。"

if [ "$YES" != 1 ]; then
	printf '输入 REPLACE 确认执行: '
	ANSWER=''
	read -r ANSWER || true
	if [ "$ANSWER" != "REPLACE" ]; then
		say "已取消，未做任何改动。"
		exit 0
	fi
fi

compose stop app >/dev/null 2>&1 || true
if [ -n "$(compose ps -q app 2>/dev/null || true)" ]; then
	die "无法停止 app（容器仍在运行），已中止（未改动任何数据）。"
fi
mkdir -p "$BACKUP_DIR"
chmod 700 "$BACKUP_DIR" 2>/dev/null || true

say "备份数据库到 $SQL_FILE ..."
if ! compose exec -T postgres pg_dump --no-owner --no-privileges -U "$DB_USER" -d "$DB_NAME" > "$SQL_FILE"; then
	rm -f "$SQL_FILE"
	die "数据库备份失败，已中止（未改动任何数据；app 已停止，可运行 docker compose ... start 恢复）。"
fi
if [ ! -s "$SQL_FILE" ]; then
	rm -f "$SQL_FILE"
	die "数据库备份为空，已中止（未改动任何数据；app 已停止，可运行 docker compose ... start 恢复）。"
fi
SQL_SHA=$(sha256_of "$SQL_FILE" || true)
if ! printf '%s' "$SQL_SHA" | grep -Eq '^[0-9a-f]{64}$'; then
	die "数据库备份已保存到 $SQL_FILE，但计算校验值失败，已中止（未改动任何数据；app 已停止）。"
fi
printf '%s  %s\n' "$SQL_SHA" "$(basename "$SQL_FILE")" > "$SQL_FILE.sha256"
chmod 600 "$SQL_FILE" "$SQL_FILE.sha256" 2>/dev/null || true

if ! HAS_UPLOADS=$(compose run --rm -T --entrypoint sh app -c 'if [ -d /app/data/uploads ]; then echo yes; else echo no; fi'); then
	die "检查上传目录失败，已中止（未改动任何数据；app 已停止）。"
fi
HAS_UPLOADS=$(printf '%s' "$HAS_UPLOADS" | tr -d ' \r\n')
case "$HAS_UPLOADS" in
	yes)
		say "备份上传目录到 $UPLOADS_FILE ..."
		if ! compose run --rm -T --entrypoint sh app -c 'tar -cz -C /app/data uploads' > "$UPLOADS_FILE"; then
			rm -f "$UPLOADS_FILE"
			die "上传目录备份失败，已中止（未改动任何数据；app 已停止）。"
		fi
		if [ ! -s "$UPLOADS_FILE" ]; then
			rm -f "$UPLOADS_FILE"
			die "上传目录备份为空，已中止（未改动任何数据；app 已停止）。"
		fi
		chmod 600 "$UPLOADS_FILE" 2>/dev/null || true
		;;
	no) say "没有上传目录，跳过上传备份。" ;;
	*) die "上传目录检查返回异常（$HAS_UPLOADS），已中止（未改动任何数据；app 已停止）。" ;;
esac

say "清空数据库 ..."
compose exec -T postgres psql -v ON_ERROR_STOP=1 -U "$DB_USER" -d "$DB_NAME" \
	-c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;' \
	|| die "清空数据库失败；备份保存在 $SQL_FILE。"
say "删除上传目录与初始化标记 ..."
if ! compose run --rm -T --entrypoint sh app -c 'rm -rf /app/data/uploads /app/data/.initialized'; then
	warn "删除上传目录/初始化标记失败；继续重新初始化（init 会重建标记），请稍后手工清理 /app/data/uploads。"
fi

say "重新初始化（迁移/种子/管理员）..."
if ! run_init "$ADMIN_USER" "$ADMIN_PASS" "$SITE_NAME" "$TZ_NAME"; then
	show_app_logs
	die "重新初始化失败；数据库备份保存在 $SQL_FILE。应用已停止，修正后可重跑 reinit.sh。"
fi
say "管理员: $ADMIN_USER"
say "新密码: $ADMIN_PASS（只显示这一次，请立即保存）"

compose up -d --force-recreate app || die "启动 app 失败；数据库已重建，备份保存在 $SQL_FILE。"
wait_app
installed_set reset_at "$(utc_now)"

if [ "$BIND_IP" = "0.0.0.0" ]; then
	warn "管理端监听 0.0.0.0:$HTTP_PORT（HTTP 明文）。公网部署请用防火墙限制来源，并用 Caddy/Nginx 终止 TLS。"
fi

cat <<EOF

================ 重新初始化完成 ================
访问地址: http://127.0.0.1:$HTTP_PORT
管理员:   $ADMIN_USER
新密码:   $ADMIN_PASS

数据库备份: $SQL_FILE
校验文件:   $SQL_FILE.sha256
（旧管理员密码已失效。）
================================================
EOF
