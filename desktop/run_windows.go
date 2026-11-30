//go:build windows

package desktop

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"golang.org/x/sys/windows"
	"sleep-sound/config"
	"sleep-sound/eventlog"
	"sleep-sound/player"
	"sleep-sound/startup"
)

type nativeWindow struct {
	window         *walk.MainWindow
	timeline       *walk.CustomWidget
	scheduleStatus *walk.Label
	latest         *walk.Label
	eventList      *walk.TextEdit
	manualPlay     *walk.PushButton
	manualStatus   *walk.Label
	startupToggle  *walk.CheckBox
	startupStatus  *walk.Label
	settingsStatus *walk.Label
	alwaysPlay     *walk.CheckBox
	force          *walk.CheckBox
	debug          *walk.CheckBox
	verbose        *walk.CheckBox
	updateStatus   *walk.Label
	checkUpdateBtn *walk.PushButton
	updateBtn      *walk.PushButton
	buildCommit    string
	skipInitial    *walk.CheckBox
	audioplayer    *walk.CheckBox
	begin          *walk.LineEdit
	over           *walk.LineEdit
	probability    *walk.LineEdit
	silentMin      *walk.LineEdit
	silentMax      *walk.LineEdit
	rhythmicMin    *walk.LineEdit
	rhythmicMax    *walk.LineEdit
	settings       *config.Store
	events         *eventlog.Log
	timelineEvents []eventlog.Event
	updatingStart  bool
}

