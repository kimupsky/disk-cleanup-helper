//go:build linux

package main

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func trashBase() string { return filepath.Join(homeDir, ".local/share/Trash") }

// trashPath: freedesktop 휴지통(~/.local/share/Trash)으로 옮김. 휴지통 안 위치를 돌려줌
func trashPath(p string) (string, error) {
	files, info := filepath.Join(trashBase(), "files"), filepath.Join(trashBase(), "info")
	if err := os.MkdirAll(files, 0o700); err == nil {
		_ = os.MkdirAll(info, 0o700)
		dst := uniqueIn(files, filepath.Base(p))
		name := filepath.Base(dst)
		segs := strings.Split(p, "/")
		for i, s := range segs {
			segs[i] = url.PathEscape(s)
		}
		ti := fmt.Sprintf("[Trash Info]\nPath=%s\nDeletionDate=%s\n", strings.Join(segs, "/"), time.Now().Format("2006-01-02T15:04:05"))
		if err := os.WriteFile(filepath.Join(info, name+".trashinfo"), []byte(ti), 0o600); err == nil {
			if err := os.Rename(p, dst); err == nil {
				return dst, nil
			}
			_ = os.Remove(filepath.Join(info, name+".trashinfo"))
		}
	}
	if out, err := exec.Command("gio", "trash", p).CombinedOutput(); err != nil {
		return "", fmt.Errorf("휴지통으로 옮기지 못했습니다: %s", strings.TrimSpace(string(out)))
	}
	return "", nil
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
	if err := os.Rename(ref, orig); err != nil {
		return fmt.Errorf("되돌리지 못했습니다: %v", err)
	}
	_ = os.Remove(filepath.Join(trashBase(), "info", filepath.Base(ref)+".trashinfo"))
	return nil
}

func trashSize() (int64, bool) {
	sub := NewScanner(filepath.Join(trashBase(), "files"))
	sub.Run()
	return sub.Root.Size, true
}

func emptyTrash() error {
	for _, d := range []string{"files", "info"} {
		ents, _ := os.ReadDir(filepath.Join(trashBase(), d))
		for _, e := range ents {
			if err := os.RemoveAll(filepath.Join(trashBase(), d, e.Name())); err != nil {
				return fmt.Errorf("휴지통을 비우지 못했습니다: %v", err)
			}
		}
	}
	return nil
}
