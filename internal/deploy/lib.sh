#!/bin/sh
# 一键部署共用函数（用户区 internal/deploy，被 install.sh / reinit.sh source）。
# 只依赖 POSIX sh、docker compose v2、常见 coreutils；不修改框架区。

DEPLOY_DIR=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$DEPLOY_DIR/../.." && pwd)
COMPOSE_FILE="$DEPLOY_DIR/docker-compose.yml"
ENV_FILE="$DEPLOY_DIR/.env"
INSTALLED_FILE="$DEPLOY_DIR/.installed"
BACKUP_DIR="$DEPLOY_DIR/backups"
PROJECT_NAME=nexorder

say() { printf '%s\n' "$*"; }
warn() { printf '警告: %s\n' "$*" >&2; }
die() { printf '错误: %s\n' "$*" >&2; exit 1; }

need_docker() {
	command -v docker >/dev/null 2>&1 || die "未找到 docker。请先安装 Docker Desktop（Windows/macOS）或 Docker Engine + Compose v2（Linux）。"
	docker compose version >/dev/null 2>&1 || die "docker compose 不可用：需要 Docker Compose v2（命令是 docker compose，不是 docker-compose）。"
	docker info >/dev/null 2>&1 || die "Docker 已安装但守护进程没有运行，请先启动 Docker Desktop / dockerd。"
}

