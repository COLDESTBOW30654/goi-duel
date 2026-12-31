@echo off
for %%F in ("%~dp0*.exe") do (
  start "" /D "%~dp0" "%%~fF"
  exit /b 0
)
echo Executable not found in folder.
pause
