@echo off
rem Wrapper fuer build.ps1: baut out\CodePortable.exe.
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0build.ps1" %*
exit /b %ERRORLEVEL%