func Run(settings *config.Store, events *eventlog.Log, start func(context.Context, *config.Store, *eventlog.Log), buildCommit string) error {
	ui := &nativeWindow{settings: settings, events: events, buildCommit: buildCommit}
	if err := ui.create(); err != nil {
		return err
	}
	defer ui.window.Dispose()

	icon, err := walk.NewIconFromImage(makeTrayImage())
	if err != nil {
		return fmt.Errorf("create tray icon: %w", err)
	}
	defer icon.Dispose()

	notifyIcon, err := walk.NewNotifyIcon(ui.window)
	if err != nil {
		return fmt.Errorf("create tray icon: %w", err)
	}
	defer notifyIcon.Dispose()
	if err := notifyIcon.SetIcon(icon); err != nil {
		return fmt.Errorf("set tray icon: %w", err)
	}
	if err := notifyIcon.SetToolTip("Sleep Sound"); err != nil {
		return fmt.Errorf("set tray tooltip: %w", err)
	}
	if err := notifyIcon.SetVisible(true); err != nil {
		return fmt.Errorf("show tray icon: %w", err)
	}

	openAction := walk.NewAction()
	if err := openAction.SetText("Open Sleep Sound"); err != nil {
		return err
	}
	openAction.Triggered().Attach(ui.show)
	if err := notifyIcon.ContextMenu().Actions().Add(openAction); err != nil {
		return err
	}
	quitAction := walk.NewAction()
	if err := quitAction.SetText("Quit Sleep Sound"); err != nil {
		return err
	}
	quitAction.Triggered().Attach(func() { walk.App().Exit(0) })
	if err := notifyIcon.ContextMenu().Actions().Add(quitAction); err != nil {
		return err
	}
	notifyIcon.MouseDown().Attach(func(_, _ int, button walk.MouseButton) {
		if button == walk.LeftButton {
			ui.show()
		}
	})

	ui.refreshEvents()
	if err := ui.refreshStartupState(); err != nil {
		ui.startupStatus.SetText("Unable to read startup setting: " + err.Error())
		ui.showStartupError(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	go start(ctx, settings, events)
	go ui.refreshLoop(ctx)
	ui.checkForUpdates() // Check automatically at startup; the Activity tab also has a manual check.
	exitCode := ui.window.Run()
	cancel()
	if exitCode != 0 {
		return fmt.Errorf("desktop window exited with code %d", exitCode)
	}
	return nil
}

func (ui *nativeWindow) create() error {
	cfg, _ := ui.settings.Snapshot()
	window := declarative.MainWindow{
		AssignTo: &ui.window,
		Title:    "Sleep Sound",
		Size:     declarative.Size{Width: 820, Height: 730},
		MinSize:  declarative.Size{Width: 720, Height: 640},
		Layout:   declarative.VBox{MarginsZero: true},
		Children: []declarative.Widget{
			declarative.TabWidget{
				Pages: []declarative.TabPage{
					{
						Title:  "Activity",
						Layout: declarative.VBox{Margins: declarative.Margins{Left: 12, Top: 12, Right: 12, Bottom: 12}},
						Children: []declarative.Widget{
							declarative.Label{AssignTo: &ui.scheduleStatus, Text: "Schedule: checking..."},
							declarative.Label{AssignTo: &ui.latest, Text: "Last sound: none"},
							declarative.PushButton{
								AssignTo:  &ui.manualPlay,
								Text:      "Play a sound now",
								OnClicked: ui.playManual,
							},
							declarative.Label{
								AssignTo: &ui.manualStatus,
								Text:     "Manual playback is not added to the activity timeline.",
								MinSize:  declarative.Size{Width: 600, Height: 48},
								MaxSize:  declarative.Size{Width: 780, Height: 48},
							},
							declarative.Label{Text: "Timeline: green = active window · gray = outside · red = current time · yellow = sound"},
							declarative.CustomWidget{
								AssignTo:            &ui.timeline,
								MinSize:             declarative.Size{Width: 600, Height: 145},
								StretchFactor:       1,
								PaintPixels:         ui.paintTimeline,
								PaintMode:           declarative.PaintBuffered,
								InvalidatesOnResize: true,
							},
							declarative.Label{Text: "Updates"},
							declarative.Label{AssignTo: &ui.updateStatus, Text: "Current build: " + shortCommit(ui.buildCommit) + " — check GitHub for the latest main build.", MinSize: declarative.Size{Width: 600, Height: 32}},
							declarative.Composite{
								Layout: declarative.HBox{Spacing: 8},
								Children: []declarative.Widget{
									declarative.PushButton{AssignTo: &ui.checkUpdateBtn, Text: "Check for updates", OnClicked: ui.checkForUpdates},
									declarative.PushButton{AssignTo: &ui.updateBtn, Text: "Update now", Enabled: false, OnClicked: ui.updateNow},
								},
							},
							declarative.Label{Text: "Updates track every successful Windows build from the latest main commit."},
							declarative.Label{Text: "Recent sounds"},
							declarative.TextEdit{
								AssignTo:      &ui.eventList,
								ReadOnly:      true,
								MinSize:       declarative.Size{Width: 600, Height: 180},
								StretchFactor: 1,
							},
						},
					},
					{
						Title:  "Settings",
						Layout: declarative.VBox{Margins: declarative.Margins{Left: 12, Top: 12, Right: 12, Bottom: 12}, Spacing: 10},
						Children: []declarative.Widget{
							declarative.GroupBox{
								Title:  "Playback",
								Layout: declarative.VBox{Margins: declarative.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}},
								Children: []declarative.Widget{
									declarative.CheckBox{AssignTo: &ui.force, Text: "Ignore the configured time window (-f)", Checked: cfg.Force},
									declarative.CheckBox{AssignTo: &ui.debug, Text: "Debug interval: use 1–2 second waits (-i)", Checked: cfg.DebugInterval},
									declarative.CheckBox{AssignTo: &ui.verbose, Text: "Verbose logging (-v)", Checked: cfg.Verbose},
									declarative.CheckBox{AssignTo: &ui.alwaysPlay, Text: "Always play; ignore the probability chance (-p)", Checked: cfg.AlwaysPlay},
									declarative.CheckBox{AssignTo: &ui.skipInitial, Text: "Skip initial sound on startup (-w)", Checked: cfg.SkipInitialSound},
									declarative.CheckBox{AssignTo: &ui.audioplayer, Text: "Use exclusive audio output; bypass the app mixer (-ap)", Checked: cfg.UseAudioplayer},
								},
							},
							declarative.GroupBox{
								Title:  "Schedule and intervals",
								Layout: declarative.Grid{Columns: 2, Margins: declarative.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}},
								Children: []declarative.Widget{
									declarative.Label{Text: "Start time (-b, HHMM)"},
									declarative.LineEdit{AssignTo: &ui.begin, Text: cfg.TimeBegin},
									declarative.Label{Text: "End time (-o, HHMM)"},
									declarative.LineEdit{AssignTo: &ui.over, Text: cfg.TimeOver},
									declarative.Label{Text: "Probability (0–100%)"},
									declarative.LineEdit{AssignTo: &ui.probability, Text: fmt.Sprint(cfg.Possibility)},
									declarative.Label{Text: "Minimum silent seconds (-smin)"},
									declarative.LineEdit{AssignTo: &ui.silentMin, Text: fmt.Sprint(cfg.SilentIntervalMin)},
									declarative.Label{Text: "Maximum silent seconds (-smax)"},
									declarative.LineEdit{AssignTo: &ui.silentMax, Text: fmt.Sprint(cfg.SilentIntervalMax)},
									declarative.Label{Text: "Minimum rhythmic pause seconds (-rmin)"},
									declarative.LineEdit{AssignTo: &ui.rhythmicMin, Text: fmt.Sprint(cfg.RythmicPauseMin)},
									declarative.Label{Text: "Maximum rhythmic pause seconds (-rmax)"},
									declarative.LineEdit{AssignTo: &ui.rhythmicMax, Text: fmt.Sprint(cfg.RythmicPauseMax)},
								},
							},
							declarative.GroupBox{
								Title:  "Windows sign-in",
								Layout: declarative.VBox{Margins: declarative.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}},
								Children: []declarative.Widget{
									declarative.CheckBox{AssignTo: &ui.startupToggle, Text: "Start Sleep Sound when I sign in (current user)"},
									declarative.Label{
										AssignTo: &ui.startupStatus,
										Text:     "Checking actual startup setting",
										MinSize:  declarative.Size{Width: 600, Height: 48},
										MaxSize:  declarative.Size{Width: 780, Height: 48},
									},
								},
							},
							declarative.PushButton{Text: "Save settings", OnClicked: ui.saveSettings},
							declarative.Label{
								AssignTo: &ui.settingsStatus,
								Text:     "Changes are saved to this user account.",
								MinSize:  declarative.Size{Width: 600, Height: 48},
								MaxSize:  declarative.Size{Width: 780, Height: 48},
							},
						},
					},
				},
			},
		},
	}
	if err := window.Create(); err != nil {
		return fmt.Errorf("create desktop window: %w", err)
	}
	ui.window.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if reason == walk.CloseReasonUser {
			*canceled = true
			ui.window.Hide()
		}
	})
	ui.startupToggle.CheckedChanged().Attach(ui.toggleStartup)
	return nil
}

