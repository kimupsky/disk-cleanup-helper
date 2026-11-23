//go:build darwin

package main

import (
	"fmt"
	"os/exec"
	"strings"
)

func localSnapshots() int {
	out, err := exec.Command("tmutil", "listlocalsnapshots", "/").Output()
	if err != nil {
		return -1
	}
	n := 0
	for _, l := range strings.Split(string(out), "\n") {
		if strings.Contains(l, "com.apple.TimeMachine") {
			n++
		}
	}
	return n
}

func listTools() []Tool {
	var tools []Tool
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
	tools = append(tools, t)
	tools = append(tools, Tool{ID: "storage", Title: "macOS 저장 공간 관리", Button: "설정 열기",
		Desc: "macOS의 저장 공간 화면을 엽니다. 메시지 첨부 파일, iCloud 최적화 등 추가 정리 기능이 있습니다."})
	if n := localSnapshots(); n >= 0 {
		tt := Tool{ID: "tmsnap", Title: "Time Machine 로컬 스냅샷", Button: "로컬 스냅샷 정리",
			Desc:    "Time Machine이 이 Mac에 임시로 남긴 백업 스냅샷입니다. 정리해도 외장 백업 디스크의 백업은 지워지지 않습니다.",
			Status:  fmt.Sprintf("로컬 스냅샷 %d개", n),
			Confirm: "이 Mac에 남은 임시 스냅샷을 정리합니다. 외장 디스크의 Time Machine 백업은 그대로입니다."}
		if n == 0 {
			tt.Disabled = true
		}
		tools = append(tools, tt)
	}
	return tools
}

func runTool(id string) (string, error) {
	switch id {
	case "trash":
		if err := emptyTrash(); err != nil {
			return "", err
		}
		return "휴지통을 비웠습니다.", nil
	case "storage":
		if err := exec.Command("open", "x-apple.systempreferences:com.apple.settings.Storage").Run(); err != nil {
			return "", fmt.Errorf("설정을 열 수 없습니다")
		}
		return "저장 공간 설정을 열었습니다.", nil
	case "tmsnap":
		out, err := exec.Command("tmutil", "thinlocalsnapshots", "/", "999999999999", "4").CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("정리하지 못했습니다: %s", strings.TrimSpace(string(out)))
		}
		return "로컬 스냅샷을 정리했습니다.", nil
	}
	return "", fmt.Errorf("알 수 없는 도구입니다")
}
