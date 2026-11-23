//go:build darwin

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var appSizeCache sync.Map // 경로 → 크기

// listPrograms: /Applications 와 ~/Applications 의 앱
func listPrograms() ([]Program, string, error) {
	var paths []string
	for _, dir := range []string{"/Applications", filepath.Join(homeDir, "Applications")} {
		ents, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range ents {
			p := filepath.Join(dir, e.Name())
			if strings.HasSuffix(e.Name(), ".app") {
				paths = append(paths, p)
			} else if e.IsDir() && e.Name() != "Utilities" {
				sub, _ := os.ReadDir(p)
				for _, s := range sub {
					if strings.HasSuffix(s.Name(), ".app") {
						paths = append(paths, filepath.Join(p, s.Name()))
					}
				}
			}
		}
	}
	var out []Program
	if len(paths) == 0 {
		return out, "", nil
	}
	args := []string{"-raw", "-name", "kMDItemCFBundleIdentifier", "-name", "kMDItemLastUsedDate", "-name", "kMDItemVersion"}
	vals := []string{}
	if b, err := exec.Command("mdls", append(args, paths...)...).Output(); err == nil {
		vals = strings.Split(string(b), "\x00")
	}
	get := func(i, k int) string {
		idx := i*3 + k
		if idx < len(vals) && vals[idx] != "(null)" {
			return strings.TrimSpace(vals[idx])
		}
		return ""
	}
	for i, p := range paths {
		pr := Program{ID: fmt.Sprintf("app:%d", i), Name: strings.TrimSuffix(filepath.Base(p), ".app"), Location: p, Kind: "app", NodeID: -1}
		pr.BundleID = get(i, 0)
		pr.Version = get(i, 2)
		if t, err := time.Parse("2006-01-02 15:04:05 -0700", get(i, 1)); err == nil {
			pr.LastUsed, pr.UsedKind = t.Unix(), "실행"
		}
		if strings.HasPrefix(pr.BundleID, "com.apple.") {
			pr.RemoveNote = "macOS 기본 앱은 지울 수 없습니다."
		} else {
			pr.CanRemove = true
		}
		out = append(out, pr)
	}
	return out, "앱을 제거하면 휴지통으로 옮겨지며, '정리 기록'에서 되돌릴 수 있습니다.", nil
}

// fillAppSizes: 분석 범위 밖에 있는 앱은 직접 크기를 잼 (결과는 기억해 둠)
func fillAppSizes(list []Program) {
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i := range list {
		if list[i].SizeFrom != "" {
			continue
		}
		if v, ok := appSizeCache.Load(list[i].Location); ok {
			list[i].Size, list[i].SizeFrom = v.(int64), "직접 계산"
			continue
		}
		wg.Add(1)
		go func(p *Program) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			sub := NewScanner(p.Location)
			sub.Run()
			p.Size, p.SizeFrom = sub.Root.Size, "직접 계산"
			appSizeCache.Store(p.Location, sub.Root.Size)
		}(&list[i])
	}
	wg.Wait()
}

func runUninstaller(cmd string) error { return fmt.Errorf("지원하지 않습니다") }

func leftoverRoots() []leftRoot {
	lib := filepath.Join(homeDir, "Library")
	return []leftRoot{
		{"Application Support", filepath.Join(lib, "Application Support")},
		{"Caches", filepath.Join(lib, "Caches")},
		{"Saved Application State", filepath.Join(lib, "Saved Application State")},
		{"Logs", filepath.Join(lib, "Logs")},
	}
}
