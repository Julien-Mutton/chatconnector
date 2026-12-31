//go:build !windows

package main

import (
	"os"
	"os/exec"
	"runtime"

	"golang.org/x/sys/unix"
)

func freeDisk(dir string) (uint64, error) {
	var fs unix.Statfs_t
	err := unix.Statfs(dir, &fs)
	return uint64(fs.Bavail) * uint64(fs.Bsize), err
}

func hideWindow(*exec.Cmd) {} // only Windows opens one

// openWindow prefers a Chromium browser, which can show a page as an app window.
func openWindow(url string) error {
	if runtime.GOOS == "darwin" {
		for _, app := range []string{"Google Chrome", "Microsoft Edge", "Brave Browser", "Chromium"} {
			if _, err := os.Stat("/Applications/" + app + ".app"); err == nil {
				return exec.Command("open", "-na", app, "--args", "--app="+url).Start()
			}
		}
		return exec.Command("open", url).Start()
	}
	for _, browser := range []string{"google-chrome-stable", "google-chrome", "chromium", "chromium-browser", "brave", "brave-browser", "microsoft-edge-stable", "vivaldi-stable"} {
		if path, err := exec.LookPath(browser); err == nil {
			if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
				// Started before the owner logged in: systemd knows the screen by now, this process does not.
				return exec.Command("systemd-run", "--user", "--collect", path, "--app="+url).Run()
			}
			return exec.Command(path, "--app="+url).Start()
		}
	}
	return exec.Command("xdg-open", url).Start()
}
