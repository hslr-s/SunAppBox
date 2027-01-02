@echo off
setlocal
pushd "%~dp0" || exit /b 1
sun-appbox.exe %*
set "APPBOX_EXIT=%ERRORLEVEL%"
popd
exit /b %APPBOX_EXIT%
