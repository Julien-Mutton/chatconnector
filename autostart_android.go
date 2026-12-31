package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	_ "tailscale.com/feature/androidbin" // Android hides its network interfaces from programs; this works around it
)

const autostartNote = ""

// The Android app looks for this file when the phone starts (StartReceiver.java).
func autostartFile() (string, error) {
	dir, err := dataDir()
	return filepath.Join(dir, "autostart"), err
}

func autostartEnabled() bool {
	path, err := autostartFile()
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

func setAutostart(on bool, _ string) error {
	path, err := autostartFile()
	if err != nil {
		return err
	}
	if on {
		return os.WriteFile(path, nil, 0o600)
	}
	if err := os.Remove(path); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
