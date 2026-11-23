//go:build linux

package main

import (
	"fmt"
	"os"
)

// 리눅스는 프로그램 목록을 지원하지 않음 (DH_FAKE_PROGRAMS 는 화면 시험용)
func listPrograms() ([]Program, string, error) {
	if f := os.Getenv("DH_FAKE_PROGRAMS"); f != "" {
		var list []Program
		if err := readJSONFile(f, &list); err == nil {
			for i := range list {
				list[i].CanRemove = false
				list[i].RemoveNote = "시험용 목록입니다."
			}
			return list, "시험용 목록", nil
		}
	}
	return nil, "이 운영체제에서는 프로그램 목록을 지원하지 않습니다. 패키지 관리자(apt, dnf 등)를 사용하세요.", nil
}

func fillAppSizes(list []Program) {}

func runUninstaller(cmd string) error { return fmt.Errorf("지원하지 않습니다") }

func leftoverRoots() []leftRoot {
	if d := os.Getenv("DH_FAKE_LEFTROOT"); d != "" {
		return []leftRoot{{"AppData\\Roaming (시험)", d}}
	}
	return nil
}
