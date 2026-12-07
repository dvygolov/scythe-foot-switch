@echo off
rem Starts AutoHotkey Mouse Mode + the sfs daemon that drives it.
rem Put this file next to sfs.exe and mouse-mode.ahk.
setlocal
cd /d "%~dp0"

for /f "tokens=*" %%i in ('sfs.exe get --slots 1 ^| findstr /c:"slot 1:"') do set PEDAL=%%i
echo %PEDAL% | findstr /i "f15" >nul
if errorlevel 1 (
    echo.
    echo   The pedal is not set to F15 yet. Run:
    echo       sfs.exe set 1=f15
    echo       sfs.exe restart
    echo   ^(or use the window: Assign -^> F15 -^> Save -^> Restart device^)
    echo.
    pause
    exit /b 1
)

if not exist "%ProgramFiles%\AutoHotkey\AutoHotkeyU64.exe" (
    echo AutoHotkey 1.1 was not found in "%ProgramFiles%\AutoHotkey".
    pause
    exit /b 1
)

start "" "%ProgramFiles%\AutoHotkey\AutoHotkeyU64.exe" "%~dp0mouse-mode.ahk"
echo Mouse Mode is running: hold the pedal for temporary mode, tap to toggle.
echo Close this window to stop the pedal daemon.
sfs.exe hotkey --key f15 --tap "keys:f14" --hold-down "keys:f16" --hold-up "keys:f17" -v
