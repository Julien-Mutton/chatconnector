//go:build !android

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const autostartNote = ""

func unitPath() (string, error) {
	dir, err := os.UserConfigDir()
	return filepath.Join(dir, "systemd", "user", "whatsmcp.service"), err
}

// The entry has the app's old name, so that one made before version 1.5 can still be switched off.
func autostartEnabled() bool {
	path, err := unitPath()
	if err != nil {
		return false
	}
	_, err = os.Lstat(filepath.Join(filepath.Dir(path), "default.target.wants", "whatsmcp.service"))
	return err == nil
}

func setAutostart(on bool, exe string) error {
	path, err := unitPath()
	if err != nil {
		return err
	}
	if !on {
		return systemctl("disable", "whatsmcp.service")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	quoted := `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`, `$`, `$$`).Replace(exe) + `"`
	unit := "[Unit]\nDescription=ChatConnector\n\n[Service]\nExecStart=" + quoted + " --background\nRestart=on-failure\n\n[Install]\nWantedBy=default.target\n"
	if err := os.WriteFile(path, []byte(unit), 0o644); err != nil {
		return err
	}
	if err := systemctl("daemon-reload"); err != nil {
		return err
	}
	if err := systemctl("enable", "whatsmcp.service"); err != nil {
		return err
	}
	if out, err := exec.Command("loginctl", "enable-linger").CombinedOutput(); err != nil {
		return fmt.Errorf("It will start when you log in, but this system did not allow starting earlier: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func systemctl(args ...string) error {
	out, err := exec.Command("systemctl", append([]string{"--user"}, args...)...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return nil
}