func (ui *nativeWindow) show() {
	ui.window.Show()
	if err := ui.window.BringToTop(); err != nil {
		walk.MsgBox(ui.window, "Sleep Sound", fmt.Sprintf("Unable to focus the window: %v", err), walk.MsgBoxIconError)
	}
}

func (ui *nativeWindow) saveSettings() {
	current, _ := ui.settings.Snapshot()
	next := current
	next.Force = ui.force.Checked()
	next.DebugInterval = ui.debug.Checked()
	next.Verbose = ui.verbose.Checked()
	next.AlwaysPlay = ui.alwaysPlay.Checked()
	next.SkipInitialSound = ui.skipInitial.Checked()
	next.UseAudioplayer = ui.audioplayer.Checked()
	next.TimeBegin = ui.begin.Text()
	next.TimeOver = ui.over.Text()

	var err error
	if next.Possibility, err = strconv.Atoi(ui.probability.Text()); err != nil {
		ui.showSettingsError("Probability must be a whole number from 0 to 100.")
		return
	}
	if next.SilentIntervalMin, err = strconv.Atoi(ui.silentMin.Text()); err != nil {
		ui.showSettingsError("Minimum silent seconds must be a whole number.")
		return
	}
	if next.SilentIntervalMax, err = strconv.Atoi(ui.silentMax.Text()); err != nil {
		ui.showSettingsError("Maximum silent seconds must be a whole number.")
		return
	}
	if next.RythmicPauseMin, err = strconv.ParseFloat(ui.rhythmicMin.Text(), 64); err != nil {
		ui.showSettingsError("Minimum rhythmic pause must be a number.")
		return
	}
	if next.RythmicPauseMax, err = strconv.ParseFloat(ui.rhythmicMax.Text(), 64); err != nil {
		ui.showSettingsError("Maximum rhythmic pause must be a number.")
		return
	}
	if err := next.Validate(); err != nil {
		ui.showSettingsError(err.Error())
		return
	}
	if err := config.SaveUserSettings(next); err != nil {
		ui.showSettingsError(err.Error())
		return
	}
	ui.settings.Update(next)
	ui.refreshEvents()
	ui.settingsStatus.SetText("Saved. Scheduler settings (including the time-window mode) apply immediately; no restart required. Startup sound applies next launch.")
}

