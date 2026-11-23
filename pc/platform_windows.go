//go:build windows

package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	kernel32               = syscall.NewLazyDLL("kernel32.dll")
	shell32                = syscall.NewLazyDLL("shell32.dll")
	procGetDiskFreeSpaceEx = kernel32.NewProc("GetDiskFreeSpaceExW")
	procGetLogicalDrives   = kernel32.NewProc("GetLogicalDrives")
	procGetDriveType       = kernel32.NewProc("GetDriveTypeW")
	procIsUserAnAdmin      = shell32.NewProc("IsUserAnAdmin")
	procShellExecute       = shell32.NewProc("ShellExecuteW")
)

const createNoWindow = 0x08000000

func hidden(cmd *exec.Cmd) *exec.Cmd {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
	return cmd
}

func diskUsage(path string) (total, free uint64, err error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, err
	}
	var avail, tot, totFree uint64
	r, _, e := procGetDiskFreeSpaceEx.Call(uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&avail)), uintptr(unsafe.Pointer(&tot)), uintptr(unsafe.Pointer(&totFree)))
	if r == 0 {
		return 0, 0, e
	}
	return tot, avail, nil
}

func defaultRoot() string {
	sd := os.Getenv("SystemDrive")
	if sd == "" {
		sd = "C:"
	}
	return sd + `\`
}

type Loc struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

func quickLocations() []Loc {
	var locs []Loc
	mask, _, _ := procGetLogicalDrives.Call()
	for i := 2; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := fmt.Sprintf("%c:\\", 'A'+i)
		p, _ := syscall.UTF16PtrFromString(root)
		t, _, _ := procGetDriveType.Call(uintptr(unsafe.Pointer(p)))
		if t == 2 || t == 3 { // 이동식, 고정 디스크
			locs = append(locs, Loc{fmt.Sprintf("%c: 드라이브", 'A'+i), root})
		}
	}
	locs = append(locs, Loc{"내 사용자 폴더", homeDir})
	return locs
}

func isAdmin() bool {
	r, _, _ := procIsUserAnAdmin.Call()
	return r != 0
}

func canElevate() bool { return !isAdmin() }

func relaunchAdmin() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	r, _, _ := procShellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(file)), 0, 0, 1)
	if r <= 32 {
		return fmt.Errorf("관리자 권한 실행이 취소되었습니다")
	}
	return nil
}

func openPath(path string, reveal bool) error {
	cmd := exec.Command("explorer.exe")
	if reveal {
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	} else {
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe "` + path + `"`}
	}
	return cmd.Start()
}

func browseFolder(initial string) (string, bool, error) {
	script := `[Console]::OutputEncoding = [Text.Encoding]::UTF8
Add-Type -AssemblyName System.Windows.Forms
$f = New-Object System.Windows.Forms.FolderBrowserDialog
$f.Description = '분석할 폴더를 고르세요'
$f.ShowNewFolderButton = $false
if ($env:DH_INIT) { $f.SelectedPath = $env:DH_INIT }
$o = New-Object System.Windows.Forms.Form -Property @{TopMost=$true}
if ($f.ShowDialog($o) -eq 'OK') { Write-Output $f.SelectedPath }`
	u := utf16.Encode([]rune(script))
	b := make([]byte, len(u)*2)
	for i, v := range u {
		b[i*2] = byte(v)
		b[i*2+1] = byte(v >> 8)
	}
	enc := base64.StdEncoding.EncodeToString(b)
	cmd := hidden(exec.Command("powershell.exe", "-NoProfile", "-STA", "-ExecutionPolicy", "Bypass", "-EncodedCommand", enc))
	cmd.Env = append(os.Environ(), "DH_INIT="+initial)
	out, err := cmd.Output()
	if err != nil {
		return "", false, err
	}
	p := strings.TrimSpace(strings.TrimPrefix(string(out), "\ufeff"))
	if p == "" {
		return "", true, nil
	}
	return p, false, nil
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// launchWindow: Edge/Chrome '앱 모드'로 주소창 없는 전용 창을 띄움.
// 관리자 권한일 때는 브라우저가 관리자 권한으로 뜨지 않도록 탐색기를 통해 기본 브라우저로 엶.
func launchWindow(url string) (*exec.Cmd, error) {
	if !isAdmin() {
		pf86 := os.Getenv("ProgramFiles(x86)")
		pf := os.Getenv("ProgramFiles")
		la := os.Getenv("LOCALAPPDATA")
		browsers := []string{
			filepath.Join(pf86, `Microsoft\Edge\Application\msedge.exe`),
			filepath.Join(pf, `Microsoft\Edge\Application\msedge.exe`),
			filepath.Join(la, `Microsoft\Edge\Application\msedge.exe`),
			filepath.Join(pf, `Google\Chrome\Application\chrome.exe`),
			filepath.Join(pf86, `Google\Chrome\Application\chrome.exe`),
			filepath.Join(la, `Google\Chrome\Application\chrome.exe`),
			filepath.Join(pf, `Naver\Naver Whale\Application\whale.exe`),
			filepath.Join(pf86, `Naver\Naver Whale\Application\whale.exe`),
		}
		profile := filepath.Join(la, "DiskCleanupHelper", "window")
		for _, b := range browsers {
			if fileExists(b) {
				cmd := exec.Command(b, "--app="+url, "--user-data-dir="+profile, "--no-first-run",
					"--no-default-browser-check", "--window-size=1440,900", "--disable-extensions", "--disable-features=Translate")
				if err := cmd.Start(); err == nil {
					return cmd, nil
				}
			}
		}
	}
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe "` + url + `"`}
	return nil, cmd.Start()
}
