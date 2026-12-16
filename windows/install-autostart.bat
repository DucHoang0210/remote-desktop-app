@echo off
rem Tu dong chay phan mem moi khi dang nhap Windows (cua so thu nho).
cd /d "%~dp0"
powershell -NoProfile -ExecutionPolicy Bypass -Command ^
  "$s=(New-Object -ComObject WScript.Shell).CreateShortcut([Environment]::GetFolderPath('Startup')+'\Remote Desktop Host.lnk');" ^
  "$s.TargetPath='%~dp0remote-desktop-host.exe';$s.WorkingDirectory='%~dp0';$s.WindowStyle=7;$s.Save()"
if %errorlevel%==0 (echo Da bat tu khoi dong cung Windows.) else (echo Loi, khong tao duoc loi tat.)
pause
