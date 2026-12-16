@echo off
rem Chay phan mem may tinh. Dat file nay cung thu muc voi remote-desktop-host.exe
cd /d "%~dp0"
remote-desktop-host.exe %*
pause
