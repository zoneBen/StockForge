@echo off
setlocal
rem Stops the portable StockForge instance (API + embedded MySQL).
powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\stop-portable.ps1" %*
if errorlevel 1 (
  echo.
  echo Failed to stop StockForge cleanly. See the logs folder for details.
  pause
)
endlocal
