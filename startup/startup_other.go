//go:build !windows

package startup

import "errors"

func Enabled() (bool, error) {
	return false, nil
}

func SetEnabled(bool) error {
	return errors.New("automatic startup is only supported by the Windows desktop app")
}
