@echo off
chcp 65001 >nul
cd /d "%~dp0"
if exist "日语单词对战.exe" (
  start "" "%~dp0日语单词对战.exe"
) else (
  echo 未找到 日语单词对战.exe，请先检查便携包是否完整。
  pause
)
