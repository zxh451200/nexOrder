#!/bin/sh
# 一键部署（Docker Compose）。Windows 双击 install.bat；Linux/macOS: ./install.sh
# 构建镜像 -> 起 Postgres -> 初始化（建表/种子/管理员）-> 起服务 -> 打印一次性管理员密码。
set -eu
DEPLOY_DIR=$(cd "$(dirname "$0")" && pwd)
. "$DEPLOY_DIR/lib.sh"
umask 077

DRY_RUN=0
ADMIN_PASSWORD_OPT=''
PORT_OPT=''
SITE_OPT=''
ADMIN_USER_OPT=''

usage() {
	cat <<'EOF'
用法: ./install.sh [选项]
  --dry-run                只打印计划，不写文件、不创建容器
  --admin-password <密码>  指定管理员密码（默认随机生成，至少 8 位且含 3 类字符）
  --port <端口>            宿主机端口，默认 8080（写入 .env）
  --site-name <名称>       站点名称，默认 “NexOrder 进销存”
  --admin-user <账号>      管理员账号，默认 admin
  -h, --help               显示本帮助
EOF
}

while [ $# -gt 0 ]; do
	case "$1" in
		--dry-run) DRY_RUN=1 ;;
		--admin-password)
			[ $# -ge 2 ] || die "--admin-password 需要参数"
			ADMIN_PASSWORD_OPT=$2
			shift
			;;
		--port)
			[ $# -ge 2 ] || die "--port 需要参数"
			PORT_OPT=$2
			shift
			;;
		--site-name)
			[ $# -ge 2 ] || die "--site-name 需要参数"
			SITE_OPT=$2
			shift
			;;
		--admin-user)
			[ $# -ge 2 ] || die "--admin-user 需要参数"
			ADMIN_USER_OPT=$2
			shift
			;;
		-h|--help) usage; exit 0 ;;
		*) die "未知参数: $1（--help 查看用法）" ;;
	esac
	shift
done

load_env
DB_PASS_ORIG=$DB_PASS
if [ -n "$PORT_OPT" ]; then HTTP_PORT=$PORT_OPT; fi
if [ -n "$SITE_OPT" ]; then SITE_NAME=$SITE_OPT; fi
if [ -n "$ADMIN_USER_OPT" ]; then ADMIN_USER=$ADMIN_USER_OPT; fi
SITE_NAME=$(printf '%s' "$SITE_NAME" | tr -d '\r\n')
[ -n "$DB_PASS" ] || DB_PASS=$(gen_hex 16)
[ -n "$DB_PASS" ] || die "生成数据库密码失败（请检查 openssl 或 /dev/urandom）。"
if [ -n "$ADMIN_PASSWORD_OPT" ]; then
	ADMIN_PASS=$ADMIN_PASSWORD_OPT
else
	ADMIN_PASS=$(new_admin_password)
fi
[ -n "$ADMIN_PASS" ] || die "生成管理员密码失败（请检查 openssl 或 /dev/urandom）。"

case "$HTTP_PORT" in
	''|*[!0-9]*) die "端口必须是 1-65535 的数字: $HTTP_PORT" ;;
esac
[ "$HTTP_PORT" -ge 1 ] && [ "$HTTP_PORT" -le 65535 ] || die "端口必须是 1-65535 的数字: $HTTP_PORT"
printf '%s' "$DB_USER" | grep -Eq '^[A-Za-z0-9_]+$' || die "POSTGRES_USER 只能包含字母、数字、下划线。"
printf '%s' "$DB_NAME" | grep -Eq '^[A-Za-z0-9_]+$' || die "POSTGRES_DB 只能包含字母、数字、下划线。"
admin_user_valid "$ADMIN_USER" || die "管理员账号需以字母开头，3-32 位字母/数字/下划线: $ADMIN_USER"
[ -n "$SITE_NAME" ] || die "站点名称不能为空。"
[ -n "$TZ_NAME" ] || die "时区不能为空（例如 Asia/Shanghai）。"
password_strong "$ADMIN_PASS" || die "管理员密码至少 8 位，且包含大写、小写、数字、符号中的至少 3 类。"

if [ "$DRY_RUN" = 1 ]; then
	say "========== [dry-run] 一键部署计划 =========="
	say "编排文件: $COMPOSE_FILE"
	say "环境文件: $ENV_FILE（不存在则生成；数据库密码自动生成）"
	say "站点:     $SITE_NAME"
	say "时区:     $TZ_NAME"
	say "地址:     http://<本机>:$HTTP_PORT"
	say "管理员:   $ADMIN_USER / ********（执行时生成或使用 --admin-password）"
	say ""
	say "将依次执行:"
	say "  1. docker compose ... build"
	say "  2. docker compose ... up -d postgres && pg_isready"
	say "  3. docker compose ... run --rm -T --entrypoint sh app -c 'test -f /app/data/.initialized'"
	say "  4. 未初始化时: up -d app -> 非交互 init（配置/迁移/种子/管理员）-> force-recreate app"
	say "  5. 等待 /healthz 并通过容器健康检查"
	say ""
	say "dry-run 不写 .env/.installed，也不创建容器。"
	exit 0
