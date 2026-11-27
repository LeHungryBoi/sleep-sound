//go:build windows

package desktop

import (
	"context"
	"fmt"
	"os/exec"

	"github.com/getlantern/systray"
	"golang.org/x/sys/windows"
	"sleep-sound/config"
	"sleep-sound/eventlog"
)

func Run(cfg *config.Config, events *eventlog.Log, start func(context.Context, *config.Config, *eventlog.Log)) error {
	dashboard, err := startDashboard(events)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	systray.Run(func() {
		systray.SetIcon(trayIcon())
		systray.SetTooltip("Sleep Sound")
		openItem := systray.AddMenuItem("Open timeline and settings", "View recent sounds and startup settings")
		systray.AddSeparator()
		quitItem := systray.AddMenuItem("Quit Sleep Sound", "Stop sound scheduling and exit")
		go func() {
			start(ctx, cfg, events)
			systray.Quit()
		}()
		go func() {
			if err := openBrowser(dashboard.url); err != nil {
				ShowError(fmt.Sprintf("Unable to open dashboard: %v", err))
			}
			for {
				select {
				case <-openItem.ClickedCh:
					if err := openBrowser(dashboard.url); err != nil {
						ShowError(fmt.Sprintf("Unable to open dashboard: %v", err))
					}
				case <-quitItem.ClickedCh:
					systray.Quit()
					return
				case <-ctx.Done():
					return
				}
			}
		}()
	}, func() {
		cancel()
		if err := dashboard.close(); err != nil {
			ShowError(fmt.Sprintf("Unable to close dashboard: %v", err))
		}
	})
	cancel()
	return nil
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

func openBrowser(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Run()
}

func trayIcon() []byte {
	return makeTrayIcon()
}
