# Sleep Sound

Plays random sounds during configured time periods and intervals.

## Build

Windows:

```powershell
.\BUILD_go.bat
.\build\sleep-sound-gui.exe
```

The native app opens a window and adds a system-tray icon. The Activity tab checks for updates at startup and lets you manually check or install the latest successful Windows build from `main`. GitHub Actions rebuilds the Windows app on every push to `main`; the updater downloads the rolling `main-latest` package, verifies its GitHub SHA-256 asset digest when available, then restarts the app. Closing the window
hides it; use the tray menu to reopen or quit. The Activity tab shows sound
events from the last 24 hours. Settings includes playback, schedule, interval,
and current-user sign-in options. Scheduler settings apply immediately. The
startup sound option applies the next time the app launches.
Windows defaults follow the legacy launch options: exclusive audio output
enabled and the initial sound skipped. Exclusive output bypasses the Windows
per-app volume mixer while a sound is playing; other apps may be unable to play
audio during that short interval. The Activity tab's manual play button does
not add events to the timeline.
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
`-smax`, and `-rmin`/`-rmax`. Windows defaults to WASAPI exclusive output;
`-ap=false` selects shared WAV playback instead. Exclusive playback decodes
PCM/IEEE-float WAV and MP3 files and adapts them to a format supported by the
active output device. Build outputs and copied sounds go in `build/`, which
Git ignores.
