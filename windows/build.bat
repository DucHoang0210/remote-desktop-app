@echo off
rem Build phan mem may tinh thanh file remote-desktop-host.exe trong thu muc windows\
cd /d "%~dp0..\host"
go build -ldflags "-s -w" -o "%~dp0remote-desktop-host.exe" .
if %errorlevel%==0 (echo Xong: windows\remote-desktop-host.exe) else (echo Build loi.)
pause