func (ui *nativeWindow) showSettingsError(message string) {
	ui.settingsStatus.SetText("Not saved: " + message)
}

func (ui *nativeWindow) playManual() {
	cfg, _ := ui.settings.Snapshot()
	ui.manualPlay.SetEnabled(false)
	ui.manualStatus.SetText("Selecting and playing a random sound...")

	go func() {
		audioFile, err := player.GetRandomAudioFile(cfg.MusicDir, cfg.UseAudioplayer)
		if err == nil {
			err = player.NewSoundPlayer(cfg.UseAudioplayer).PlaySound(audioFile)
		}
		ui.window.Synchronize(func() {
			ui.manualPlay.SetEnabled(true)
			if err != nil {
				ui.manualStatus.SetText("Manual playback failed: " + err.Error())
				return
			}
			ui.manualStatus.SetText(fmt.Sprintf("Played %s manually. Not added to the timeline.", filepath.Base(audioFile)))
		})
	}()
}

func (ui *nativeWindow) refreshStartupState() error {
	enabled, err := startup.Enabled()
	if err != nil {
		return err
	}
	ui.updatingStart = true
	ui.startupToggle.SetChecked(enabled)
	ui.updatingStart = false
	if enabled {
		ui.startupStatus.SetText("Enabled for this executable in the current user's Run registry key.")
	} else {
		ui.startupStatus.SetText("Not enabled for this executable in the current user's Run registry key.")
	}
	return nil
}

func (ui *nativeWindow) toggleStartup() {
	if ui.updatingStart {
		return
	}
	requested := ui.startupToggle.Checked()
	if err := startup.SetEnabled(requested); err != nil {
		ui.showStartupError(fmt.Errorf("unable to update startup setting: %w", err))
		if refreshErr := ui.refreshStartupState(); refreshErr != nil {
			ui.showStartupError(refreshErr)
		}
		return
	}
	actual, err := startup.Enabled()
	if err != nil {
		ui.showStartupError(fmt.Errorf("unable to verify startup setting: %w", err))
		if refreshErr := ui.refreshStartupState(); refreshErr != nil {
			ui.showStartupError(refreshErr)
		}
		return
	}
	if actual != requested {
		ui.showStartupError(fmt.Errorf("the startup registry value does not match the requested state"))
	}
	if err := ui.refreshStartupState(); err != nil {
		ui.showStartupError(err)
	}
}

func (ui *nativeWindow) refreshLoop(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	updateTicker := time.NewTicker(6 * time.Hour)
	defer updateTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ui.window.Synchronize(ui.refreshEvents)
		case <-updateTicker.C:
			ui.window.Synchronize(ui.checkForUpdates)
		}
	}
}

