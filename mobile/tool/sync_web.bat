@echo off
rem Copy the web client into the app before building
cd /d "%~dp0.."
if exist assets\web rmdir /s /q assets\web
xcopy /e /i /y ..\host\web assets\web >nul
echo copied host\web to mobile\assets\web
