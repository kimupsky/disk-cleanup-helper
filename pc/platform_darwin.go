//go:build darwin

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type Loc struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

func quickLocations() []Loc {
	return []Loc{{"내 사용자 폴더", homeDir}, {"Mac 전체 ( / )", "/"}, {"응용 프로그램", "/Applications"}}
}

func openPath(path string, reveal bool) error {
	if reveal {
		return exec.Command("open", "-R", path).Start()
	}
	return exec.Command("open", path).Start()
}

func browseFolder(initial string) (string, bool, error) {
	script := `POSIX path of (choose folder with prompt "분석할 폴더를 고르세요")`
	if initial != "" {
		esc := strings.ReplaceAll(strings.ReplaceAll(initial, `\`, `\\`), `"`, `\"`)
		script = `POSIX path of (choose folder with prompt "분석할 폴더를 고르세요" default location POSIX file "` + esc + `")`
	}
	out, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		return "", true, nil // 취소
	}
	p := strings.TrimSpace(string(out))
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	return p, false, nil
}

func launchWindow(url string) (*exec.Cmd, error) {
	apps := []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
		"/Applications/Whale.app/Contents/MacOS/Whale",
		"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		filepath.Join(homeDir, "Applications/Google Chrome.app/Contents/MacOS/Google Chrome"),
	}
	profile := filepath.Join(homeDir, "Library/Application Support/DiskCleanupHelper/window")
	for _, a := range apps {
		if st, err := os.Stat(a); err == nil && !st.IsDir() {
			cmd := exec.Command(a, "--app="+url, "--user-data-dir="+profile, "--no-first-run",
				"--no-default-browser-check", "--window-size=1440,900", "--disable-extensions", "--disable-features=Translate")
			if err := cmd.Start(); err == nil {
				return cmd, nil
			}
		}
	}
	return nil, exec.Command("open", url).Start()
}
