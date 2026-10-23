# 一键部署共用函数（用户区 internal/deploy，被 install.ps1 / reinit.ps1 点引用）。
# 只依赖 Windows PowerShell 5.1+、Docker Desktop / Compose v2；不修改框架区。

$script:DeployDir = $PSScriptRoot
$script:Root = Split-Path (Split-Path $script:DeployDir -Parent) -Parent
$script:ComposeFile = Join-Path $script:DeployDir 'docker-compose.yml'
$script:EnvFile = Join-Path $script:DeployDir '.env'
$script:InstalledFile = Join-Path $script:DeployDir '.installed'
$script:BackupDir = Join-Path $script:DeployDir 'backups'

# base64 载荷只含 ASCII；固定编码，避免 PowerShell 5.1 用本地代码页写 stdin。
$OutputEncoding = New-Object System.Text.ASCIIEncoding

function Write-Step {
    param([string]$Message)
    Write-Host $Message
}

function Write-Warn {
    param([string]$Message)
    Write-Host "警告: $Message" -ForegroundColor Yellow
}

function Get-ComposeBaseArgs {
    return @('compose', '-f', $script:ComposeFile, '--env-file', $script:EnvFile)
}

function Invoke-Compose {
    param([string[]]$ComposeArgs)
    Push-Location $script:Root
    try {
        $base = Get-ComposeBaseArgs
        & docker @($base + $ComposeArgs)
        if ($LASTEXITCODE -ne 0) {
            throw ("docker compose " + ($ComposeArgs -join ' ') + " 失败（退出码 $($LASTEXITCODE)）。")
        }
    } finally {
        Pop-Location
    }
}

function Test-ComposeQuiet {
    param([string[]]$ComposeArgs)
    Push-Location $script:Root
    try {
        $base = Get-ComposeBaseArgs
        & docker @($base + $ComposeArgs) *> $null
        return ($LASTEXITCODE -eq 0)
    } finally {
        Pop-Location
    }
}

function Invoke-ComposeExit {
    param([string[]]$ComposeArgs)
    Push-Location $script:Root
    try {
        $base = Get-ComposeBaseArgs
        & docker @($base + $ComposeArgs) *> $null
        return $LASTEXITCODE
    } finally {
        Pop-Location
    }
}

function Show-AppLogs {
    Push-Location $script:Root
    try {
        $base = Get-ComposeBaseArgs
        & docker @($base + @('logs', '--tail', '80', 'app')) 2>$null
    } catch {
    } finally {
        Pop-Location
    }
}

function Assert-DockerReady {
    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) {
        throw '未找到 docker。请先安装 Docker Desktop（Windows/macOS）或 Docker Engine + Compose v2（Linux）。'
    }
    & docker compose version *> $null
    if ($LASTEXITCODE -ne 0) {
        throw 'docker compose 不可用：需要 Docker Compose v2（命令是 docker compose，不是 docker-compose）。'
    }
    & docker info *> $null
    if ($LASTEXITCODE -ne 0) {
        throw 'Docker 已安装但守护进程没有运行，请先启动 Docker Desktop / dockerd。'
    }
}

function Test-DockerReady {
    if (-not (Get-Command docker -ErrorAction SilentlyContinue)) { return $false }
    & docker compose version *> $null
    if ($LASTEXITCODE -ne 0) { return $false }
    & docker info *> $null
    return ($LASTEXITCODE -eq 0)
}

function Test-DeployVolumesExist {
    Push-Location $script:Root
    try {
        $out = & docker volume ls --filter 'label=com.docker.compose.project=nexorder' --format '{{.Name}}'
        if ($LASTEXITCODE -ne 0) { return $false }
        return [bool](($out | Where-Object { $_ }) | Select-Object -First 1)
    } finally {
        Pop-Location
    }
}

function Get-SysUserCount {
    Push-Location $script:Root
    try {
        $base = Get-ComposeBaseArgs
        $out = & docker @($base + @('exec', '-T', 'postgres', 'psql', '-U', $script:DbUser, '-d', $script:DbName, '-tAc', 'SELECT count(*) FROM sys_user'))
        if ($LASTEXITCODE -ne 0) { return -1 }
        return [int](($out -join '').Trim())
    } finally {
        Pop-Location
    }
}

function Test-AppDbPreflight {
    return (Test-ComposeQuiet @('run', '--rm', '-T', 'app', 'migrate', '--status'))
}

function Test-TimezonePresent {
    param([string]$Timezone)
    return (Test-ComposeQuiet @('run', '--rm', '-T', '--entrypoint', 'sh', '-e', "NEX_DEPLOY_TZ=$Timezone", 'app', '-c', 'test -e "/usr/share/zoneinfo/$NEX_DEPLOY_TZ"'))
}

