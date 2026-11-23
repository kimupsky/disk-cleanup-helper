//go:build linux

package main

import "fmt"

func listTools() []Tool {
	t := Tool{ID: "trash", Title: "휴지통 비우기", Button: "휴지통 비우기", Danger: true,
		Desc:    "휴지통에 있는 파일을 완전히 지워 실제 디스크 공간을 확보합니다. 이 앱에서 정리한 항목은 휴지통을 비워야 공간이 생깁니다.",
		Confirm: "휴지통을 비우면 되돌릴 수 없습니다. '정리 기록'에 있는 항목도 더 이상 복원할 수 없게 됩니다."}
	if size, ok := trashSize(); ok {
		if size == 0 {
			t.Status, t.Disabled = "휴지통이 비어 있습니다", true
		} else {
			t.Status = "휴지통: " + humanSize(size)
		}
	}
	return []Tool{t,
		{ID: "apt", Title: "패키지 캐시 정리", Desc: "설치 후 남은 패키지 파일을 지웁니다. 터미널에서 실행하세요.", Hint: "sudo apt clean"},
		{ID: "journal", Title: "시스템 로그 줄이기", Desc: "오래된 시스템 로그를 200MB까지 줄입니다. 터미널에서 실행하세요.", Hint: "sudo journalctl --vacuum-size=200M"},
	}
}

func runTool(id string) (string, error) {
	if id == "trash" {
		if err := emptyTrash(); err != nil {
			return "", err
		}
		return "휴지통을 비웠습니다.", nil
	}
	return "", fmt.Errorf("알 수 없는 도구입니다")
}
