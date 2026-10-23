[CmdletBinding()]
param(
    [switch]$DryRun,
    [string]$AdminPassword = '',
    [int]$Port = 0,
    [string]$SiteName = '',
    [string]$AdminUser = '',
    [switch]$Help
)

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'lib.ps1')

function Show-Usage {
    Write-Host @'
用法: install.ps1 [选项]
  -DryRun                    只打印计划，不写文件、不创建容器
  -AdminPassword <密码>      指定管理员密码（默认随机生成，至少 8 位且含 3 类字符）
  -Port <端口>               宿主机端口，默认 8080（写入 .env）
  -SiteName <名称>           站点名称，默认 “NexOrder 进销存”
  -AdminUser <账号>          管理员账号，默认 admin
  -Help                      显示本帮助
'@
}

if ($Help) { Show-Usage; exit 0 }

try {
    $script:DbUser = Get-EnvValue 'POSTGRES_USER' 'nexadmin'
    $script:DbName = Get-EnvValue 'POSTGRES_DB' 'nexorder'
    $script:DbPass = Get-EnvValue 'POSTGRES_PASSWORD' ''
    $script:HttpPort = [int](Get-EnvValue 'NEXADMIN_HTTP_PORT' '8080')
    $script:BindIp = Get-EnvValue 'NEXADMIN_BIND_IP' '0.0.0.0'
    $script:SiteName = Get-EnvValue 'NEXADMIN_SITE_NAME' 'NexOrder 进销存'
    $script:TzName = Get-EnvValue 'NEXADMIN_TZ' 'Asia/Shanghai'
    $script:AdminUser = Get-EnvValue 'NEXADMIN_ADMIN_USER' 'admin'
    $origDbPass = $script:DbPass

    if ($Port -gt 0) { $script:HttpPort = $Port }
    if ($SiteName) { $script:SiteName = $SiteName }
    if ($AdminUser) { $script:AdminUser = $AdminUser }
    $script:SiteName = $script:SiteName -replace '[\r\n]', ''
    if (-not $script:DbPass) { $script:DbPass = New-SecretHex 16 }
    if (-not $AdminPassword) { $AdminPassword = New-AdminPassword }

    if ($script:HttpPort -lt 1 -or $script:HttpPort -gt 65535) { throw "端口必须是 1-65535 的数字: $($script:HttpPort)" }
    if ($script:DbUser -notmatch '^[A-Za-z0-9_]+$') { throw 'POSTGRES_USER 只能包含字母、数字、下划线。' }
    if ($script:DbName -notmatch '^[A-Za-z0-9_]+$') { throw 'POSTGRES_DB 只能包含字母、数字、下划线。' }
    if (-not (Test-AdminUser $script:AdminUser)) { throw "管理员账号需以字母开头，3-32 位字母/数字/下划线: $($script:AdminUser)" }
    if (-not $script:SiteName.Trim()) { throw '站点名称不能为空。' }
    if (-not $script:TzName.Trim()) { throw '时区不能为空（例如 Asia/Shanghai）。' }
    if (-not (Test-StrongPassword $AdminPassword)) { throw '管理员密码至少 8 位，且包含大写、小写、数字、符号中的至少 3 类。' }

    if ($DryRun) {
        Write-Step '========== [dry-run] 一键部署计划 =========='
        Write-Step "编排文件: $($script:ComposeFile)"
        Write-Step "环境文件: $($script:EnvFile)（不存在则生成；数据库密码自动生成）"
        Write-Step "站点:     $($script:SiteName)"
        Write-Step "时区:     $($script:TzName)"
        Write-Step "地址:     http://<本机>:$($script:HttpPort)"
        Write-Step "管理员:   $($script:AdminUser) / ********（执行时生成或使用 -AdminPassword）"
        Write-Step ''
        Write-Step '将依次执行:'
        Write-Step '  1. docker compose ... build'
        Write-Step '  2. docker compose ... up -d postgres && pg_isready'
        Write-Step "  3. docker compose ... run --rm -T --entrypoint sh app -c 'test -f /app/data/.initialized'"
        Write-Step '  4. 未初始化时: up -d app -> 非交互 init（配置/迁移/种子/管理员）-> force-recreate app'
        Write-Step '  5. 等待 /healthz 并通过容器健康检查'
        Write-Step ''
        Write-Step 'dry-run 不写 .env/.installed，也不创建容器。'
        if (-not (Test-DockerReady)) { Write-Warn '当前 Docker 不可用，正式执行会报错。' }
        exit 0
    }

    Assert-DockerReady

    if (-not $origDbPass -and (Test-DeployVolumesExist)) {
        throw "检测到已有部署数据卷，但 $($script:EnvFile) 不存在或没有 POSTGRES_PASSWORD：数据库口令无法重建。请先恢复原 .env；确认要丢弃全部数据时再手动执行 docker compose ... down -v。"
    }

    Write-Step "写入部署参数到 $($script:EnvFile) ..."
    Set-EnvValue 'POSTGRES_USER' $script:DbUser
    Set-EnvValue 'POSTGRES_DB' $script:DbName
    Set-EnvValue 'POSTGRES_PASSWORD' $script:DbPass
    Set-EnvValue 'NEXADMIN_HTTP_PORT' ([string]$script:HttpPort)
    Set-EnvValue 'NEXADMIN_BIND_IP' $script:BindIp
    Set-EnvValue 'NEXADMIN_SITE_NAME' $script:SiteName
    Set-EnvValue 'NEXADMIN_TZ' $script:TzName
    Set-EnvValue 'NEXADMIN_ADMIN_USER' $script:AdminUser
    Set-EnvValue 'NEXADMIN_SSO_ISSUER' (Get-EnvValue 'NEXADMIN_SSO_ISSUER' '')

    Write-Step '构建镜像（首次会拉取依赖，可能较慢）...'
    Invoke-Compose @('build')

    Write-Step '启动 Postgres ...'
    Invoke-Compose @('up', '-d', 'postgres')
    Wait-Postgres

    $markerCode = Invoke-ComposeExit @('run', '--rm', '-T', '--entrypoint', 'sh', 'app', '-c', 'test -f /app/data/.initialized')
    if ($markerCode -eq 0) {
        $userCount = Get-SysUserCount
        if ($userCount -lt 0) { throw '检测到初始化标记，但无法读取用户表（sys_user）；为避免误初始化已中止。' }
        if ($userCount -eq 0) { throw '检测到初始化标记，但数据库里没有用户（状态不一致）。请运行 reinit.ps1 重新初始化。' }
        if (-not (Test-AppDbPreflight)) { throw '检测到已初始化，但应用无法用当前 .env 连接数据库（口令/库名可能不一致）。请恢复正确的 .env 后重试。' }
        Write-Step '检测到已初始化（/app/data/.initialized），跳过初始化，仅启动服务。'
        Write-Step '（如需重新初始化，请运行 reinit.ps1 / reinit.bat。）'
        Invoke-Compose @('up', '-d', 'app')
        Wait-AppHealthy
        Write-Step "服务地址: http://127.0.0.1:$($script:HttpPort)"
        exit 0
    }
    if ($markerCode -ne 1) { throw "检查初始化标记失败（退出码 $markerCode），已中止。" }

    Write-Step '启动 app（初始化向导模式）...'
    Invoke-Compose @('up', '-d', 'app')
    Wait-AppHealthy

    Write-Step '写入配置、执行迁移、创建管理员 ...'
    try {
        Invoke-Init -AdminUser $script:AdminUser -AdminPassword $AdminPassword -SiteName $script:SiteName -Timezone $script:TzName
    } catch {
        Show-AppLogs
        throw ($_.Exception.Message + ' 修复后重跑 install.ps1；如库中已有残留数据，可运行 reinit.ps1 从头初始化。')
    }
    Write-Step "初始化成功。管理员: $($script:AdminUser)"
    Write-Step "初始密码: $AdminPassword（只显示这一次，请立即保存）"

    Write-Step '切换到正常模式 ...'
    Invoke-Compose @('up', '-d', '--force-recreate', 'app')
    Wait-AppHealthy

    Set-InstalledValue 'installed_at' (Get-UtcNow)
    Set-InstalledValue 'port' ([string]$script:HttpPort)
    Set-InstalledValue 'site_name' $script:SiteName
    Set-InstalledValue 'database' $script:DbName
    Set-InstalledValue 'admin_user' $script:AdminUser

    if ($script:BindIp -eq '0.0.0.0') {
        Write-Warn "管理端监听 0.0.0.0:$($script:HttpPort)（HTTP 明文）。公网部署请用防火墙限制来源，并用 Caddy/Nginx 终止 TLS。"
    }

    Write-Host @"

================ 一键部署完成 ================
访问地址: http://127.0.0.1:$($script:HttpPort)
管理员:   $($script:AdminUser)
初始密码: $AdminPassword

请立即登录并保存密码（只显示这一次，不会写入磁盘）。
数据库密码保存在: $($script:EnvFile)，请一并备份。
日志: docker compose -f "$($script:ComposeFile)" --env-file "$($script:EnvFile)" logs -f app
重置: $($script:DeployDir)\reinit.bat
==============================================
"@
    exit 0
} catch {
    Write-Host ''
    Write-Host ("错误: " + $_.Exception.Message) -ForegroundColor Red
    exit 1
}
