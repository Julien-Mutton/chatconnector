package main

import (
	"fmt"
	"os/exec"
)

// notifyUser shows a notification. macOS offers no click action to a program without a paid signature.
func notifyUser(text, _ string, _ func()) error {
	script := "on run argv\ndisplay notification (item 1 of argv) with title \"ChatConnector\"\nend run"
	if out, err := exec.Command("osascript", "-e", script, text).CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	return nil
}
