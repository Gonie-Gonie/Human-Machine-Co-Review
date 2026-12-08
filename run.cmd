@echo off
setlocal EnableExtensions DisableDelayedExpansion
pushd "%~dp0" || exit /b 1
powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\run.ps1" %*
set "HMCR_EXIT=%ERRORLEVEL%"
popd
endlocal & exit /b %HMCR_EXIT%
