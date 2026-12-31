package main

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

const (
	autostartNote = "Starts when you log in to Windows."
	runKey        = `Software\Microsoft\Windows\CurrentVersion\Run`
)

// The entry has the app's old name, so that one made before version 1.5 can still be switched off.
func autostartEnabled() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	_, _, err = key.GetStringValue("whatsMCP")
	return err == nil
}

func setAutostart(on bool, exe string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if on {
		return key.SetStringValue("whatsMCP", `"`+exe+`" --background`)
	}
	if err := key.DeleteValue("whatsMCP"); !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
