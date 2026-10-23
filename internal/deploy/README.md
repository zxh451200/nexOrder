# 一键部署 / 一键重新初始化（Docker Compose）

用户区脚本，`nexadmin upgrade` 不会覆盖本目录；框架的 `deploy/` 保持原样。
镜像直接复用框架的 [deploy/Dockerfile](../../deploy/Dockerfile)，本目录只提供部署编排和操作脚本。

## 前置条件

- Windows / macOS：安装 Docker Desktop（自带 Compose v2）。
- Linux：安装 Docker Engine + Compose v2，并确保当前用户能执行 `docker`。
- 首次构建需要联网（拉取 npm / Go 依赖和基础镜像）。
- 默认使用 Postgres 16 与 memory 缓存；不包含 valkey、TLS 反代。
- 中文 PDF/打印需要单独放一份 CJK TTF，见下文「中文 PDF」。
- 构建上下文是仓库根，`internal/deploy/.env` 与 `backups/` 也在上下文内。只在本机 Docker daemon 构建；若使用远程 `DOCKER_HOST`，请先把这两类文件移出仓库再构建。

## 一键部署

Windows：双击 `install.bat`（或执行 `powershell -ExecutionPolicy Bypass -File .\install.ps1`）。

Linux / macOS：

```bash
chmod +x internal/deploy/*.sh
./internal/deploy/install.sh
```

脚本会：生成 `.env`（随机数据库密码）→ 构建镜像 → 起 Postgres → 非交互初始化（建表/种子/管理员）→ 起服务 → 等健康检查 → 打印管理员初始密码。

- 初始密码**只显示这一次**，不会写入磁盘；丢失后只能重新初始化（会清空业务数据）。
- `.env` 保存数据库密码：Linux/macOS 为 600；Windows 未自动收紧 ACL，请自行设置权限。
- **首次启动后不要改** `.env` 里的 `POSTGRES_PASSWORD` / `POSTGRES_USER` / `POSTGRES_DB`：数据卷只认第一次初始化的值。
- 若数据卷还在但 `.env` 丢了，`install` 会拒绝继续（避免用新随机密码连旧库）；请先找回原 `.env`。
- 已初始化过（数据卷里有 `/app/data/.initialized`）时，`install` 仍会构建镜像并启动服务，但跳过初始化，**不会**重新显示密码。
- 常用参数：`--port 8080`、`--site-name "NexOrder 进销存"`、`--admin-user admin`、`--admin-password '...'`、`--dry-run`；PowerShell 对应 `-Port`、`-SiteName`、`-AdminUser`、`-AdminPassword`、`-DryRun`。
- `--admin-password` 会留在 shell 历史/进程参数里；不传则脚本用加密随机数生成。

## 一键重新初始化

Windows：双击 `reinit.bat`。Linux / macOS：

```bash
./internal/deploy/reinit.sh          # 交互输入 REPLACE 确认
./internal/deploy/reinit.sh --yes    # 无人值守（仍会先备份）
```

选项：`--yes`、`--dry-run`、`--admin-password <密码>`；PowerShell 对应 `-Yes`、`-DryRun`、`-AdminPassword`。

流程：校验应用能否用当前 `.env` 连库/时区 → 停服 → `pg_dump` 备份到 `internal/deploy/backups/`（含 `.sha256`）→ 有上传目录时打包备份 → 删除 public schema 中的所有表、上传目录、初始化标记 → 用新管理员密码重新初始化 → 起服务。

- **备份失败/为空会立即中止，未清库**；此时 app 保持停止，修好后可运行 `docker compose ... start` 或重跑。
- 数据库、日志、`config` 卷保留；远程对象存储（S3/OSS）里的文件不会删除。
- `--dry-run` 只打印计划，不备份、不删除。
- 重新初始化会**清空业务数据**，请先确认备份文件已生成。

宿主机二进制部署（非容器）请继续使用框架自带的 `deploy/reinit.sh` / `reinit.bat` / `reinit.command` 与 `nexadmin-server reinit`，两者互不影响。

## 日常运维

```bash
# 日志
docker compose -f internal/deploy/docker-compose.yml --env-file internal/deploy/.env logs -f app

# 停止 / 启动 / 状态
docker compose -f internal/deploy/docker-compose.yml --env-file internal/deploy/.env stop
docker compose -f internal/deploy/docker-compose.yml --env-file internal/deploy/.env start
docker compose -f internal/deploy/docker-compose.yml --env-file internal/deploy/.env ps

# 彻底删除（连数据卷一起，不可恢复；脚本不会自动执行）
docker compose -f internal/deploy/docker-compose.yml --env-file internal/deploy/.env down -v
```

