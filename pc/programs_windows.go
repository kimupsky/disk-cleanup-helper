//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

func readPrefetch() map[string]int64 {
	dir := filepath.Join(os.Getenv("SystemRoot"), "Prefetch")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	m := map[string]int64{}
	for _, e := range ents {
		name := strings.ToUpper(e.Name())
		if !strings.HasSuffix(name, ".PF") {
			continue
		}
		i := strings.LastIndexByte(name, '-')
		if i <= 0 {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		exe := name[:i]
		if t := info.ModTime().Unix(); t > m[exe] {
			m[exe] = t
		}
	}
	return m
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// 설치 위치가 비어 있으면 아이콘·제거 프로그램 경로에서 추정
func guessLocation(icon, uninst string) string {
	for _, cand := range []string{icon, uninst} {
		if cand == "" {
			continue
		}
		exe, _ := splitCommand(cand)
		exe = strings.Trim(exe, `"`)
		if i := strings.LastIndex(exe, ","); i > 0 && !strings.Contains(exe[i:], `\`) {
			exe = exe[:i]
		}
		low := strings.ToLower(exe)
		if !strings.HasSuffix(low, ".exe") || strings.Contains(low, `\windows\`) || strings.Contains(low, "package cache") ||
			strings.Contains(low, `\installer\`) || strings.HasSuffix(low, "msiexec.exe") {
			continue
		}
		d := filepath.Dir(exe)
		if dirExists(d) && !protectedPath(d) {
			return d
		}
	}
	return ""
}

func exeNames(dir string) []string {
	var out []string
	var walk func(d string, depth int)
	walk = func(d string, depth int) {
		ents, err := os.ReadDir(d)
		if err != nil {
			return
		}
		for _, e := range ents {
			if len(out) > 60 {
				return
			}
			if e.IsDir() && depth < 2 {
				walk(filepath.Join(d, e.Name()), depth+1)
			} else if strings.HasSuffix(strings.ToLower(e.Name()), ".exe") {
				out = append(out, strings.ToUpper(e.Name()))
			}
		}
	}
	walk(dir, 0)
	return out
}

// listPrograms: 레지스트리의 '설치된 앱' 목록 (설정 → 앱 과 같은 출처)
func listPrograms() ([]Program, string, error) {
	type src struct {
		root registry.Key
		view uint32
	}
	const path = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
	srcs := []src{{registry.LOCAL_MACHINE, registry.WOW64_64KEY}, {registry.LOCAL_MACHINE, registry.WOW64_32KEY}, {registry.CURRENT_USER, 0}}
	seen := map[string]bool{}
	var out []Program
	for si, sr := range srcs {
		k, err := registry.OpenKey(sr.root, path, registry.READ|sr.view)
		if err != nil {
			continue
		}
		names, _ := k.ReadSubKeyNames(-1)
		for _, name := range names {
			sk, err := registry.OpenKey(k, name, registry.QUERY_VALUE|sr.view)
			if err != nil {
				continue
			}
			str := func(n string) string { v, _, _ := sk.GetStringValue(n); return strings.TrimSpace(v) }
			num := func(n string) uint64 { v, _, _ := sk.GetIntegerValue(n); return v }
			disp := str("DisplayName")
			if disp == "" || num("SystemComponent") == 1 || str("ParentKeyName") != "" {
				sk.Close()
				continue
			}
			switch strings.ToLower(str("ReleaseType")) {
			case "update", "hotfix", "security update", "servicepack":
				sk.Close()
				continue
			}
			ver := str("DisplayVersion")
			key := strings.ToLower(disp + "|" + ver)
			if seen[key] {
				sk.Close()
				continue
			}
			seen[key] = true
			p := Program{ID: fmt.Sprintf("%d:%s", si, name), Name: disp, Version: ver, Publisher: str("Publisher"), Kind: "win", NodeID: -1}
			loc := strings.Trim(str("InstallLocation"), `"`)
			if loc != "" && dirExists(loc) && !protectedPath(loc) {
				p.Location = filepath.Clean(loc)
			} else {
				p.Location = guessLocation(str("DisplayIcon"), str("UninstallString"))
			}
			if d := str("InstallDate"); len(d) == 8 {
				p.InstallDate = d[:4] + "-" + d[4:6] + "-" + d[6:]
			}
			if kb := num("EstimatedSize"); kb > 0 {
				p.Size, p.SizeFrom = int64(kb)*1024, "설치 정보"
			}
			p.uninstall = str("UninstallString")
			if p.uninstall == "" {
				p.uninstall = str("QuietUninstallString")
			}
			if p.uninstall == "" || num("NoRemove") == 1 {
				p.RemoveNote = "이 프로그램은 제거 기능을 제공하지 않습니다. [설정 → 앱]에서 확인하세요."
			} else {
				p.CanRemove = true
			}
			out = append(out, p)
			sk.Close()
		}
		k.Close()
	}
	note := ""
	pf := readPrefetch()
	if pf == nil {
		note = "관리자 권한으로 실행하면 프로그램별 마지막 실행일도 볼 수 있습니다. 지금은 설치 폴더의 최근 변경일을 보여 줍니다."
	} else {
		for i := range out {
			if out[i].Location == "" {
				continue
			}
			for _, exe := range exeNames(out[i].Location) {
				if t := pf[exe]; t > out[i].LastUsed {
					out[i].LastUsed, out[i].UsedKind = t, "실행"
				}
			}
		}
	}
	note2 := "Microsoft Store 앱은 [설정 → 앱 → 설치된 앱]에서 확인하세요."
	if note != "" {
		note += " " + note2
	} else {
		note = note2
	}
	return out, note, nil
}

func fillAppSizes(list []Program) {}

func runUninstaller(cmd string) error {
	exe, args := splitCommand(cmd)
	args = fixMsiArgs(exe, args)
	verb, _ := syscall.UTF16PtrFromString("open")
	file, _ := syscall.UTF16PtrFromString(exe)
	var params *uint16
	if args != "" {
		params, _ = syscall.UTF16PtrFromString(args)
	}
	r, _, _ := procShellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(params)), 0, 1)
	if r <= 32 {
		if r == 5 || r == 1223 {
			return fmt.Errorf("제거가 취소되었습니다")
		}
		return fmt.Errorf("제거 프로그램을 실행할 수 없습니다 (코드 %d). [설정 → 앱]에서 제거해 주세요", r)
	}
	return nil
}

func leftoverRoots() []leftRoot {
	pf := os.Getenv("ProgramFiles")
	pf86 := os.Getenv("ProgramFiles(x86)")
	pd := os.Getenv("ProgramData")
	roots := []leftRoot{
		{"AppData\\Roaming", os.Getenv("APPDATA")},
		{"AppData\\Local", os.Getenv("LOCALAPPDATA")},
		{"AppData\\LocalLow", filepath.Join(homeDir, "AppData", "LocalLow")},
		{"ProgramData", pd},
		{"Program Files", pf},
		{"Program Files (x86)", pf86},
	}
	var out []leftRoot
	for _, r := range roots {
		if r.Path != "" {
			out = append(out, r)
		}
	}
	return out
}
