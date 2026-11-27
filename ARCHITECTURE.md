# Architecture

- `main.go` parses shared CLI settings and runs the sound scheduler. The Windows
  tray build starts the same scheduler with a cancellable context and records
  each successful playback.
- `player/` selects and plays audio files. `config/` supplies default and debug
  settings; `timeutil/` determines whether scheduled playback is currently
  allowed.
- `eventlog/` persists successful playback timestamps and sound names in the
  user's application configuration directory. The desktop dashboard reads its
  recent events from this store.
- `desktop/` hosts a loopback-only dashboard and, on Windows, provides the
  system-tray menu and browser launcher. The dashboard API is protected by a
  per-process token.
- `startup/` reads and writes the current user's Windows Run registry value.
  Other platforms expose no GUI startup registration and retain CLI operation.