func (ui *nativeWindow) refreshEvents() {
	now := time.Now()
	since := now.Add(-24 * time.Hour)
	cfg, _ := ui.settings.Snapshot()
	if cfg.Force {
		ui.scheduleStatus.SetText(fmt.Sprintf("Schedule: 24/7 — time window ignored; random interval %d–%d sec", cfg.SilentIntervalMin, cfg.SilentIntervalMax))
	} else if scheduleActiveAt(now, cfg) {
		ui.scheduleStatus.SetText(fmt.Sprintf("Schedule: ACTIVE NOW — window %s–%s", formatClock(cfg.TimeBegin), formatClock(cfg.TimeOver)))
	} else {
		ui.scheduleStatus.SetText(fmt.Sprintf("Schedule: OUTSIDE WINDOW — playback resumes at %s", formatClock(cfg.TimeBegin)))
	}
	ui.timelineEvents = ui.events.Recent(since)
	if err := ui.timeline.Invalidate(); err != nil {
		ui.settingsStatus.SetText(fmt.Sprintf("Timeline refresh failed: %v", err))
	}
	if len(ui.timelineEvents) == 0 {
		ui.latest.SetText("No sounds in the last 24 hours")
		ui.eventList.SetText("")
		return
	}
	last := ui.timelineEvents[len(ui.timelineEvents)-1]
	ui.latest.SetText(fmt.Sprintf("Last sound: %s at %s", last.Sound, last.At.Local().Format("15:04:05")))
	start := len(ui.timelineEvents) - 1
	end := start - 11
	if end < 0 {
		end = 0
	}
	var lines []string
	for i := start; i >= end; i-- {
		event := ui.timelineEvents[i]
		lines = append(lines, fmt.Sprintf("%s   %s", event.At.Local().Format("2006-01-02 15:04:05"), event.Sound))
	}
	ui.eventList.SetText(strings.Join(lines, "\r\n"))
}

func (ui *nativeWindow) paintTimeline(canvas *walk.Canvas, _ walk.Rectangle) error {
	bounds := ui.timeline.ClientBoundsPixels()
	background, err := walk.NewSolidColorBrush(walk.RGB(250, 251, 253))
	if err != nil {
		return err
	}
	defer background.Dispose()
	if err := canvas.FillRectanglePixels(background, bounds); err != nil {
		return err
	}

	axisPen, err := walk.NewCosmeticPen(walk.PenSolid, walk.RGB(160, 168, 180))
	if err != nil {
		return err
	}
	defer axisPen.Dispose()
	markerPen, err := walk.NewCosmeticPen(walk.PenSolid, walk.RGB(245, 190, 45))
	if err != nil {
		return err
	}
	defer markerPen.Dispose()
	markerBrush, err := walk.NewSolidColorBrush(walk.RGB(245, 190, 45))
	if err != nil {
		return err
	}
	defer markerBrush.Dispose()
	activeBrush, err := walk.NewSolidColorBrush(walk.RGB(218, 239, 225))
	if err != nil {
		return err
	}
	defer activeBrush.Dispose()
	inactiveBrush, err := walk.NewSolidColorBrush(walk.RGB(238, 240, 243))
	if err != nil {
		return err
	}
	defer inactiveBrush.Dispose()
	nowBrush, err := walk.NewSolidColorBrush(walk.RGB(220, 65, 65))
	if err != nil {
		return err
	}
	defer nowBrush.Dispose()
	nowPen, err := walk.NewGeometricPen(walk.PenSolid, 2, nowBrush)
	if err != nil {
		return err
	}
	defer nowPen.Dispose()
	font, err := walk.NewFont("Segoe UI", 9, 0)
	if err != nil {
		return err
	}
	defer font.Dispose()

	left, right, axisY := 42, bounds.Width-18, bounds.Height/2
	if right <= left {
		return nil
	}

	now := time.Now()
	start := now.Add(-24 * time.Hour)
	cfg, _ := ui.settings.Snapshot()
	const daySeconds = 24 * 60 * 60
	plotWidth := right - left
	bandTop, bandBottom := axisY-20, axisY+20

	// Paint the configured active/inactive schedule as contiguous time bands.
	// Sampling at one-minute resolution keeps midnight-crossing windows clear.
	for minute := 0; minute < 24*60; {
		active := cfg.Force || scheduleActiveAt(start.Add(time.Duration(minute)*time.Minute), cfg)
		runStart := minute
		for minute < 24*60 {
			nextActive := cfg.Force || scheduleActiveAt(start.Add(time.Duration(minute)*time.Minute), cfg)
			if nextActive != active {
				break
			}
			minute++
		}
		x1 := left + plotWidth*runStart/(24*60)
		x2 := left + plotWidth*minute/(24*60)
		if x2 <= x1 {
			x2 = x1 + 1
		}
		brush := inactiveBrush
		if active {
			brush = activeBrush
		}
		if err := canvas.FillRectanglePixels(brush, walk.Rectangle{X: x1, Y: bandTop, Width: x2 - x1, Height: bandBottom - bandTop}); err != nil {
			return err
		}
	}

	textColor := walk.RGB(90, 98, 110)
	for hour := 0; hour <= 24; hour += 3 {
		x := left + plotWidth*hour/24
		if err := canvas.DrawLinePixels(axisPen, walk.Point{X: x, Y: axisY - 5}, walk.Point{X: x, Y: axisY + 5}); err != nil {
			return err
		}
		label := start.Add(time.Duration(hour) * time.Hour).Format("15:04")
		if err := canvas.DrawTextPixels(label, font, textColor, walk.Rectangle{X: x - 24, Y: axisY + 25, Width: 48, Height: 20}, walk.TextCenter|walk.TextSingleLine); err != nil {
			return err
		}
	}

	for _, event := range ui.timelineEvents {
		if event.At.Before(start) || event.At.After(now) {
			continue
		}
		x := left + int(float64(plotWidth)*event.At.Sub(start).Seconds()/daySeconds)
		if err := canvas.DrawLinePixels(markerPen, walk.Point{X: x, Y: axisY - 28}, walk.Point{X: x, Y: axisY + 1}); err != nil {
			return err
		}
		if err := canvas.FillEllipse(markerBrush, walk.Rectangle{X: x - 3, Y: axisY - 3, Width: 6, Height: 6}); err != nil {
			return err
		}
	}

	// The red vertical marker tracks the current time on the rolling 24-hour axis.
	nowX := right - 1
	if err := canvas.DrawLinePixels(nowPen, walk.Point{X: nowX, Y: axisY - 42}, walk.Point{X: nowX, Y: axisY + 22}); err != nil {
		return err
	}
	if err := canvas.DrawTextPixels("NOW", font, walk.RGB(220, 65, 65), walk.Rectangle{X: nowX - 36, Y: axisY - 58, Width: 36, Height: 14}, walk.TextRight|walk.TextSingleLine); err != nil {
		return err
	}
	return nil
}

