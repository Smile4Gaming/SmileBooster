@echo off
:: Problem reports setup: right-click this file and choose "Run as administrator".
net session >nul 2>&1
if %errorlevel% neq 0 (
  powershell -NoProfile -Command "Start-Process -FilePath '%~f0' -Verb RunAs"
  exit /b
)
rem the program that receives the reports comes first, when its new copy is beside this file
if exist "%~dp0s4g-reviews.exe" (
  powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0reviews-setup.ps1"
  if errorlevel 1 (
    echo.
    echo   The first step did not finish. Send me a picture of this window.
    pause
    exit /b 1
  )
)
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0report-setup.ps1"
echo.
pause
