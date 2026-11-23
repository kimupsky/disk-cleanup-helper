//go:build linux

package main

import (
	"os/exec"
	"path/filepath"
	"strings"
)

type Loc struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

func quickLocations() []Loc {
	return []Loc{{"내 사용자 폴더", homeDir}, {"디스크 전체 ( / )", "/"}}
}

func openPath(path string, reveal bool) error {
	if reveal {
		path = filepath.Dir(path)
	}
	return exec.Command("xdg-open", path).Start()
}

func browseFolder(initial string) (string, bool, error) {
	if _, err := exec.LookPath("zenity"); err != nil {
		return "", false, err
	}
	out, err := exec.Command("zenity", "--file-selection", "--directory", "--filename="+initial+"/",
		"--title=분석할 폴더를 고르세요").Output()
	if err != nil {
		return "", true, nil
	}
	return strings.TrimSpace(string(out)), false, nil
}

func launchWindow(url string) (*exec.Cmd, error) {
	profile := filepath.Join(homeDir, ".config/DiskCleanupHelper/window")
	for _, b := range []string{"google-chrome", "chromium", "chromium-browser", "microsoft-edge", "brave-browser"} {
		if p, err := exec.LookPath(b); err == nil {
			cmd := exec.Command(p, "--app="+url, "--user-data-dir="+profile, "--no-first-run",
				"--no-default-browser-check", "--window-size=1440,900", "--disable-extensions", "--disable-features=Translate")
			if err := cmd.Start(); err == nil {
				return cmd, nil
			}
		}
	}
	return nil, exec.Command("xdg-open", url).Start()
}
