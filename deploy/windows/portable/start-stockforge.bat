@echo off
setlocal
rem Starts StockForge in portable mode: embedded MySQL + API + desktop client.
rem Everything is kept inside this folder; no services are installed.
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\portable-run.ps1" %*
if errorlevel 1 (
  echo.
  echo StockForge failed to start. Check the logs folder for details.
  pause
)
endlocal
