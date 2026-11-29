param(
    [Parameter(Mandatory = $true)][string]$AppDir,
    [string]$Version = '0.0.0'
)

$ErrorActionPreference = 'Stop'
$AppDir = (Resolve-Path $AppDir).Path
$BinDir = Join-Path $AppDir 'bin'
$EtcDir = Join-Path $AppDir 'etc'
$DataDir = Join-Path $AppDir 'data'
$LogDir = Join-Path $AppDir 'logs'
$MysqlDir = Join-Path $AppDir 'mysql'
$MysqlData = Join-Path $DataDir 'mysql'
$MysqlIni = Join-Path $EtcDir 'my.ini'
$ConfigPath = Join-Path $EtcDir 'config.yaml'
$Nssm = Join-Path $AppDir 'tools\nssm.exe'
$Mysqld = Join-Path $MysqlDir 'bin\mysqld.exe'
$Mysql = Join-Path $MysqlDir 'bin\mysql.exe'
$MysqlAdmin = Join-Path $MysqlDir 'bin\mysqladmin.exe'
$ServerExe = Join-Path $BinDir 'stockforge-server.exe'
$InstallLog = Join-Path $LogDir 'install.log'
# MySQL's option parser must not see a UTF-8 BOM before [mysqld].
$Utf8NoBom = New-Object System.Text.UTF8Encoding($false)

function Write-Step([string]$Message) {
    Write-Host "[stockforge] $Message"
    try {
        Add-Content -Path $InstallLog -Value ("[{0}] {1}" -f (Get-Date -Format s), $Message) -ErrorAction SilentlyContinue
    } catch { }
}

trap {
    try {
        Add-Content -Path $InstallLog -Value ("[{0}] ERROR: {1}" -f (Get-Date -Format s), $_.Exception.Message) -ErrorAction SilentlyContinue
    } catch { }
    throw
}


# Windows PowerShell 5.1 turns native stderr into a terminating error when
# $ErrorActionPreference is Stop, even with 2>$null. Run native tools with a
# local Continue preference so mysqladmin's password warning cannot abort the
# installer; check exit codes explicitly instead.
function Invoke-Native {
    param(
        [Parameter(Mandatory = $true)][string]$FilePath,
        [string[]]$Arguments = @(),
        [switch]$AllowFailure
    )
    $previous = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        & $FilePath @Arguments 2>&1 | ForEach-Object { Write-Verbose ([string]$_) }
        $code = $LASTEXITCODE
    } finally {
        $ErrorActionPreference = $previous
    }
    if (-not $AllowFailure -and $code -ne 0) {
        throw "$FilePath failed with exit code $code"
    }
    return $code
}

function Test-PortInUse([int]$Port) {
    try {
        return [System.Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners() |
            Where-Object { $_.Port -eq $Port } | Select-Object -First 1
    } catch {
        return $null
    }
}

function New-Secret([int]$Length) {
    $chars = 'abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'
    $bytes = New-Object byte[] $Length
    [System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
    -join ($bytes | ForEach-Object { $chars[$_ % $chars.Length] })
}

function Remove-ServiceIfExists([string]$Name) {
    $service = Get-Service -Name $Name -ErrorAction SilentlyContinue
    if ($null -ne $service) {
        Write-Step "停止并移除旧服务 $Name"
        Invoke-Native -FilePath $Nssm -Arguments @('stop', $Name) -AllowFailure | Out-Null
        Start-Sleep -Seconds 2
        Invoke-Native -FilePath $Nssm -Arguments @('remove', $Name, 'confirm') -AllowFailure | Out-Null
        Start-Sleep -Seconds 1
    }
}

function Install-NssmService {
    param(
        [string]$Name,
        [string]$Executable,
        [string[]]$Arguments,
        [string]$WorkingDirectory
    )
    Remove-ServiceIfExists $Name
    Invoke-Native -FilePath $Nssm -Arguments (@('install', $Name, $Executable) + $Arguments) | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'AppDirectory', $WorkingDirectory) | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'Start', 'SERVICE_AUTO_START') | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'AppExit', 'Default', 'Restart') | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'AppRestartDelay', '3000') | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'AppStdout', (Join-Path $LogDir "$Name.out.log")) | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'AppStderr', (Join-Path $LogDir "$Name.err.log")) | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'AppRotateFiles', '1') | Out-Null
    Invoke-Native -FilePath $Nssm -Arguments @('set', $Name, 'AppRotateOnline', '1') | Out-Null
}

New-Item -ItemType Directory -Force -Path $EtcDir, $DataDir, $LogDir, $MysqlData,
    (Join-Path $DataDir 'files'), (Join-Path $DataDir 'pdf-cache'),
    (Join-Path $DataDir 'print-spool'), (Join-Path $AppDir 'share\fonts'),
    (Join-Path $AppDir 'share\templates') | Out-Null
Write-Step 'Starting StockForge Windows service installation'