function Get-EnvValue {
    param([string]$Key, [string]$Default = '')
    if (-not (Test-Path $script:EnvFile)) { return $Default }
    $pattern = '^\s*' + [regex]::Escape($Key) + '=(.*)$'
    $result = $Default
    foreach ($line in [IO.File]::ReadAllLines($script:EnvFile)) {
        if ($line -match $pattern) {
            $v = $Matches[1]
            if ($v.Length -ge 2 -and (($v.StartsWith('"') -and $v.EndsWith('"')) -or ($v.StartsWith("'") -and $v.EndsWith("'")))) {
                $v = $v.Substring(1, $v.Length - 2)
            }
            $result = $v
        }
    }
    return $result
}

function Set-KeyValueFile {
    param([string]$Path, [string]$Key, [string]$Value)
    $dir = Split-Path $Path -Parent
    if (-not (Test-Path $dir)) { New-Item -ItemType Directory -Path $dir -Force | Out-Null }
    $lines = @()
    if (Test-Path $Path) { $lines = [IO.File]::ReadAllLines($Path) }
    $pattern = '^\s*' + [regex]::Escape($Key) + '='
    $out = New-Object System.Collections.Generic.List[string]
    foreach ($line in $lines) {
        if ($line -notmatch $pattern) { $out.Add($line) }
    }
    $out.Add("$Key=$Value")
    $text = ($out -join "`n") + "`n"
    $utf8 = New-Object System.Text.UTF8Encoding($false)
    $tmp = "$Path.tmp.$PID"
    try {
        [IO.File]::WriteAllText($tmp, $text, $utf8)
        Move-Item -Force -Path $tmp -Destination $Path
    } finally {
        if (Test-Path $tmp) { Remove-Item $tmp -Force -ErrorAction SilentlyContinue }
    }
}

function Set-EnvValue {
    param([string]$Key, [string]$Value)
    Set-KeyValueFile -Path $script:EnvFile -Key $Key -Value $Value
}

function Set-InstalledValue {
    param([string]$Key, [string]$Value)
    Set-KeyValueFile -Path $script:InstalledFile -Key $Key -Value $Value
}

function New-SecretHex {
    param([int]$Bytes = 16)
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    try {
        $buf = New-Object byte[] $Bytes
        $rng.GetBytes($buf)
        return (($buf | ForEach-Object { $_.ToString('x2') }) -join '')
    } finally {
        $rng.Dispose()
    }
}

function New-AdminPassword {
    return ('Aa1' + (New-SecretHex 12))
}

function Test-StrongPassword {
    param([string]$Password)
    if ([string]::IsNullOrEmpty($Password) -or $Password.Length -lt 8) { return $false }
    $classes = 0
    if ($Password -cmatch '[a-z]') { $classes++ }
    if ($Password -cmatch '[A-Z]') { $classes++ }
    if ($Password -match '[0-9]') { $classes++ }
    if ($Password -match '[^A-Za-z0-9]') { $classes++ }
    return ($classes -ge 3)
}

function Test-AdminUser {
    param([string]$Name)
    return ($Name -match '^[A-Za-z][A-Za-z0-9_]{2,31}$')
}

function Wait-Postgres {
    param([int]$TimeoutSeconds = 120)
    $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
    while ((Get-Date) -lt $deadline) {
        if (Test-ComposeQuiet @('exec', '-T', 'postgres', 'pg_isready', '-U', $script:DbUser, '-d', $script:DbName)) { return }
        Start-Sleep -Seconds 2
    }
    throw 'Postgres 在 120 秒内没有就绪，请查看 docker compose logs postgres。'
}

function Get-AppContainerId {
    Push-Location $script:Root
    try {
        $base = Get-ComposeBaseArgs
        $ids = & docker @($base + @('ps', '-q', 'app'))
        if ($LASTEXITCODE -ne 0) { throw '读取 app 容器失败。' }
        $id = ($ids | Select-Object -First 1)
        if ($id) { return ([string]$id).Trim() }
        return ''
    } finally {
        Pop-Location
    }
}

function Wait-AppHealthy {
    param([int]$TimeoutSeconds = 180)
    $id = Get-AppContainerId
    if (-not $id) { throw 'app 容器不存在，无法检查健康状态。' }
    $deadline = (Get-Date).AddSeconds($TimeoutSeconds)
    while ((Get-Date) -lt $deadline) {
        $status = (& docker inspect -f '{{.State.Health.Status}}' $id 2>$null)
        if ($LASTEXITCODE -eq 0 -and $status) {
            $status = ([string]$status).Trim()
            if ($status -eq 'healthy') { return }
            if ($status -eq 'unhealthy') {
                Show-AppLogs
                throw 'app 健康检查失败，容器已进入 unhealthy。'
            }
        }
        Start-Sleep -Seconds 2
    }
    Show-AppLogs
    throw 'app 在 180 秒内没有就绪。'
}

function Test-InitializedMarker {
    return (Test-ComposeQuiet @('run', '--rm', '-T', '--entrypoint', 'sh', 'app', '-c', 'test -f /app/data/.initialized'))
}

