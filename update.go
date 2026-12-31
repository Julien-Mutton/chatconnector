package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/semver"
)

const (
	releasesURL   = "https://api.github.com/repos/Julien-Mutton/chatconnector/releases/latest"
	maxUpdateSize = 300 << 20
)

// version is set by the release build. A build without one never offers updates.
var version = "dev"

type release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

type updater struct {
	mu     sync.Mutex
	latest release
	err    string
}

type updateState struct {
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	Error     string `json:"error"`
	Download  string `json:"download"`
}

func (u *updater) get() updateState {
	u.mu.Lock()
	defer u.mu.Unlock()
	state := updateState{Latest: u.latest.Tag, Available: newer(u.latest.Tag, version), Error: u.err}
	for _, asset := range u.latest.Assets {
		if asset.Name == assetName() {
			state.Download = asset.URL
		}
	}
	return state
}

func newer(latest, current string) bool {
	return semver.IsValid(latest) && semver.IsValid(current) && semver.Compare(latest, current) > 0
}

func (u *updater) check(ctx context.Context) error {
	found, err := fetchRelease(ctx, releasesURL)
	u.mu.Lock()
	defer u.mu.Unlock()
	if err != nil {
		u.err = err.Error()
		return err
	}
	u.latest, u.err = found, ""
	return nil
}

func fetchRelease(ctx context.Context, from string) (r release, err error) {
	body, err := download(ctx, from, 1<<20)
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(body, &r)
}

func download(ctx context.Context, from string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, errors.New("No public release was found on GitHub.")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err == nil && int64(len(body)) > limit {
		err = errors.New("the download is larger than expected")
	}
	return body, err
}

// assetName is the bare program for this system; release.yml publishes the same names.
func assetName() string {
	switch runtime.GOOS {
	case "windows":
		return "ChatConnector-windows.exe"
	case "darwin":
		return "ChatConnector-macos"
	case "android":
		return "ChatConnector-android.apk"
	}
	return "ChatConnector-linux-" + runtime.GOARCH
}

// install replaces the program file. The caller restarts the program afterwards.
func (u *updater) install(ctx context.Context, exe string) error {
	if !u.get().Available {
		return errors.New("There is no newer version.")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	u.mu.Lock()
	r := u.latest
	u.mu.Unlock()
	for _, asset := range r.Assets {
		if asset.Name != assetName() {
			continue
		}
		body, err := download(ctx, asset.URL, maxUpdateSize)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		if want, ok := strings.CutPrefix(asset.Digest, "sha256:"); !ok || want != hex.EncodeToString(sum[:]) {
			return errors.New("The download does not match the checksum GitHub published. Nothing was changed.")
		}
		return replaceFile(exe, body)
	}
	return fmt.Errorf("Version %s has no download for this system.", r.Tag)
}

// replaceFile renames the old program away first: Windows cannot overwrite a running one.
func replaceFile(path string, body []byte) error {
	if err := os.WriteFile(path+".new", body, 0o755); err != nil {
		return fmt.Errorf("Cannot write next to the program (%w). Move it to a folder you own and try again.", err)
	}
	if err := os.Remove(path + ".old"); err != nil && !os.IsNotExist(err) {
		slog.Warn("old version not removed", "err", err)
	}
	if err := os.Rename(path, path+".old"); err != nil {
		return err
	}
	if err := os.Rename(path+".new", path); err != nil {
		return errors.Join(err, os.Rename(path+".old", path))
	}
	return nil
}
