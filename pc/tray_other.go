//go:build !windows

package main

import "fmt"

// Mac·Linux 는 아직 트레이(메뉴 막대) 상주를 지원하지 않음
func trayAvailable() bool { return false }

func (a *App) startTray() {}

func stopTray() {}

func trayNotify(title, msg string) {}

func setAutostart(on bool) error {
	return fmt.Errorf("이 운영체제에서는 지원하지 않습니다")
}
