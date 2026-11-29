# StockForge Windows portable launcher.
# Everything (config, data, logs) lives under the directory containing this
# package. No services are installed and no admin rights are required.
param(
    [switch]$NoDesktop,
    [switch]$KeepRunning
)

$ErrorActionPreference = 'Stop'

$ScriptDir = $PSScriptRoot
$AppDir = Split-Path -Parent $ScriptDir
$BinDir = Join-Path $AppDir 'bin'
$EtcDir = Join-Path $AppDir 'etc'
$DataDir = Join-Path $AppDir 'data'
$LogDir = Join-Path $AppDir 'logs'
$MysqlDir = Join-Path $AppDir 'mysql'
$MysqlData = Join-Path $DataDir 'mysql'
$MysqlIni = Join-Path $EtcDir 'my.ini'
$ConfigPath = Join-Path $EtcDir 'config.yaml'
$PidFile = Join-Path $DataDir 'portable.pids.json'
$Mysqld = Join-Path $MysqlDir 'bin\mysqld.exe'
$Mysql = Join-Path $MysqlDir 'bin\mysql.exe'
$MysqlAdmin = Join-Path $MysqlDir 'bin\mysqladmin.exe'
$ServerExe = Join-Path $BinDir 'stockforge-server.exe'
$DesktopExe = Join-Path $BinDir 'StockForge.exe'
$VersionFile = Join-Path $AppDir 'VERSION'
$Version = '0.0.0'
if (Test-Path $VersionFile) {
    $Version = (Get-Content -Path $VersionFile -Raw).Trim()
}
if (-not $Version -and $env:STOCKFORGE_VERSION) { $Version = $env:STOCKFORGE_VERSION }

function Write-Step([string]$Message) {
    Write-Host "[stockforge] $Message"
}


# Native stderr (e.g. mysqladmin's password warning) becomes terminating under
# $ErrorActionPreference=Stop in Windows PowerShell 5.1. Keep native calls on
# Continue and check exit codes explicitly.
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

