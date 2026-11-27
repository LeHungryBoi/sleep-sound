//go:build !windows

package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"

	"sleep-sound/config"
	"sleep-sound/eventlog"
)

func ShowError(message string) {
	fmt.Fprintln(os.Stderr, message)
}

func Run(*config.Config, *eventlog.Log, func(context.Context, *config.Config, *eventlog.Log)) error {
	return errors.New("the desktop tray app is available on Windows; use the command-line mode on this platform")
}