端口默认 `8080`；修改 `.env` 里的 `NEXADMIN_HTTP_PORT` 后执行 `docker compose ... up -d app`。
默认监听 `0.0.0.0`（明文 HTTP）。生产环境建议把 `NEXADMIN_BIND_IP` 改成 `127.0.0.1`，用 Caddy / Nginx 终止 TLS 并反向代理到 8080。

## SSO / 第三方登录

SSO 是框架自带能力，一键部署后不需要改代码，在后台配置即可：

- **NexAdmin 作为 OIDC IdP**：后台「系统 → SSO 应用」（`/system/sso-apps`）新建应用，拿到 client id/secret、配置对方的回调地址；授权页、门户和签名密钥都由系统提供。
- **用第三方账号登录本系统**：后台「系统设置 → 登录/认证」配置 OIDC、企业微信、钉钉、飞书、Google、GitHub；登录页会自动出现快捷登录按钮。
- 生产环境必须是 HTTPS。作为 IdP 时在 `.env` 设置公开地址（compose 已透传）：
  `NEXADMIN_SSO_ISSUER=https://你的域名/api/v1/oauth`
  留空则回退到请求的 scheme+host；反代后建议显式配置。
- `reinit` 会清空数据库里的 SSO 应用和第三方登录配置，需要重新配置；签名密钥在 `app_data` 卷的 `data/sso-keys` 中保留，SQL 备份也包含应用配置。

## 中文 PDF / 打印（可选）

运行镜像没有内置 CJK 字体，所以中文 PDF 导出会报“缺少字体”。准备一份许可允许分发的 TTF（例如 Noto Sans SC）：

1. 把字体放进 `internal/deploy/fonts/`（该目录内容已被 `.gitignore` 排除）。
2. 在 `internal/deploy/.env` 追加一行：`NEXADMIN_PDF_FONT=/app/fonts/你的字体.ttf`。
3. 执行 `docker compose ... up -d --force-recreate app`。

compose 会把该值作为 `biz.print.pdf_font` 的覆盖项传给应用；字体目录只读挂载到 `/app/fonts`。

## 从备份恢复

SQL 备份是 `pg_dump --no-owner --no-privileges` 的纯文本格式，恢复到空库最稳（默认库名/用户是 `nexorder`/`nexadmin`，如改过 `.env` 请替换）：

```bash
# 0) 校验备份
cd internal/deploy/backups && sha256sum -c reinit-YYYYmmdd-HHMMSS-PID.sql.sha256

# 1) 停服并清空
docker compose -f internal/deploy/docker-compose.yml --env-file internal/deploy/.env stop app
docker compose -f internal/deploy/docker-compose.yml --env-file internal/deploy/.env exec -T postgres \
  psql -v ON_ERROR_STOP=1 -U nexadmin -d nexorder -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'

# 2) 导入备份
docker compose -f internal/deploy/docker-compose.yml --env-file internal/deploy/.env exec -T postgres \
  psql -v ON_ERROR_STOP=1 -U nexadmin -d nexorder < internal/deploy/backups/reinit-...sql

# 3) 重建容器（让应用从 setup 模式切回正常模式）
docker compose -f internal/deploy/docker-compose.yml --env-file internal/deploy/.env up -d --force-recreate app
```

Windows 用 `cmd /c "... psql ... < backups\xxx.sql"` 重定向，避免 PowerShell 改写文件编码。
上传目录备份 `reinit-*-uploads.tar.gz` 解压后放回 app 的 `/app/data/uploads`（可用 `docker compose cp`）。

**完整灾难恢复**还需要 `app_data` 卷里的 `secret.key` / `jwt.secret`：`secret.key` 用于解密数据库里的加密配置，丢失后这些值无法恢复。reinit 不会删除该卷；换机器恢复时请连 `app_data` 一起备份/还原。

## 故障排查

- `未找到 docker` / 守护进程未运行：先启动 Docker Desktop；Linux 检查 `systemctl status docker`。
- 端口被占用：改 `.env` 的 `NEXADMIN_HTTP_PORT` 或安装时传 `--port`。
- 初始化失败：看 `docker compose ... logs --tail 100 app`；库里有残留数据或标记/库不一致时运行 `reinit`。
- 已初始化但站点起不来：多为 `.env` 的数据库口令与数据卷不一致；`install` 会在启动前用应用自身配置执行 `migrate --status` 校验，失败会明确提示。
- 管理端「数据库备份」页面：运行镜像没有安装 `pg_dump`，请用本目录 `reinit` 生成的备份，或在 `postgres` 容器里执行 `pg_dump`。
- 中文文案：用户区 `config/locales` 已只读挂载进容器；修改后重启 app 生效。
- Windows 脚本执行策略：`.bat` 已使用 `-ExecutionPolicy Bypass`；直接运行 `.ps1` 时用
  `powershell -NoProfile -ExecutionPolicy Bypass -File .\install.ps1`。
