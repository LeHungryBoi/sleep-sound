//go:build windows

package startup

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	valueName  = "SleepSound"
)

func Enabled() (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		if err == registry.ErrNotExist {
			return false, nil
		}
		return false, fmt.Errorf("open startup registry key: %w", err)
	}
	defer key.Close()

	command, _, err := key.GetStringValue(valueName)
	if err != nil {
		if err == registry.ErrNotExist {
			return false, nil
		}
		return false, fmt.Errorf("read startup registry value: %w", err)
	}
	expected, err := launchCommand()
	if err != nil {
		return false, err
	}
	return strings.EqualFold(strings.TrimSpace(command), expected), nil
}

func SetEnabled(enabled bool) error {
	if !enabled {
		key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
		if err != nil {
			if err == registry.ErrNotExist {
				return nil
			}
			return fmt.Errorf("open startup registry key: %w", err)
		}
		defer key.Close()
		if err := key.DeleteValue(valueName); err != nil && err != registry.ErrNotExist {
			return fmt.Errorf("remove startup registry value: %w", err)
		}
		return nil
	}

	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("create startup registry key: %w", err)
	}
	defer key.Close()
	command, err := launchCommand()
	if err != nil {
		return err
	}
	if err := key.SetStringValue(valueName, command); err != nil {
		return fmt.Errorf("write startup registry value: %w", err)
	}
	return nil
}

func launchCommand() (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve application path: %w", err)
	}
	executable, err = filepath.Abs(executable)
	if err != nil {
		return "", fmt.Errorf("make application path absolute: %w", err)
	}
	return `"` + executable + `" -gui`, nil
}