func formatClock(value string) string {
	if len(value) == 4 {
		return value[:2] + ":" + value[2:]
	}
	return value
}

// scheduleActiveAt mirrors timeutil.IsBoomingTime's strict/inclusive boundary
// behavior, but evaluates a supplied timestamp so the historical timeline can
// render the same configured window across the full 24-hour range.
func scheduleActiveAt(at time.Time, cfg config.Config) bool {
	begin := clockMinutes(cfg.TimeBegin)
	over := clockMinutes(cfg.TimeOver)
	current := at.Hour()*60 + at.Minute()

	if begin < over {
		return current > begin && current < over
	}
	if begin > over {
		return !(current > over && current < begin)
	}
	return true
}

func clockMinutes(value string) int {
	if len(value) != 4 {
		return 0
	}
	hour, errHour := strconv.Atoi(value[:2])
	minute, errMinute := strconv.Atoi(value[2:])
	if errHour != nil || errMinute != nil {
		return 0
	}
	return hour*60 + minute
}

func ShowError(message string) {
	text, err := windows.UTF16PtrFromString(message)
	if err != nil {
		return
	}
	title, err := windows.UTF16PtrFromString("Sleep Sound")
	if err != nil {
		return
	}
	if _, err := windows.MessageBox(0, text, title, windows.MB_OK|windows.MB_ICONERROR); err != nil {
		println("Sleep Sound error:", err.Error())
	}
}

func (ui *nativeWindow) showStartupError(err error) {
	ui.startupStatus.SetText("Startup setting error: " + err.Error())
}
