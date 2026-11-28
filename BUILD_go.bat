@echo off
if not exist build mkdir build
if errorlevel 1 goto build_failed

echo Building sleep-sound CLI...
go build -o build\sleep-sound.exe
if errorlevel 1 goto build_failed

copy /Y sleep-sound.exe.manifest build\sleep-sound.exe.manifest >nul
if errorlevel 1 goto build_failed

echo Building Sleep Sound tray app...
go build -ldflags "-H=windowsgui -X main.desktopDefault=true" -o build\sleep-sound-gui.exe
if errorlevel 1 goto build_failed

copy /Y sleep-sound.exe.manifest build\sleep-sound-gui.exe.manifest >nul
if errorlevel 1 goto build_failed

if not exist build\music mkdir build\music
if errorlevel 1 goto build_failed
robocopy music build\music /E >nul
if errorlevel 8 goto build_failed

echo Build successful!
echo Run CLI with: build\sleep-sound.exe [options]
echo Run desktop app with: build\sleep-sound-gui.exe
echo Keep the matching .manifest file beside each executable.
goto done

:build_failed
echo Build failed!

:done
