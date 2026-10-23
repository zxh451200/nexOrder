[CmdletBinding()]
param(
    [switch]$Yes,
    [switch]$DryRun,
    [string]$AdminPassword = '',
    [switch]$Help
)

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'lib.ps1')

function Show-Usage {
    Write-Host @'
用法: reinit.ps1 [选项]
  -Yes                    跳过 REPLACE 确认（仍会先备份）
  -DryRun                 只打印计划，不备份、不删除
  -AdminPassword <密码>   重新初始化时指定的管理员密码（默认随机生成）
  -Help                   显示本帮助

会清空数据库、上传目录和初始化标记（先备份），然后重建表/种子/管理员。
'@
}

if ($Help) { Show-Usage; exit 0 }

try {
    if (-not (Test-Path $script:EnvFile)) {
        if ($DryRun) {
            Write-Warn "未找到 $($script:EnvFile)（dry-run 使用默认值展示计划）。"
        } else {
            throw "缺少 $($script:EnvFile)：数据库口令是首次部署时生成的，请先运行 install.ps1 / install.bat。"
        }
    }

    $script:DbUser = Get-EnvValue 'POSTGRES_USER' 'nexadmin'
    $script:DbName = Get-EnvValue 'POSTGRES_DB' 'nexorder'
    $script:DbPass = Get-EnvValue 'POSTGRES_PASSWORD' ''
    $script:HttpPort = [int](Get-EnvValue 'NEXADMIN_HTTP_PORT' '8080')
    $script:BindIp = Get-EnvValue 'NEXADMIN_BIND_IP' '0.0.0.0'
    $script:SiteName = Get-EnvValue 'NEXADMIN_SITE_NAME' 'NexOrder 进销存'
    $script:TzName = Get-EnvValue 'NEXADMIN_TZ' 'Asia/Shanghai'
    $script:AdminUser = Get-EnvValue 'NEXADMIN_ADMIN_USER' 'admin'

    if (-not $DryRun -and -not $script:DbPass) {
        throw 'POSTGRES_PASSWORD 为空，无法连接数据库。请先运行 install.ps1 / install.bat。'
    }
    if ($script:DbUser -notmatch '^[A-Za-z0-9_]+$') { throw 'POSTGRES_USER 只能包含字母、数字、下划线。' }
    if ($script:DbName -notmatch '^[A-Za-z0-9_]+$') { throw 'POSTGRES_DB 只能包含字母、数字、下划线。' }
    if (-not (Test-AdminUser $script:AdminUser)) { throw "管理员账号需以字母开头，3-32 位字母/数字/下划线: $($script:AdminUser)" }
    $script:SiteName = $script:SiteName -replace '[\r\n]', ''
    if (-not $script:SiteName.Trim()) { throw '站点名称不能为空。' }
    if (-not $script:TzName.Trim()) { throw '时区不能为空（例如 Asia/Shanghai）。' }

    if (-not $AdminPassword) { $AdminPassword = New-AdminPassword }
    if (-not (Test-StrongPassword $AdminPassword)) { throw '管理员密码至少 8 位，且包含大写、小写、数字、符号中的至少 3 类。' }

    $stamp = (Get-Stamp) + '-' + $PID
    $sqlFile = Join-Path $script:BackupDir "reinit-$stamp.sql"
    $uploadsFile = Join-Path $script:BackupDir "reinit-$stamp-uploads.tar.gz"

    Write-Step '========== 一键重新初始化 =========='
    Write-Step "数据库:     postgres 容器 / $($script:DbName)"
    Write-Step '将执行:'
    Write-Step '  1. 校验应用数据库连接与时区，然后停止 app'
    Write-Step "  2. 备份数据库 -> $sqlFile（失败即中止）"
    Write-Step "  3. 有上传目录时备份 -> $uploadsFile"
    Write-Step '  4. 删除 public schema 中的所有表、上传目录、初始化标记'
    Write-Step '  5. 用新管理员密码重新初始化（迁移/种子/管理员全部重建）'
    Write-Step '  6. 启动 app 并等待健康检查'
    Write-Step ''
    Write-Step '保留: config 卷、日志、备份文件。'
    Write-Step '提醒: 远程对象存储（S3/OSS）里的文件不会被删除，需要手工清理。'
    Write-Step ''

    if ($DryRun) {
        Write-Step '（dry-run：以上只是计划，未执行任何操作。）'
        exit 0
    }

    Assert-DockerReady
    Invoke-Compose @('up', '-d', 'postgres')
    Wait-Postgres

    Write-Step '校验应用数据库连接 ...'
    if (-not (Test-AppDbPreflight)) {
        throw '应用无法用当前 .env 连接数据库（口令/库名可能不一致），已中止（未改动任何数据）。'
    }
    if (-not (Test-TimezonePresent $script:TzName)) {
        throw "时区无效或容器缺少 tzdata: $($script:TzName)，已中止（未改动任何数据）。"
    }

    $tables = Get-PublicTableCount
    Write-Step "当前数据库共 $tables 张表。"

    if (-not $Yes) {
        $answer = Read-Host '输入 REPLACE 确认执行'
        if ($answer -ne 'REPLACE') {
            Write-Step '已取消，未做任何改动。'
            exit 0
        }
    }

    Invoke-ComposeExit @('stop', 'app') | Out-Null
    $stillRunning = Get-AppContainerId
    if ($stillRunning) {
        throw '无法停止 app（容器仍在运行），已中止（未改动任何数据）。'
    }
    New-Item -ItemType Directory -Force -Path $script:BackupDir | Out-Null

    Write-Step "备份数据库到 $sqlFile ..."
    $relCompose = Get-RelativeToRoot $script:ComposeFile
    $relEnv = Get-RelativeToRoot $script:EnvFile
    Invoke-DockerToFile -DockerArgs @('compose', '-f', $relCompose, '--env-file', $relEnv, 'exec', '-T', 'postgres', 'pg_dump', '--no-owner', '--no-privileges', '-U', $script:DbUser, '-d', $script:DbName) -OutFile $sqlFile
    if (-not (Test-Path $sqlFile) -or (Get-Item $sqlFile).Length -le 0) {
        Remove-Item $sqlFile -Force -ErrorAction SilentlyContinue
        throw '数据库备份为空，已中止（未改动任何数据；app 已停止，可运行 docker compose ... start 恢复）。'
    }
    $hash = Get-Sha256 $sqlFile
    $utf8 = New-Object System.Text.UTF8Encoding($false)
    [IO.File]::WriteAllText("$sqlFile.sha256", "$hash  " + (Split-Path $sqlFile -Leaf) + "`n", $utf8)

    Push-Location $script:Root
    try {
        $base = Get-ComposeBaseArgs
        $out = & docker @($base + @('run', '--rm', '-T', '--entrypoint', 'sh', 'app', '-c', 'if [ -d /app/data/uploads ]; then echo yes; else echo no; fi'))
        if ($LASTEXITCODE -ne 0) { throw '检查上传目录失败，已中止（未改动任何数据；app 已停止）。' }
        $uploadsState = (($out -join '').Trim())
    } finally {
        Pop-Location
    }

    if ($uploadsState -eq 'yes') {
        Write-Step "备份上传目录到 $uploadsFile ..."
        Invoke-DockerToFile -DockerArgs @('compose', '-f', $relCompose, '--env-file', $relEnv, 'run', '--rm', '-T', '--entrypoint', 'sh', 'app', '-c', 'tar -cz -C /app/data uploads') -OutFile $uploadsFile
        if (-not (Test-Path $uploadsFile) -or (Get-Item $uploadsFile).Length -le 0) {
            Remove-Item $uploadsFile -Force -ErrorAction SilentlyContinue
            throw '上传目录备份为空，已中止（未改动任何数据；app 已停止）。'
        }
    } elseif ($uploadsState -eq 'no') {
        Write-Step '没有上传目录，跳过上传备份。'
    } else {
        throw "上传目录检查返回异常（$uploadsState），已中止（未改动任何数据；app 已停止）。"
    }

    Write-Step '清空数据库 ...'
    Invoke-Compose @('exec', '-T', 'postgres', 'psql', '-v', 'ON_ERROR_STOP=1', '-U', $script:DbUser, '-d', $script:DbName, '-c', 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;')
    Write-Step '删除上传目录与初始化标记 ...'
    if (-not (Test-ComposeQuiet @('run', '--rm', '-T', '--entrypoint', 'sh', 'app', '-c', 'rm -rf /app/data/uploads /app/data/.initialized'))) {
        Write-Warn '删除上传目录/初始化标记失败；继续重新初始化（init 会重建标记），请稍后手工清理 /app/data/uploads。'
    }

    Write-Step '重新初始化（迁移/种子/管理员）...'
    try {
        Invoke-Init -AdminUser $script:AdminUser -AdminPassword $AdminPassword -SiteName $script:SiteName -Timezone $script:TzName
    } catch {
        Show-AppLogs
        throw ($_.Exception.Message + " 数据库备份保存在 $sqlFile。应用已停止，修正后可重跑 reinit.ps1。")
    }
    Write-Step "管理员: $($script:AdminUser)"
    Write-Step "新密码: $AdminPassword（只显示这一次，请立即保存）"

    Invoke-Compose @('up', '-d', '--force-recreate', 'app')
    Wait-AppHealthy
    Set-InstalledValue 'reset_at' (Get-UtcNow)

    if ($script:BindIp -eq '0.0.0.0') {
        Write-Warn "管理端监听 0.0.0.0:$($script:HttpPort)（HTTP 明文）。公网部署请用防火墙限制来源，并用 Caddy/Nginx 终止 TLS。"
    }

    Write-Host @"

================ 重新初始化完成 ================
访问地址: http://127.0.0.1:$($script:HttpPort)
管理员:   $($script:AdminUser)
新密码:   $AdminPassword

数据库备份: $sqlFile
校验文件:   $sqlFile.sha256
（旧管理员密码已失效。）
================================================
"@
    exit 0
} catch {
    Write-Host ''
    Write-Host ("错误: " + $_.Exception.Message) -ForegroundColor Red
    exit 1
}
