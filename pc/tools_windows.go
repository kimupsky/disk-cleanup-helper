//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"
)

func sysDrive() string {
	d := os.Getenv("SystemDrive")
	if d == "" {
		d = "C:"
	}
	return d
}

// shellExec: ShellExecute (verb "runas" 이면 관리자 권한 확인 창)
func shellExec(verb, file, params string) error {
	v, _ := syscall.UTF16PtrFromString(verb)
	f, _ := syscall.UTF16PtrFromString(file)
	var p *uint16
	if params != "" {
		p, _ = syscall.UTF16PtrFromString(params)
	}
	r, _, _ := procShellExecute.Call(0, uintptr(unsafe.Pointer(v)), uintptr(unsafe.Pointer(f)), uintptr(unsafe.Pointer(p)), 0, 1)
	if r <= 32 {
		if r == 5 || r == 1223 {
			return fmt.Errorf("취소되었습니다")
		}
		return fmt.Errorf("실행하지 못했습니다 (코드 %d)", r)
	}
	return nil
}

func hiberSize() int64 {
	ents, _ := listDir(sysDrive() + `\`)
	for _, e := range ents {
		if strings.EqualFold(e.Name, "hiberfil.sys") {
			return e.Size
		}
	}
	return -1
}

func listTools() []Tool {
	var tools []Tool
	t := Tool{ID: "recycle", Title: "휴지통 비우기", Button: "휴지통 비우기", Danger: true,
		Desc:    "휴지통에 있는 파일을 완전히 지워 실제 디스크 공간을 확보합니다. 이 앱에서 정리한 항목은 휴지통을 비워야 공간이 생깁니다.",
		Confirm: "휴지통을 비우면 되돌릴 수 없습니다. '정리 기록'에 있는 항목도 더 이상 복원할 수 없게 됩니다."}
	if size, count, ok := recycleBinInfo(); ok {
		if count == 0 {
			t.Status, t.Disabled = "휴지통이 비어 있습니다", true
		} else {
			t.Status = fmt.Sprintf("휴지통: %s (%d개)", humanSize(size), count)
		}
	}
	tools = append(tools, t)
	tools = append(tools, Tool{ID: "cleanmgr", Title: "Windows 디스크 정리", Button: "디스크 정리 열기",
		Desc: "Windows 기본 정리 도구를 엽니다. 창에서 [시스템 파일 정리]를 누르면 업데이트 찌꺼기와 이전 Windows 설치본도 지울 수 있습니다."})
	tools = append(tools, Tool{ID: "storage", Title: "저장소 센스 (자동 정리)", Button: "설정 열기",
		Desc: "임시 파일과 휴지통, 다운로드 폴더를 Windows가 주기적으로 자동 정리하도록 설정할 수 있습니다."})
	tools = append(tools, Tool{ID: "dism", Title: "업데이트 구성 요소 정리 (WinSxS)", Button: "정리 실행", Admin: true,
		Desc:    "오래된 Windows 업데이트 구성 요소를 공식 도구(DISM)로 안전하게 정리합니다. 몇 분 걸리며, 끝날 때까지 열리는 명령 창을 닫지 마세요.",
		Confirm: "관리자 권한 확인 창이 뜹니다. 정리하는 동안 명령 창이 열려 있으며, 끝나면 '작업을 완료했습니다'가 표시됩니다."})
	if hs := hiberSize(); hs > 0 {
		tools = append(tools, Tool{ID: "hibernate_off", Title: "최대 절전 모드 끄기", Button: "최대 절전 모드 끄기", Admin: true,
			Status:  "hiberfil.sys: " + humanSize(hs),
			Desc:    "최대 절전 모드를 쓰지 않는다면 끄는 것만으로 이 파일이 사라집니다. 빠른 시작도 함께 꺼져 부팅이 조금 느려질 수 있습니다.",
			Confirm: "관리자 권한 확인 창이 뜹니다. 나중에 이 화면에서 다시 켤 수 있습니다."})
	} else {
		tools = append(tools, Tool{ID: "hibernate_on", Title: "최대 절전 모드", Button: "다시 켜기", Admin: true,
			Status: "꺼져 있습니다", Desc: "최대 절전 모드와 빠른 시작이 꺼져 있습니다. 필요하면 다시 켤 수 있습니다."})
	}
	tools = append(tools, Tool{ID: "restore", Title: "시스템 복원 지점 공간", Button: "설정 열기",
		Desc: "복원 지점이 쓰는 최대 공간을 줄이거나 오래된 복원 지점을 지울 수 있습니다. 열리는 창에서 [구성]을 누르세요."})
	return tools
}

func runTool(id string) (string, error) {
	switch id {
	case "recycle":
		if err := emptyRecycleBin(); err != nil {
			return "", err
		}
		return "휴지통을 비웠습니다.", nil
	case "cleanmgr":
		if err := exec.Command("cleanmgr.exe", "/d", strings.TrimSuffix(sysDrive(), ":")).Start(); err != nil {
			return "", fmt.Errorf("디스크 정리를 열 수 없습니다: %v", err)
		}
		return "디스크 정리 창을 열었습니다.", nil
	case "storage":
		return "저장소 설정을 열었습니다.", shellExec("open", "ms-settings:storagesense", "")
	case "dism":
		return "정리를 시작했습니다. 명령 창에서 진행 상황을 확인하세요.",
			shellExec("runas", "cmd.exe", "/k Dism.exe /Online /Cleanup-Image /StartComponentCleanup")
	case "hibernate_off":
		return "최대 절전 모드를 껐습니다. 잠시 뒤 상태가 바뀝니다.", shellExec("runas", "powercfg.exe", "/h off")
	case "hibernate_on":
		return "최대 절전 모드를 켰습니다.", shellExec("runas", "powercfg.exe", "/h on")
	case "restore":
		return "시스템 보호 설정을 열었습니다.", shellExec("open", "SystemPropertiesProtection.exe", "")
	}
	return "", fmt.Errorf("알 수 없는 도구입니다")
}
