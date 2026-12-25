@echo off
:: Problem reports setup: right-click this file and choose "Run as administrator".
net session >nul 2>&1
if %errorlevel% neq 0 (
  powershell -NoProfile -Command "Start-Process -FilePath '%~f0' -Verb RunAs"
  exit /b
)
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0report-setup.ps1"
echo.
pause
