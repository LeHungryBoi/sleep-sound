# Sleep Sound

Plays random sounds during configured time periods and intervals.

## Build and run

Windows:

```powershell
.\BUILD_go.bat
.\build\sleep-sound-gui.exe
```

The tray app opens a browser dashboard with the last 24 hours of sound events
and a Windows startup toggle. Closing the dashboard leaves it in the tray.

Linux (CLI only):

```sh
./build_go.sh
./build/sleep-sound -v
```

Build outputs and copied sound files go in `build/`, which Git ignores.