compose() {
	( cd "$ROOT" && docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" "$@" )
}

compose_quiet() {
	compose "$@" >/dev/null 2>&1
}

show_app_logs() {
	say "app 最近日志："
	compose logs --tail 80 app 2>/dev/null || true
}

env_get() {
	_env_key=$1
	_env_def=${2-}
	if [ ! -f "$ENV_FILE" ]; then printf '%s' "$_env_def"; return 0; fi
	[ -r "$ENV_FILE" ] || die "无法读取 $ENV_FILE（权限不足）。"
	_env_val=$(tr -d '\r' < "$ENV_FILE" | sed -n "s/^[[:space:]]*$_env_key=//p" | tail -n 1)
	_env_val=$(printf '%s' "$_env_val" | sed -e 's/^"\(.*\)"$/\1/' -e "s/^'\(.*\)'$/\1/")
	if [ -n "$_env_val" ]; then printf '%s' "$_env_val"; else printf '%s' "$_env_def"; fi
}

file_set() {
	_file_path=$1
	_file_key=$2
	_file_val=$3
	_file_dir=$(dirname "$_file_path")
	[ -d "$_file_dir" ] || mkdir -p "$_file_dir"
	_file_tmp="$_file_path.tmp.$$"
	if [ -f "$_file_path" ]; then
		[ -r "$_file_path" ] || die "无法读取 $_file_path（权限不足）。"
		if ! tr -d '\r' < "$_file_path" > "$_file_tmp.raw"; then
			rm -f "$_file_tmp.raw" "$_file_tmp"
			die "读取 $_file_path 失败，已中止。"
		fi
		if ! sed "/^[[:space:]]*$_file_key=/d" < "$_file_tmp.raw" > "$_file_tmp"; then
			rm -f "$_file_tmp.raw" "$_file_tmp"
			die "整理 $_file_path 失败，已中止。"
		fi
		rm -f "$_file_tmp.raw"
	else
		: > "$_file_tmp"
	fi
	printf '%s=%s\n' "$_file_key" "$_file_val" >> "$_file_tmp"
	chmod 600 "$_file_tmp" 2>/dev/null || true
	mv "$_file_tmp" "$_file_path"
	chmod 600 "$_file_path" 2>/dev/null || true
}

env_set() { file_set "$ENV_FILE" "$1" "$2"; }
installed_set() { file_set "$INSTALLED_FILE" "$1" "$2"; }

load_env() {
	DB_USER=$(env_get POSTGRES_USER nexadmin)
	DB_NAME=$(env_get POSTGRES_DB nexorder)
	DB_PASS=$(env_get POSTGRES_PASSWORD '')
	HTTP_PORT=$(env_get NEXADMIN_HTTP_PORT 8080)
	BIND_IP=$(env_get NEXADMIN_BIND_IP 0.0.0.0)
	SITE_NAME=$(env_get NEXADMIN_SITE_NAME "NexOrder 进销存")
	TZ_NAME=$(env_get NEXADMIN_TZ "Asia/Shanghai")
	ADMIN_USER=$(env_get NEXADMIN_ADMIN_USER admin)
}

gen_hex() {
	_hex_n=${1:-16}
	if command -v openssl >/dev/null 2>&1; then
		openssl rand -hex "$_hex_n"
	elif [ -r /dev/urandom ]; then
		od -An -N"$_hex_n" -tx1 /dev/urandom | tr -d ' \n'
	else
		die "无法生成随机密码（缺少 openssl 与 /dev/urandom）。"
	fi
}

new_admin_password() { printf 'Aa1%s' "$(gen_hex 12)"; }

password_strong() {
	_pw=$1
	[ ${#_pw} -ge 8 ] || return 1
	_pw_classes=0
	if printf '%s' "$_pw" | grep -q '[a-z]'; then _pw_classes=$((_pw_classes + 1)); fi
	if printf '%s' "$_pw" | grep -q '[A-Z]'; then _pw_classes=$((_pw_classes + 1)); fi
	if printf '%s' "$_pw" | grep -q '[0-9]'; then _pw_classes=$((_pw_classes + 1)); fi
	if printf '%s' "$_pw" | grep -q '[^A-Za-z0-9]'; then _pw_classes=$((_pw_classes + 1)); fi
	[ "$_pw_classes" -ge 3 ]
}

admin_user_valid() {
	printf '%s' "$1" | grep -Eq '^[A-Za-z][A-Za-z0-9_]{2,31}$'
}

wait_postgres() {
	_i=0
	while [ "$_i" -lt 60 ]; do
		if compose_quiet exec -T postgres pg_isready -U "$DB_USER" -d "$DB_NAME"; then return 0; fi
		_i=$((_i + 1))
		sleep 2
	done
	die "Postgres 在 120 秒内没有就绪，请查看: docker compose -f \"$COMPOSE_FILE\" --env-file \"$ENV_FILE\" logs postgres"
}

wait_app() {
	_app_id=$(compose ps -q app 2>/dev/null | head -n 1)
	[ -n "$_app_id" ] || die "app 容器不存在，无法检查健康状态。"
	_i=0
	while [ "$_i" -lt 90 ]; do
		_app_status=$(docker inspect -f '{{.State.Health.Status}}' "$_app_id" 2>/dev/null || true)
		case "$_app_status" in
			healthy) return 0 ;;
			unhealthy)
				show_app_logs
				die "app 健康检查失败，容器已进入 unhealthy。"
				;;
		esac
		_i=$((_i + 1))
		sleep 2
	done
	show_app_logs
	die "app 在 180 秒内没有就绪。"
}

marker_exists() {
	compose_quiet run --rm -T --entrypoint sh app -c 'test -f /app/data/.initialized'
}

deploy_volumes_exist() {
	docker volume ls --filter "label=com.docker.compose.project=$PROJECT_NAME" --format '{{.Name}}' 2>/dev/null | grep -q .
}

db_user_count() {
	compose exec -T postgres psql -U "$DB_USER" -d "$DB_NAME" -tAc 'SELECT count(*) FROM sys_user' 2>/dev/null | tr -d '[:space:]'
}

app_db_preflight() {
	compose run --rm -T app migrate --status >/dev/null 2>&1
}

tz_present() {
	compose run --rm -T --entrypoint sh -e "NEX_DEPLOY_TZ=$1" app \
		-c 'test -e "/usr/share/zoneinfo/$NEX_DEPLOY_TZ"' >/dev/null 2>&1
}

json_escape() {
	printf '%s' "$1" | tr -d '[:cntrl:]' | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g'
}

b64_encode() {
	if command -v base64 >/dev/null 2>&1; then
		base64 | tr -d '\r\n'
	else
		openssl base64 -A
	fi
}

# 非交互初始化：载荷走 stdin（base64），密码不出现在命令行参数里。
# 需要先 load_env（DB_USER/DB_NAME/DB_PASS）。
run_init() {
	_init_user=$1
	_init_pass=$2
	_init_site=$(printf '%s' "$3" | tr -d '\r\n')
	_init_tz=$4
	_init_json=$(printf '{"db":{"type":"postgresql","host":"postgres","port":5432,"username":"%s","password":"%s","database":"%s","autoCreate":false},"cache":{"type":"memory"},"admin":{"username":"%s","password":"%s","siteName":"%s","language":"zh-CN","timezone":"%s"}}' \
		"$(json_escape "$DB_USER")" "$(json_escape "$DB_PASS")" "$(json_escape "$DB_NAME")" \
		"$(json_escape "$_init_user")" "$(json_escape "$_init_pass")" "$(json_escape "$_init_site")" "$(json_escape "$_init_tz")")
	_init_b64=$(printf '%s' "$_init_json" | b64_encode)
	[ -n "$_init_b64" ] || die "生成初始化载荷失败（base64 不可用）。"
	printf '%s' "$_init_b64" | compose run --rm -T -i --entrypoint sh app -c '
set -e
[ -f /app/config/default.yaml ] || cp /app/defaults/default.yaml /app/config/default.yaml
trap "rm -f /tmp/init.json" EXIT
tr -d "[:space:]" | base64 -d > /tmp/init.json
/app/nexadmin-server init --config /tmp/init.json
'
}

sha256_of() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | awk '{print $1}'
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1" | awk '{print $1}'
	else
		openssl dgst -sha256 "$1" | sed 's/.* //'
	fi
}

utc_now() { date -u +%Y-%m-%dT%H:%M:%SZ; }
