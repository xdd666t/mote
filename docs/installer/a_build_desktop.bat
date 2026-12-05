@echo off
setlocal
chcp 65001 >nul
for %%I in ("%~dp0..\..") do set "REPO_ROOT=%%~fI"
set "PATH=D:\Develop\SDK\go_sdk\bin;D:\Develop\SDK\git_sdk\cmd;D:\Develop\SDK\node_js;C:\Program Files\nodejs;%APPDATA%\npm;%LOCALAPPDATA%\pnpm;%LOCALAPPDATA%\Programs\Inno Setup 6;%PATH%"
for /d %%D in ("%USERPROFILE%\go\pkg\mod\golang.org\toolchain@*") do set "PATH=%%D\bin;%PATH%"

go -C "%REPO_ROOT%\backend" run ./cmd/mote-cli windows build-installer %*
set "EXIT_CODE=%ERRORLEVEL%"

echo.
if %EXIT_CODE% equ 0 (
    echo [OK] Mote 桌面端测试安装包构建完成。
    exit /b 0
) else (
    echo [ERROR] Mote 桌面端安装包构建失败，退出码: %EXIT_CODE%
    pause
    exit /b %EXIT_CODE%
)