function Invoke-Init {
    param([string]$AdminUser, [string]$AdminPassword, [string]$SiteName, [string]$Timezone)
    $payload = [ordered]@{
        db = [ordered]@{
            type = 'postgresql'
            host = 'postgres'
            port = 5432
            username = $script:DbUser
            password = $script:DbPass
            database = $script:DbName
            autoCreate = $false
        }
        cache = [ordered]@{ type = 'memory' }
        admin = [ordered]@{
            username = $AdminUser
            password = $AdminPassword
            siteName = $SiteName
            language = 'zh-CN'
            timezone = $Timezone
        }
    }
    $json = $payload | ConvertTo-Json -Depth 6 -Compress
    $utf8 = New-Object System.Text.UTF8Encoding($false)
    $b64 = [Convert]::ToBase64String($utf8.GetBytes($json))
    $inner = 'set -e; [ -f /app/config/default.yaml ] || cp /app/defaults/default.yaml /app/config/default.yaml; trap "rm -f /tmp/init.json" EXIT; tr -d "[:space:]" | base64 -d > /tmp/init.json; /app/nexadmin-server init --config /tmp/init.json'
    Push-Location $script:Root
    try {
        $base = Get-ComposeBaseArgs
        $b64 | & docker @($base + @('run', '--rm', '-T', '-i', '--entrypoint', 'sh', 'app', '-c', $inner))
        if ($LASTEXITCODE -ne 0) {
            throw "初始化失败（退出码 $($LASTEXITCODE)）。"
        }
    } finally {
        Pop-Location
    }
}

function Get-RelativeToRoot {
    param([string]$Path)
    $root = $script:Root.TrimEnd([char[]]@('\', '/'))
    $full = [IO.Path]::GetFullPath($Path)
    if ($full.StartsWith($root, [StringComparison]::OrdinalIgnoreCase)) {
        return $full.Substring($root.Length).TrimStart([char[]]@('\', '/'))
    }
    return $full
}

function Quote-StartArgument {
    param([string]$Value)
    if ($Value -match '\s') { return ('"' + $Value + '"') }
    return $Value
}

# 字节安全地把 docker 的 stdout 写到文件（PowerShell 的 > / | 会把二进制或 UTF-8 写坏）。
# 用 ProcessStartInfo 直接重定向流，避免 Start-Process -PassThru 在进程秒退时取不到 ExitCode。
function Invoke-DockerToFile {
    param([string[]]$DockerArgs, [string]$OutFile)
    $fs = $null
    $p = $null
    Remove-Item $OutFile -Force -ErrorAction SilentlyContinue
    try {
        $quoted = @($DockerArgs | ForEach-Object { Quote-StartArgument $_ })
        $psi = New-Object System.Diagnostics.ProcessStartInfo
        $psi.FileName = 'docker'
        $psi.Arguments = ($quoted -join ' ')
        $psi.WorkingDirectory = $script:Root
        $psi.UseShellExecute = $false
        $psi.RedirectStandardOutput = $true
        $psi.RedirectStandardError = $true
        $psi.CreateNoWindow = $true
        $p = New-Object System.Diagnostics.Process
        $p.StartInfo = $psi
        if (-not $p.Start()) { throw '无法启动 docker 进程。' }
        $errTask = $p.StandardError.ReadToEndAsync()
        $fs = [IO.File]::Create($OutFile)
        $p.StandardOutput.BaseStream.CopyTo($fs)
        $fs.Dispose()
        $fs = $null
        $p.WaitForExit()
        $err = $errTask.Result
        if ($p.ExitCode -ne 0) {
            throw ("docker " + ($DockerArgs -join ' ') + " 失败（退出码 $($p.ExitCode)）: $err")
        }
    } catch {
        Remove-Item $OutFile -Force -ErrorAction SilentlyContinue
        throw
    } finally {
        if ($fs) { $fs.Dispose() }
        if ($p) { $p.Dispose() }
    }
}

function Get-PublicTableCount {
    Push-Location $script:Root
    try {
        $base = Get-ComposeBaseArgs
        $out = & docker @($base + @('exec', '-T', 'postgres', 'psql', '-U', $script:DbUser, '-d', $script:DbName, '-tAc', "SELECT count(*) FROM information_schema.tables WHERE table_schema='public'"))
        if ($LASTEXITCODE -ne 0) { throw '无法读取数据库表数量，已中止（未改动任何数据）。' }
        return [int](($out -join '').Trim())
    } finally {
        Pop-Location
    }
}

function Get-Sha256 {
    param([string]$Path)
    return (Get-FileHash -Path $Path -Algorithm SHA256).Hash.ToLowerInvariant()
}

function Get-Stamp {
    return (Get-Date -Format 'yyyyMMdd-HHmmss')
}

function Get-UtcNow {
    return (Get-Date).ToUniversalTime().ToString('yyyy-MM-ddTHH:mm:ssZ')
}