function New-Secret([int]$Length) {
    $chars = 'abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'
    $bytes = New-Object byte[] $Length
    [System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
    -join ($bytes | ForEach-Object { $chars[$_ % $chars.Length] })
}

function Test-HttpOk([string]$Url) {
    try {
        $response = Invoke-WebRequest -UseBasicParsing -Uri $Url -TimeoutSec 2
        return $response.StatusCode -eq 200
    } catch {
        return $false
    }
}

New-Item -ItemType Directory -Force -Path $EtcDir, $DataDir, $LogDir, $MysqlData,
    (Join-Path $DataDir 'files'), (Join-Path $DataDir 'pdf-cache'),
    (Join-Path $DataDir 'print-spool') | Out-Null

if (-not (Test-Path $Mysqld)) { throw "Missing embedded MySQL: $Mysqld" }
if (-not (Test-Path $ServerExe)) { throw "Missing server: $ServerExe" }

$startedMysql = $null
$startedServer = $null

# If startup fails halfway, do not leave child processes behind.
trap {
    if ($startedServer -and -not $startedServer.HasExited) {
        Stop-Process -Id $startedServer.Id -Force -ErrorAction SilentlyContinue
    }
    if ($startedMysql) {
        Invoke-Native -FilePath $MysqlAdmin -Arguments @('-h', '127.0.0.1', '-P', '3307', '-u', 'root', 'shutdown') -AllowFailure | Out-Null
    }
    Remove-Item $PidFile -Force -ErrorAction SilentlyContinue
    throw
}

# ---------------------------------------------------------------------------
# MySQL
# ---------------------------------------------------------------------------
$mysqlBase = $MysqlDir.Replace('\', '/')
$mysqlDataPath = $MysqlData.Replace('\', '/')
$logPath = $LogDir.Replace('\', '/')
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
log-error=$logPath/mysql-error.log
"@
# Write without a BOM: MySQL treats a BOM as part of the first option name.
$utf8NoBom = New-Object System.Text.UTF8Encoding($false)
[System.IO.File]::WriteAllText($MysqlIni, $mysqlIniText, $utf8NoBom)

$mysqlRunning = $false
$pingCode = Invoke-Native -FilePath $MysqlAdmin -Arguments @('-h', '127.0.0.1', '-P', '3307', '-u', 'root', 'ping') -AllowFailure
if ($pingCode -eq 0) {
    if (-not (Test-Path $PidFile)) {
        throw 'Port 3307 is already used by another MySQL instance. Stop it first (an installed StockForge MySQL or another MySQL service) and retry.'
    }
    Write-Step 'Reusing the running embedded MySQL on 127.0.0.1:3307'
    $mysqlRunning = $true
}

$freshData = -not (Test-Path (Join-Path $MysqlData 'mysql'))
if (-not $mysqlRunning) {
    if ($freshData) {
        Write-Step 'Initializing the embedded MySQL data directory (first run)'
        $initCode = Invoke-Native -FilePath $Mysqld -Arguments @("--defaults-file=$MysqlIni", '--initialize-insecure', '--console') -AllowFailure
        if ($initCode -ne 0) { throw "MySQL initialization failed (exit $initCode)" }
    }
    Write-Step 'Starting embedded MySQL on 127.0.0.1:3307'
    $startedMysql = Start-Process -FilePath $Mysqld `
        -ArgumentList @('--defaults-file=../etc/my.ini') `
        -WorkingDirectory $MysqlDir -WindowStyle Hidden -PassThru
    $ready = $false
    for ($i = 0; $i -lt 60; $i++) {
        $readyCode = Invoke-Native -FilePath $MysqlAdmin -Arguments @('-h', '127.0.0.1', '-P', '3307', '-u', 'root', 'ping') -AllowFailure
        if ($readyCode -eq 0) { $ready = $true; break }
        Start-Sleep -Seconds 2
    }
    if (-not $ready) { throw 'MySQL did not start within 120 seconds; see logs/mysql-error.log' }
}

# ---------------------------------------------------------------------------
# Database account and config.yaml (preserved across upgrades)
# ---------------------------------------------------------------------------
$existingConfig = Test-Path $ConfigPath

# Older portable configs left the server print queue disabled. Enable native
# dispatch on upgrade without touching a custom dispatch_command.
if ($existingConfig) {
    $existingConfigText = [System.IO.File]::ReadAllText($ConfigPath)
    if ($existingConfigText -match '(?m)^(\s*dispatch_enabled:\s*)false\s*$') {
        $existingConfigText = [regex]::Replace(
            $existingConfigText,
            '(?m)^(\s*dispatch_enabled:\s*)false\s*$',
            '${1}true')
        [System.IO.File]::WriteAllText($ConfigPath, $existingConfigText, $utf8NoBom)
    }
}
$dbPassword = $null
$jwtSecret = $null
if ($existingConfig) {
    Write-Step 'Keeping the existing config.yaml and database credentials'
    $configText = Get-Content -Path $ConfigPath -Raw
    if ($configText -match 'stockforge:([^@]+)@tcp') { $dbPassword = $Matches[1] }
    if ($configText -match 'jwt_secret:\s*"([^"]+)"') { $jwtSecret = $Matches[1] }
}
$needWrite = -not $existingConfig -or -not $dbPassword -or -not $jwtSecret
if (-not $dbPassword) { $dbPassword = New-Secret 28 }
if ($freshData -or $needWrite) {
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
    if ($sqlCode -ne 0) { throw "Creating the StockForge database failed (exit $sqlCode)" }
}
if ($needWrite) {
    if (-not $jwtSecret) { $jwtSecret = New-Secret 64 }
    $configText = @"
# StockForge portable configuration (kept inside this folder).
server:
  bind: 0.0.0.0:8080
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
  dir: ./data/files
  max_upload_mb: 300
print:
  browser_path: ""
  cache_dir: ./data/pdf-cache
  spool_dir: ./data/print-spool
  archive_dir: ./data/print-archive
  dispatch_enabled: true
  dispatch_command: []
  poll_seconds: 5
  retention_days: 30
  timeout_seconds: 15
  enabled: true
"@
    [System.IO.File]::WriteAllText($ConfigPath, $configText, $utf8NoBom)
}

# ---------------------------------------------------------------------------
# API server
# ---------------------------------------------------------------------------
$serverRunning = Test-HttpOk 'http://127.0.0.1:8080/healthz'
if ($serverRunning) {
    Write-Step 'Reusing the running StockForge API on 127.0.0.1:8080'
} else {
    Write-Step 'Starting StockForge API on 0.0.0.0:8080'
    $startedServer = Start-Process -FilePath $ServerExe `
        -ArgumentList @('--config', 'etc/config.yaml') `
        -WorkingDirectory $AppDir -WindowStyle Hidden -PassThru `
        -RedirectStandardOutput (Join-Path $LogDir 'server.out.log') `
        -RedirectStandardError (Join-Path $LogDir 'server.err.log')
    $healthy = $false
    for ($i = 0; $i -lt 45; $i++) {
        if (Test-HttpOk 'http://127.0.0.1:8080/healthz') { $healthy = $true; break }
        Start-Sleep -Seconds 2
    }
    if (-not $healthy) {
        throw 'The StockForge API did not become healthy; see logs/server.err.log'
    }
}

$state = @{
    mysqlPid = if ($startedMysql) { $startedMysql.Id } else { $null }
    serverPid = if ($startedServer) { $startedServer.Id } else { $null }
}
$state | ConvertTo-Json | Set-Content -Path $PidFile -Encoding UTF8

Write-Step "API ready: http://127.0.0.1:8080"
Write-Step "LAN clients can scan UDP port 47777 or enter this machine's IP manually."
Write-Step "Data: $DataDir"

if ($NoDesktop) {
    if (-not $KeepRunning) {
        Write-Step 'NoDesktop specified; leaving the server running. Use stop-stockforge.bat to stop it.'
    }
    exit 0
}

if (-not (Test-Path $DesktopExe)) {
    throw "Missing desktop executable: $DesktopExe"
}

Write-Step 'Launching the StockForge desktop client'
$desktop = Start-Process -FilePath $DesktopExe -WorkingDirectory $BinDir -PassThru
Wait-Process -Id $desktop.Id -ErrorAction SilentlyContinue

if ($KeepRunning) {
    Write-Step 'Desktop closed; the server keeps running (KeepRunning).'
    exit 0
}

# ---------------------------------------------------------------------------
# Shutdown the processes this launcher started
# ---------------------------------------------------------------------------
if ($startedServer -and -not $startedServer.HasExited) {
    Write-Step 'Stopping the StockForge API'
    Stop-Process -Id $startedServer.Id -Force -ErrorAction SilentlyContinue
}
if ($startedMysql) {
    Write-Step 'Stopping the embedded MySQL'
    Invoke-Native -FilePath $MysqlAdmin -Arguments @('-h', '127.0.0.1', '-P', '3307', '-u', 'root', 'shutdown') -AllowFailure | Out-Null
    Start-Sleep -Seconds 2
    if (-not $startedMysql.HasExited) {
        Stop-Process -Id $startedMysql.Id -Force -ErrorAction SilentlyContinue
    }
}
Remove-Item $PidFile -Force -ErrorAction SilentlyContinue
Write-Step 'StockForge stopped.'
