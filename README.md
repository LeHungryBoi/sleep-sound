# Sleep Sound

Plays random sounds during configured time periods and intervals.

## Build

Windows:

```powershell
.\BUILD_go.bat
.\build\sleep-sound-gui.exe
```

The native app opens a window and adds a system-tray icon. Closing the window
hides it; use the tray menu to reopen or quit. The Activity tab shows sound
events from the last 24 hours. Settings includes playback, schedule, interval,
and current-user sign-in options. Scheduler settings apply immediately. The
startup sound option applies the next time the app launches.
Windows defaults follow the legacy launch options: audioplayer enabled and
initial sound skipped. The Activity tab's manual play button does not add events
to the timeline.
Keep each generated `.manifest` file beside its matching executable.

Settings and playback history are stored in the user's `SleepSound` config
directory. The startup option reads and writes the current user's Windows Run
registry entry and verifies it against the current executable.

Linux (CLI only):

```sh
./build_go.sh
./build/sleep-sound -v
```

CLI options include `-f`, `-i`, `-v`, `-p`, `-w`, `-b`, `-o`, `-smin`,
`-smax`, and `-rmin`/`-rmax`. Windows `-ap` uses the audioplayer backend for
WAV and MP3 files. Build outputs and copied sounds go in `build/`, which Git
ignores.
