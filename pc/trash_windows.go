//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	procSHFileOperation   = shell32.NewProc("SHFileOperationW")
	procSHEmptyRecycleBin = shell32.NewProc("SHEmptyRecycleBinW")
	procSHQueryRecycleBin = shell32.NewProc("SHQueryRecycleBinW")
	ole32                 = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx    = ole32.NewProc("CoInitializeEx")
	procCoUninitialize    = ole32.NewProc("CoUninitialize")
)

// SHFILEOPSTRUCTW (64비트 정렬)
type shFileOpStruct struct {
	Hwnd                 uintptr
	Func                 uint32
	From                 *uint16
	To                   *uint16
	Flags                uint16
	AnyOperationsAborted int32
	NameMappings         uintptr
	ProgressTitle        *uint16
}

const (
	foDelete           = 0x3
	fofSilent          = 0x4
	fofNoConfirmation  = 0x10
	fofAllowUndo       = 0x40 // 휴지통으로
	fofNoErrorUI       = 0x400
	fofWantNukeWarning = 0x4000 // 휴지통에 못 넣고 영구 삭제해야 하면 Windows가 한 번 더 물어봄
)

// trashPath: 파일·폴더를 휴지통으로. Windows는 휴지통 안 위치를 나중에 resolveRefs 로 찾음
func trashPath(p string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	procCoInitializeEx.Call(0, 0x2)
	defer procCoUninitialize.Call()

	u, err := syscall.UTF16FromString(p)
	if err != nil {
		return "", err
	}
	from := append(u, 0) // 두 번의 NULL 로 끝나야 함
	op := shFileOpStruct{
		Func:  foDelete,
		From:  &from[0],
		Flags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI | fofWantNukeWarning,
	}
	r, _, _ := procSHFileOperation.Call(uintptr(unsafe.Pointer(&op)))
	if op.AnyOperationsAborted != 0 {
		return "", fmt.Errorf("취소되었습니다")
	}
	if r != 0 {
		switch r {
		case 0x5, 0x78:
			return "", fmt.Errorf("권한이 없습니다 (관리자 권한이 필요할 수 있음)")
		case 0x20:
			return "", fmt.Errorf("다른 프로그램이 사용 중입니다")
		case 0x7C, 0x2, 0x3, 0x402:
			return "", fmt.Errorf("경로가 너무 길거나 찾을 수 없습니다")
		}
		return "", fmt.Errorf("지우지 못했습니다 (오류 코드 0x%X)", r)
	}
	return "", nil
}

func trashName() string { return "휴지통" }

func currentSID() string {
	tok, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return ""
	}
	defer tok.Close()
	tu, err := tok.GetTokenUser()
	if err != nil {
		return ""
	}
	s, err := tu.User.Sid.String()
	if err != nil {
		return ""
	}
	return s
}

// resolveRefs: 방금 휴지통으로 보낸 항목들의 휴지통 안 위치($R...)를 찾아 채움
func resolveRefs(paths []string, refs []string, since time.Time) {
	sid := currentSID()
	if sid == "" {
		return
	}
	want := map[string][]int{}
	drives := map[string]bool{}
	for i, p := range paths {
		if refs[i] != "" {
			continue
		}
		want[strings.ToLower(p)] = append(want[strings.ToLower(p)], i)
		if len(p) >= 2 && p[1] == ':' {
			drives[strings.ToUpper(p[:2])] = true
		}
	}
	if len(want) == 0 {
		return
	}
	cut := since.Add(-10 * time.Second)
	for d := range drives {
		bin := filepath.Join(d+`\`, "$Recycle.Bin", sid)
		ents, err := os.ReadDir(bin)
		if err != nil {
			continue
		}
		for _, e := range ents {
			name := e.Name()
			if !strings.HasPrefix(name, "$I") {
				continue
			}
			info, err := e.Info()
			if err != nil || info.ModTime().Before(cut) {
				continue
			}
			b, err := os.ReadFile(filepath.Join(bin, name))
			if err != nil {
				continue
			}
			orig, _, ok := parseRecycleInfo(b)
			if !ok {
				continue
			}
			if idx, found := want[strings.ToLower(orig)]; found {
				for _, i := range idx {
					if refs[i] == "" {
						refs[i] = filepath.Join(bin, "$R"+name[2:])
						break
					}
				}
			}
		}
	}
}

func refExists(ref string) bool {
	_, err := os.Lstat(ref)
	return err == nil
}

// restoreRef: 휴지통 항목($R)을 원래 위치로 옮기고 정보 파일($I)을 지움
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
	dir, base := filepath.Split(ref)
	if strings.HasPrefix(base, "$R") {
		_ = os.Remove(filepath.Join(dir, "$I"+base[2:]))
	}
	return nil
}

// ---------------------------------------------------------------------------
// 휴지통 크기·비우기
// ---------------------------------------------------------------------------

type shQueryRBInfo struct {
	CbSize   uint32
	Size     int64
	NumItems int64
}

func recycleBinInfo() (size int64, count int64, ok bool) {
	info := shQueryRBInfo{}
	info.CbSize = uint32(unsafe.Sizeof(info))
	r, _, _ := procSHQueryRecycleBin.Call(0, uintptr(unsafe.Pointer(&info)))
	if r != 0 {
		return 0, 0, false
	}
	return info.Size, info.NumItems, true
}

func emptyRecycleBin() error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	procCoInitializeEx.Call(0, 0x2)
	defer procCoUninitialize.Call()
	// SHERB_NOCONFIRMATION | SHERB_NOPROGRESSUI | SHERB_NOSOUND (확인은 앱에서 이미 받음)
	r, _, _ := procSHEmptyRecycleBin.Call(0, 0, 0x1|0x2|0x4)
	if r != 0 && r != 0x8000FFFF { // E_UNEXPECTED: 이미 비어 있음
		return fmt.Errorf("휴지통을 비우지 못했습니다 (0x%X)", r)
	}
	return nil
}
