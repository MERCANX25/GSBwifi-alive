@echo off
rem Double-click this file or run it from any directory. The console stays open.
chcp 65001 >nul
cd /d "%~dp0"

echo gsbwifi-alive - cift tiklama baslatici
echo.
"%~dp0gsbwifi-alive.exe"
if errorlevel 1 (
  echo.
  echo Bir sorun oldu; yukaridaki mesaji okuyun.
)

echo.
pause
