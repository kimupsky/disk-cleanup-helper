//go:build windows

package main

import (
	"strings"
	"syscall"
)

const (
	fileAttrDirectory    = 0x10
	fileAttrReparsePoint = 0x400
	fileAttrOffline      = 0x1000
	fileAttrRecallOpen   = 0x40000
	fileAttrRecallAccess = 0x400000
	reparseMountPoint    = 0xA0000003
	reparseSymlink       = 0xA000000C
)

func longPath(p string) string {
	if strings.HasPrefix(p, `\\?\`) {
		return p
	}
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + p[2:]
	}
	return `\\?\` + p
}

// listDir: FindFirstFile 로 폴더 목록을 읽음 (추가 시스템 호출 없이 크기·속성까지 한 번에)
func listDir(dir string) ([]dirEntry, error) {
	pattern := longPath(strings.TrimRight(dir, `\/`)) + `\*`
	p, err := syscall.UTF16PtrFromString(pattern)
	if err != nil {
		return nil, err
	}
	var fd syscall.Win32finddata
	h, err := syscall.FindFirstFile(p, &fd)
	if err != nil {
		if err == syscall.ERROR_FILE_NOT_FOUND {
			return nil, nil
		}
		return nil, err
	}
	defer syscall.FindClose(h)
	var out []dirEntry
	for {
		name := syscall.UTF16ToString(fd.FileName[:])
		if name != "." && name != ".." {
			attrs := fd.FileAttributes
			skip := false
			if attrs&fileAttrReparsePoint != 0 {
				// 정션·심볼릭 링크는 다른 폴더를 가리키므로 중복 계산을 막기 위해 건너뜀
				if fd.Reserved0 == reparseMountPoint || fd.Reserved0 == reparseSymlink {
					skip = true
				}
			}
			if !skip {
				if attrs&fileAttrDirectory != 0 {
					out = append(out, dirEntry{Name: name, Dir: true})
				} else {
					size := int64(fd.FileSizeHigh)<<32 | int64(fd.FileSizeLow)
					// OneDrive 등 '클라우드에만 있는' 파일은 실제 디스크를 차지하지 않음
					if attrs&(fileAttrOffline|fileAttrRecallOpen|fileAttrRecallAccess) != 0 {
						size = 0
					}
					out = append(out, dirEntry{Name: name, Size: size,
						Mod: fd.LastWriteTime.Nanoseconds() / 1e9, Atime: fd.LastAccessTime.Nanoseconds() / 1e9})
				}
			}
		}
		if err := syscall.FindNextFile(h, &fd); err != nil {
			if err == syscall.ERROR_NO_MORE_FILES {
				break
			}
			return out, err
		}
	}
	return out, nil
}

func skipDirs(root string) map[string]bool { return map[string]bool{} }
