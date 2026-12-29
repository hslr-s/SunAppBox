@echo off
setlocal
pushd "%~dp0" || exit /b 1
if not defined APPBOX_ADDR set "APPBOX_ADDR=127.0.0.1:8300"
if not defined APPBOX_WEB_DIR set "APPBOX_WEB_DIR=web\dist"
if not defined APPBOX_DATA set "APPBOX_DATA=data"
if not defined GIN_MODE set "GIN_MODE=release"
sun-appbox.exe %*
set "APPBOX_EXIT=%ERRORLEVEL%"
popd
exit /b %APPBOX_EXIT%