if (-not (Test-Path $Nssm)) { throw "缺少 $Nssm" }
if (-not (Test-Path $Mysqld)) { throw "缺少内嵌 MySQL: $Mysqld" }
if (-not (Test-Path $ServerExe)) { throw "缺少 $ServerExe" }

$upgrade = Test-Path $ConfigPath

# Older installers wrote dispatch_enabled: false. Printing now flows through
# the server queue, so enable the dispatcher on upgrade. Only the flag is
# flipped; an existing dispatch_command is left untouched.
if ($upgrade -and (Test-Path $ConfigPath)) {
    $existingConfigText = [System.IO.File]::ReadAllText($ConfigPath)
    if ($existingConfigText -match '(?m)^(\s*dispatch_enabled:\s*)false\s*$') {
        $existingConfigText = [regex]::Replace(
            $existingConfigText,
            '(?m)^(\s*dispatch_enabled:\s*)false\s*$',
            '${1}true')
        [System.IO.File]::WriteAllText($ConfigPath, $existingConfigText, $Utf8NoBom)
    }
}

# ---------------------------------------------------------------------------
# MySQL configuration
# ---------------------------------------------------------------------------
$mysqlBase = $MysqlDir.Replace('\', '/')
$mysqlDataPath = $MysqlData.Replace('\', '/')
$mysqlIniText = @"
[mysqld]
basedir=$mysqlBase
datadir=$mysqlDataPath
port=3307
bind-address=127.0.0.1
character-set-server=utf8mb4
collation-server=utf8mb4_0900_ai_ci
default-time-zone=+00:00
max_connections=200
log-error=$($LogDir.Replace('\', '/'))/mysql-error.log
"@
[System.IO.File]::WriteAllText($MysqlIni, $mysqlIniText, $Utf8NoBom)

$dataInitialized = Test-Path (Join-Path $MysqlData 'mysql')
if (-not $dataInitialized) {
    Write-Step '初始化内嵌 MySQL 数据目录（首次安装）'
    $initCode = Invoke-Native -FilePath $Mysqld -Arguments @("--defaults-file=$MysqlIni", '--initialize-insecure', '--console') -AllowFailure
    if ($initCode -ne 0) { throw "MySQL 初始化失败（exit $initCode）" }
}

Write-Step '安装 MySQL 服务 StockForgeMySQL'
Remove-ServiceIfExists 'StockForgeMySQL'
$mysqlConflict = Test-PortInUse 3307
if ($null -ne $mysqlConflict) {
    throw "端口 3307 已被占用（$($mysqlConflict.Address):3307）。请先停止其他 MySQL 实例或 StockForge 的旧服务，再重新运行安装。"
}
# NSSM joins AppParameters with spaces. An absolute "C:\Program Files\..."
# argument would be split at the space, so use a relative path that resolves
# against AppDirectory (the mysql folder).
Install-NssmService -Name 'StockForgeMySQL' -Executable $Mysqld `
    -Arguments @('--defaults-file=../etc/my.ini') -WorkingDirectory $MysqlDir
Invoke-Native -FilePath $Nssm -Arguments @('start', 'StockForgeMySQL') -AllowFailure | Out-Null

$mysqlReady = $false
for ($i = 0; $i -lt 60; $i++) {
    $pingCode = Invoke-Native -FilePath $MysqlAdmin -Arguments @('-h', '127.0.0.1', '-P', '3307', '-u', 'root', 'ping') -AllowFailure
    if ($pingCode -eq 0) { $mysqlReady = $true; break }
    Start-Sleep -Seconds 2
}
if (-not $mysqlReady) { throw 'MySQL 未能在 120 秒内启动，请查看 logs/mysql-error.log' }

if ($upgrade) {
    Write-Step '检测到现有配置，保留数据库账号与 JWT 密钥'
    $dbPassword = $null
    $jwtSecret = $null
    $configText = Get-Content -Path $ConfigPath -Raw
    if ($configText -match 'stockforge:([^@]+)@tcp') { $dbPassword = $Matches[1] }
    if ($configText -match 'jwt_secret:\s*"([^"]+)"') { $jwtSecret = $Matches[1] }
} else {
    $dbPassword = New-Secret 28
    $jwtSecret = New-Secret 64
    Write-Step '创建业务数据库与账号'
    $sql = @"
CREATE DATABASE IF NOT EXISTS stockforge CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
CREATE USER IF NOT EXISTS 'stockforge'@'127.0.0.1' IDENTIFIED BY '$dbPassword';
CREATE USER IF NOT EXISTS 'stockforge'@'localhost' IDENTIFIED BY '$dbPassword';
ALTER USER 'stockforge'@'127.0.0.1' IDENTIFIED BY '$dbPassword';
ALTER USER 'stockforge'@'localhost' IDENTIFIED BY '$dbPassword';
GRANT ALL PRIVILEGES ON stockforge.* TO 'stockforge'@'127.0.0.1';
GRANT ALL PRIVILEGES ON stockforge.* TO 'stockforge'@'localhost';
FLUSH PRIVILEGES;
"@
    $sqlCode = Invoke-Native -FilePath $Mysql -Arguments @('-h', '127.0.0.1', '-P', '3307', '-u', 'root', '--default-character-set=utf8mb4', '-e', $sql) -AllowFailure
    if ($sqlCode -ne 0) { throw "创建数据库失败（exit $sqlCode）" }
}

if (-not $upgrade -or -not $jwtSecret -or -not $dbPassword -or -not $dataInitialized) {
    if (-not $jwtSecret) { $jwtSecret = New-Secret 64 }
    if (-not $dbPassword) { $dbPassword = New-Secret 28 }
    $dataRoot = $DataDir.Replace('\', '/')
    $configText = @"
# StockForge Windows 单机配置（安装程序生成）
# 敏感信息请限制为 SYSTEM/Administrators 可读。
server:
  # LAN clients connect directly; JWT authentication is still required.
  bind: 0.0.0.0:8080
  # Leave empty so discovery advertises this machine's LAN address.
  public_url: ""
  allowed_origins: []
  read_timeout_seconds: 30
  write_timeout_seconds: 60
  idle_timeout_seconds: 120
  shutdown_timeout_seconds: 15
discovery:
  enabled: true
  port: 47777
  name: ""
database:
  dsn: "stockforge:$dbPassword@tcp(127.0.0.1:3307)/stockforge?parseTime=true&loc=UTC&charset=utf8mb4&time_zone=%27%2B00%3A00%27"
  max_open: 20
  max_idle: 5
  conn_max_lifetime: 30m
auth:
  jwt_secret: "$jwtSecret"
  issuer: stockforge
  access_ttl_minutes: 30
  refresh_ttl_days: 14
log:
  level: info
  format: json
idgen:
  node: 1
app:
  server_version: "$Version"
  min_client_versions:
    desktop: "$Version"
    mobile: "$Version"
storage:
  dir: $dataRoot/files
  max_upload_mb: 300
print:
  browser_path: ""
  cache_dir: $dataRoot/pdf-cache
  spool_dir: $dataRoot/print-spool
  archive_dir: $dataRoot/print-archive
  dispatch_enabled: true
  dispatch_command: []
  poll_seconds: 5
  retention_days: 30
  timeout_seconds: 15
  enabled: true
"@
    [System.IO.File]::WriteAllText($ConfigPath, $configText, $Utf8NoBom)
}

# 配置仅 SYSTEM/Administrators 可读
Invoke-Native -FilePath 'icacls.exe' -Arguments @($ConfigPath, '/inheritance:r', '/grant:r', '*S-1-5-18:(R)', '*S-1-5-32-544:(R)') | Out-Null

Write-Step '安装 StockForge 服务'
Remove-ServiceIfExists 'StockForgeServer'
$apiConflict = Test-PortInUse 8080
if ($null -ne $apiConflict) {
    throw "端口 8080 已被占用（$($apiConflict.Address):8080）。请先停止占用进程，再重新运行安装。"
}
Install-NssmService -Name 'StockForgeServer' -Executable $ServerExe `
    -Arguments @('--config', 'etc/config.yaml') -WorkingDirectory $AppDir
Invoke-Native -FilePath $Nssm -Arguments @('set', 'StockForgeServer', 'DependOnService', 'StockForgeMySQL') | Out-Null
Invoke-Native -FilePath $Nssm -Arguments @('start', 'StockForgeServer') -AllowFailure | Out-Null

$healthy = $false
for ($i = 0; $i -lt 45; $i++) {
    try {
        $response = Invoke-WebRequest -UseBasicParsing -Uri 'http://127.0.0.1:8080/healthz' -TimeoutSec 2
        if ($response.StatusCode -eq 200) { $healthy = $true; break }
    } catch { }
    Start-Sleep -Seconds 2
}
if (-not $healthy) {
    Write-Warning '服务已安装但健康检查未通过，请查看 logs/StockForgeServer.err.log'
}

Write-Step '配置 Windows 防火墙（仅域/专用网络）'
$firewallRules = @(
    @{ Name = 'StockForge API (TCP 8080)'; Protocol = 'TCP'; Port = 8080 },
    @{ Name = 'StockForge Discovery (UDP 47777)'; Protocol = 'UDP'; Port = 47777 }
)
foreach ($rule in $firewallRules) {
    Invoke-Native -FilePath 'netsh.exe' -Arguments @('advfirewall', 'firewall', 'delete', 'rule', "name=$($rule.Name)") -AllowFailure | Out-Null
    Invoke-Native -FilePath 'netsh.exe' -Arguments @('advfirewall', 'firewall', 'add', 'rule', "name=$($rule.Name)", 'dir=in', 'action=allow', "protocol=$($rule.Protocol)", "localport=$($rule.Port)", 'profile=domain,private') -AllowFailure | Out-Null
}

Write-Step '安装完成：MySQL=StockForgeMySQL，API=StockForgeServer（开机自启）'
Write-Step "配置：$ConfigPath"
Write-Step "数据：$DataDir；日志：$LogDir"
