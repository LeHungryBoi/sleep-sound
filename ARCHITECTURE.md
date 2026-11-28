# Architecture

- `main.go` parses shared CLI settings and runs the sound scheduler. The Windows
  tray build starts the same scheduler with a cancellable context and records
  each successful playback.
- `player/` selects and plays audio files. `config/` supplies default, saved,
  and runtime settings; `timeutil/` determines whether scheduled playback is
  currently allowed.
- `eventlog/` persists successful playback timestamps and sound names in the
  user's application configuration directory. The native desktop window reads
  recent events from this store and draws the 24-hour timeline.
- `desktop/` provides the native Windows window, settings form, and system-tray
  menu. Closing the window hides it without stopping the scheduler.
- `startup/` reads and writes the current user's Windows Run registry value.
  The UI verifies the value against the current executable. Other platforms
  retain CLI operation.