fi

need_docker

if [ -z "$DB_PASS_ORIG" ] && deploy_volumes_exist; then
	die "检测到已有部署数据卷，但 $ENV_FILE 不存在或没有 POSTGRES_PASSWORD：数据库口令无法重建。请先恢复原 .env；确认要丢弃全部数据时再手动执行 docker compose ... down -v。"
fi

say "写入部署参数到 $ENV_FILE ..."
env_set POSTGRES_USER "$DB_USER"
env_set POSTGRES_DB "$DB_NAME"
env_set POSTGRES_PASSWORD "$DB_PASS"
env_set NEXADMIN_HTTP_PORT "$HTTP_PORT"
env_set NEXADMIN_BIND_IP "$BIND_IP"
env_set NEXADMIN_SITE_NAME "$SITE_NAME"
env_set NEXADMIN_TZ "$TZ_NAME"
env_set NEXADMIN_ADMIN_USER "$ADMIN_USER"
env_set NEXADMIN_SSO_ISSUER "$(env_get NEXADMIN_SSO_ISSUER '')"

say "构建镜像（首次会拉取依赖，可能较慢）..."
compose build || die "镜像构建失败。"

say "启动 Postgres ..."
compose up -d postgres || die "启动 Postgres 失败。"
wait_postgres

MARKER_CODE=0
compose_quiet run --rm -T --entrypoint sh app -c 'test -f /app/data/.initialized' || MARKER_CODE=$?
case "$MARKER_CODE" in
	0)
		USER_COUNT=$(db_user_count || true)
		case "$USER_COUNT" in
			''|*[!0-9]*) die "检测到初始化标记，但无法读取用户表（sys_user）；为避免误初始化已中止。" ;;
		esac
		if [ "$USER_COUNT" -le 0 ]; then
			die "检测到初始化标记，但数据库里没有用户（状态不一致）。请运行 reinit.sh 重新初始化。"
		fi
		if ! app_db_preflight; then
			die "检测到已初始化，但应用无法用当前 .env 连接数据库（口令/库名可能不一致）。请恢复正确的 .env 后重试。"
		fi
		say "检测到已初始化（/app/data/.initialized），跳过初始化，仅启动服务。"
		say "（如需重新初始化，请运行 reinit.sh / reinit.bat。）"
		compose up -d app || die "启动 app 失败。"
		wait_app
		say "服务地址: http://127.0.0.1:$HTTP_PORT"
		exit 0
		;;
	1) : ;;
	*) die "检查初始化标记失败（退出码 $MARKER_CODE），已中止。" ;;
esac

say "启动 app（初始化向导模式）..."
compose up -d app || die "启动 app 失败。若端口 $HTTP_PORT 被占用，请改 --port 或 .env 后重试。"
wait_app

say "写入配置、执行迁移、创建管理员 ..."
if ! run_init "$ADMIN_USER" "$ADMIN_PASS" "$SITE_NAME" "$TZ_NAME"; then
	show_app_logs
	die "初始化失败。修复后重跑 install.sh；如库中已有残留数据，可运行 reinit.sh 从头初始化。"
fi
say "初始化成功。管理员: $ADMIN_USER"
say "初始密码: $ADMIN_PASS（只显示这一次，请立即保存）"

say "切换到正常模式 ..."
compose up -d --force-recreate app || die "重建 app 容器失败（数据库与管理员已创建，密码见上）。"
wait_app

installed_set installed_at "$(utc_now)"
installed_set port "$HTTP_PORT"
installed_set site_name "$SITE_NAME"
installed_set database "$DB_NAME"
installed_set admin_user "$ADMIN_USER"

if [ "$BIND_IP" = "0.0.0.0" ]; then
	warn "管理端监听 0.0.0.0:$HTTP_PORT（HTTP 明文）。公网部署请用防火墙限制来源，并用 Caddy/Nginx 终止 TLS。"
fi

cat <<EOF

================ 一键部署完成 ================
访问地址: http://127.0.0.1:$HTTP_PORT
管理员:   $ADMIN_USER
初始密码: $ADMIN_PASS

请立即登录并保存密码（只显示这一次，不会写入磁盘）。
数据库密码保存在: $ENV_FILE（权限 600），请一并备份。
日志: docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" logs -f app
重置: $DEPLOY_DIR/reinit.sh（Windows: reinit.bat）
==============================================
EOF
