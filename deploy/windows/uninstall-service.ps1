param(
    [Parameter(Mandatory = $true)][string]$AppDir
)

$ErrorActionPreference = 'SilentlyContinue'
$Nssm = Join-Path $AppDir 'tools\nssm.exe'

function Remove-Service([string]$Name) {
    if (-not (Test-Path $Nssm)) { return }
    $service = Get-Service -Name $Name -ErrorAction SilentlyContinue
    if ($null -eq $service) { return }
    Write-Host "[stockforge] 停止并移除服务 $Name"
    & $Nssm stop $Name | Out-Null
    Start-Sleep -Seconds 2
    & $Nssm remove $Name confirm | Out-Null
}

Remove-Service 'StockForgeServer'
Remove-Service 'StockForgeMySQL'

foreach ($name in @('StockForge API (TCP 8080)', 'StockForge Discovery (UDP 47777)')) {
    & netsh advfirewall firewall delete rule "name=$name" | Out-Null
}

# 数据目录（AppDir\data、logs、etc）由安装器保留；MySQL 程序目录由 Inno 删除。
Write-Host '[stockforge] 服务已移除；业务数据保留在 installation data 目录。'
exit 0
