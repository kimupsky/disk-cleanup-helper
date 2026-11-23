//go:build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func asEsc(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) }

// trashPath: 휴지통(~/.Trash)으로 옮김. 안 되면 Finder 에게 맡김(다른 디스크 등). 휴지통 안 위치를 돌려줌
func trashPath(p string) (string, error) {
	trash := filepath.Join(homeDir, ".Trash")
	dst := uniqueIn(trash, filepath.Base(p))
	if err := os.Rename(p, dst); err == nil {
		return dst, nil
	}
	out, err := exec.Command("osascript", "-e",
		`POSIX path of ((tell application "Finder" to delete (POSIX file "`+asEsc(p)+`" as alias)) as alias)`).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "-1743") {
			return "", fmt.Errorf("Finder 제어 권한이 없습니다. [시스템 설정 → 개인정보 보호 및 보안 → 자동화]에서 허용해 주세요")
		}
		return "", fmt.Errorf("휴지통으로 옮기지 못했습니다: %s", msg)
	}
	return strings.TrimRight(strings.TrimSpace(string(out)), "/"), nil
}

func trashName() string { return "휴지통" }

func resolveRefs(paths []string, refs []string, since time.Time) {}

func refExists(ref string) bool {
	_, err := os.Lstat(ref)
	return err == nil
}

func restoreRef(ref, orig string) error {
	if _, err := os.Lstat(orig); err == nil {
		return fmt.Errorf("원래 위치에 같은 이름이 이미 있습니다: %s", filepath.Base(orig))
	}
	if err := os.MkdirAll(filepath.Dir(orig), 0o755); err != nil {
		return fmt.Errorf("원래 폴더를 만들 수 없습니다: %v", err)
	}
	if err := os.Rename(ref, orig); err == nil {
		return nil
	}
	// 다른 디스크의 휴지통 등: Finder 로 옮긴 뒤 이름 맞추기
	out, err := exec.Command("osascript", "-e",
		`tell application "Finder" to move (POSIX file "`+asEsc(ref)+`" as alias) to (POSIX file "`+asEsc(filepath.Dir(orig))+`" as alias)`).CombinedOutput()
	if err != nil {
		return fmt.Errorf("되돌리지 못했습니다: %s", strings.TrimSpace(string(out)))
	}
	moved := filepath.Join(filepath.Dir(orig), filepath.Base(ref))
	if moved != orig {
		_ = os.Rename(moved, orig)
	}
	return nil
}

func trashSize() (int64, bool) {
	sub := NewScanner(filepath.Join(homeDir, ".Trash"))
	sub.Run()
	if sub.Root.Errs > 0 && sub.Root.Size == 0 {
		return 0, false
	}
	return sub.Root.Size, true
}

func emptyTrash() error {
	out, err := exec.Command("osascript", "-e", `tell application "Finder" to empty trash`).CombinedOutput()
	if err != nil {
		return fmt.Errorf("휴지통을 비우지 못했습니다: %s", strings.TrimSpace(string(out)))
	}
	return nil
}
