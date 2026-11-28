# Stops the StockForge portable instance started by portable-run.ps1.
$ErrorActionPreference = 'Stop'

$AppDir = Split-Path -Parent $PSScriptRoot
$DataDir = Join-Path $AppDir 'data'
$PidFile = Join-Path $DataDir 'portable.pids.json'
$MysqlAdmin = Join-Path $AppDir 'mysql\bin\mysqladmin.exe'

function Write-Step([string]$Message) {
    Write-Host "[stockforge] $Message"
}

$state = $null
if (Test-Path $PidFile) {
    try {
        $state = Get-Content -Path $PidFile -Raw | ConvertFrom-Json
    } catch {
        $state = $null
    }
}

if ($state -and $state.serverPid) {
    Write-Step 'Stopping the StockForge API'
    Stop-Process -Id ([int]$state.serverPid) -Force -ErrorAction SilentlyContinue
}

if (Test-Path $MysqlAdmin) {
    Write-Step 'Shutting down the embedded MySQL'
    & $MysqlAdmin -h 127.0.0.1 -P 3307 -u root --skip-password shutdown 2>$null | Out-Null
    Start-Sleep -Seconds 2
}

if ($state -and $state.mysqlPid) {
    Stop-Process -Id ([int]$state.mysqlPid) -Force -ErrorAction SilentlyContinue
}

Remove-Item $PidFile -Force -ErrorAction SilentlyContinue
Write-Step 'StockForge stopped.'
