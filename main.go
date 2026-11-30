package main

import (
	"context"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"sleep-sound/config"
	"sleep-sound/desktop"
	"sleep-sound/eventlog"
	"sleep-sound/player"
	"sleep-sound/timeutil"
)

var (
	buildCommit    = "dev"
	force          = flag.Bool("f", false, "force noise when not at booming time")
	interval       = flag.Bool("i", false, "short silent interval for debugging")
	ap             = flag.Bool("ap", runtime.GOOS == "windows", "use WASAPI exclusive output on Windows")
	verbose        = flag.Bool("v", false, "print out silent or boom")
	begin          = flag.String("b", "", "beginning time of boom")
	over           = flag.String("o", "", "over time of boom")
	wait           = flag.Bool("w", false, "skip initial sound on startup")
	p              = flag.Bool("p", false, "to force the possibility to be true")
	rmin           = flag.Float64("rmin", 0, "rythmic pause minimum")
	rmax           = flag.Float64("rmax", 0, "rythmic pause maximum")
	smin           = flag.Int("smin", 0, "silent interval minimum")
	smax           = flag.Int("smax", 0, "silent interval maximum")
	gui            = flag.Bool("gui", desktopDefault == "true", "start the Windows tray app")
	desktopDefault = "false"
)

func main() {
	flag.Parse()

	// Initialize configuration
	cfg := config.DefaultConfig()
	executable, err := os.Executable()
	if err != nil {
		exitWithError(fmt.Errorf("unable to resolve app path: %w", err))
	}
	workingDirectory, err := os.Getwd()
	if err != nil {
		exitWithError(fmt.Errorf("unable to resolve working directory: %w", err))
	}
	musicDir, err := resolveMusicDir(executable, workingDirectory)
	if err != nil {
		exitWithError(err)
	}
	cfg.MusicDir = musicDir
	if *gui {
		loaded, err := config.LoadUserSettings(*cfg)
		if err != nil {
			exitWithError(fmt.Errorf("load saved settings: %w", err))
		}
		*cfg = loaded
		cfg.MusicDir = musicDir
	}

	applyCLIFlags(cfg)

	if cfg.Force {
		fmt.Println("force is True")
	} else {
		fmt.Println("force is False")
	}

	// Apply debug settings if needed
	if !*gui {
		cfg.ApplyDebugSettings()
	}
	if *gui {
		if err := cfg.Validate(); err != nil {
			exitWithError(fmt.Errorf("invalid desktop settings: %w", err))
		}
	}

	// Check if music directory exists
	musicInfo, err := os.Stat(cfg.MusicDir)
	if err != nil {
		exitWithError(fmt.Errorf("access music directory %q: %w", cfg.MusicDir, err))
	}
	if !musicInfo.IsDir() {
		exitWithError(fmt.Errorf("music path is not a directory: %s", cfg.MusicDir))
	}

	if *gui {
		events, err := eventlog.Open()
		if err != nil {
			exitWithError(fmt.Errorf("unable to initialize sound timeline: %w", err))
		}
		if err := desktop.Run(config.NewStore(*cfg), events, runScheduler, buildCommit); err != nil {
			exitWithError(fmt.Errorf("unable to start desktop app: %w", err))
		}
		return
	}

	runScheduler(context.Background(), config.NewStore(*cfg), nil)
}

func resolveMusicDir(executablePath, workingDirectory string) (string, error) {
	executableMusicDir := filepath.Join(filepath.Dir(executablePath), "music")
	workingMusicDir := filepath.Join(workingDirectory, "music")
	for _, candidate := range []string{executableMusicDir, workingMusicDir} {
		info, err := os.Stat(candidate)
		if err == nil {
			if !info.IsDir() {
				return "", fmt.Errorf("music path is not a directory: %s", candidate)
			}
			return candidate, nil
		}
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("access music directory %q: %w", candidate, err)
		}
	}
	return "", fmt.Errorf("music directory was not found at %q or %q", executableMusicDir, workingMusicDir)
}

func runScheduler(ctx context.Context, settings *config.Store, events *eventlog.Log) {
	cfg, _ := settings.Snapshot()
	// Play initial sound if not skipped
	if !cfg.SkipInitialSound {
		playRandomSound(player.NewSoundPlayer(cfg.UseAudioplayer), &cfg, events)
	}

	for ctx.Err() == nil {
		cfg, changed := settings.Snapshot()
		effective := cfg
		if cfg.DebugInterval {
			effective.SilentIntervalMin = 1
			effective.SilentIntervalMax = 2
			effective.RythmicPauseMin = 0.2
			effective.RythmicPauseMax = 0.4
		}
		boomingTime := timeutil.IsBoomingTime(cfg.TimeBegin, cfg.TimeOver)

		if cfg.Verbose {
			if boomingTime {
				fmt.Println("booming time")
			} else {
				fmt.Println("silent time")
			}
		}

		if boomingTime || cfg.Force {
			silentInterval := randomInt(effective.SilentIntervalMin, effective.SilentIntervalMax)
			fmt.Printf("Waiting for %d seconds\n", silentInterval)
			fmt.Printf("sleeping for %d\n", silentInterval)
			if !waitForConfig(ctx, changed, time.Duration(silentInterval)*time.Second) {
				if ctx.Err() != nil {
					return
				}
				continue
			}

			cfg, changed = settings.Snapshot()
			if !timeutil.IsBoomingTime(cfg.TimeBegin, cfg.TimeOver) && !cfg.Force {
				continue
			}
			willBoom := cfg.AlwaysPlay || randomBool(cfg.Possibility)
			if willBoom {
				playRandomSound(player.NewSoundPlayer(cfg.UseAudioplayer), &cfg, events)
				fmt.Println("1 / 1")
			}

			effective = cfg
			if cfg.DebugInterval {
				effective.RythmicPauseMin = 0.2
				effective.RythmicPauseMax = 0.4
			}
			rythmicPause := randomFloat(effective.RythmicPauseMin, effective.RythmicPauseMax)
			if willBoom {
				fmt.Printf("hold on %.2f\n", rythmicPause)
			} else {
				fmt.Println("it's a dud")
			}
			if !waitForConfig(ctx, changed, time.Duration(rythmicPause*1000)*time.Millisecond) {
				if ctx.Err() != nil {
					return
				}
				continue
			}
		}

		if !waitForConfig(ctx, changed, time.Second) {
			if ctx.Err() != nil {
				return
			}
		}
	}
}

func applyCLIFlags(cfg *config.Config) {
	flag.Visit(func(visited *flag.Flag) {
		switch visited.Name {
		case "f":
			cfg.Force = *force
		case "i":
			cfg.DebugInterval = *interval
		case "ap":
			cfg.UseAudioplayer = *ap
		case "v":
			cfg.Verbose = *verbose
		case "b":
			cfg.TimeBegin = *begin
		case "o":
			cfg.TimeOver = *over
		case "w":
			cfg.SkipInitialSound = *wait
		case "p":
			cfg.AlwaysPlay = *p
		case "rmin":
			cfg.RythmicPauseMin = *rmin
		case "rmax":
			cfg.RythmicPauseMax = *rmax
		case "smin":
			cfg.SilentIntervalMin = *smin
		case "smax":
			cfg.SilentIntervalMax = *smax
		}
	})
}

// playRandomSound plays a random sound from the music directory
func playRandomSound(soundPlayer *player.SoundPlayer, cfg *config.Config, events *eventlog.Log) {
	audioFile, err := player.GetRandomAudioFile(cfg.MusicDir, cfg.UseAudioplayer)
	if err != nil {
		reportPlaybackError(events, "getting random audio file: %v", err)
		return
	}

	fmt.Println(audioFile)
	playedAt := time.Now()
	err = soundPlayer.PlaySound(audioFile)
	if err != nil {
		reportPlaybackError(events, "playing sound: %v", err)
		return
	}
	if events != nil {
		if err := events.Add(playedAt, audioFile); err != nil {
			reportPlaybackError(events, "recording sound event: %v", err)
		}
	}
}

func reportPlaybackError(events *eventlog.Log, format string, err error) {
	message := fmt.Sprintf(format, err)
	if events != nil {
		desktop.ShowError(message)
		return
	}
	fmt.Printf("Error %s\n", message)
}

func exitWithError(err error) {
	if *gui {
		desktop.ShowError(err.Error())
	} else {
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(1)
}

func waitForConfig(ctx context.Context, changed <-chan struct{}, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-changed:
		return false
	case <-timer.C:
		return true
	}
}

// randomInt returns a random integer between min and max (inclusive)
func randomInt(min, max int) int {
	return rand.Intn(max-min+1) + min
}

// randomFloat returns a random float64 between min and max
func randomFloat(min, max float64) float64 {
	return min + rand.Float64()*(max-min)
}

// randomBool returns true with the given probability percentage
func randomBool(probability int) bool {
	return rand.Intn(100) < probability
}
