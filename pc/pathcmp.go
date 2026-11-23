package main

import (
	"runtime"
	"strings"
)

// pathEq: Windows·macOS 는 대소문자 구분 없이 비교
func pathEq(a, b string) bool {
	a = strings.TrimRight(a, `/\`)
	b = strings.TrimRight(b, `/\`)
	if runtime.GOOS == "linux" {
		return a == b
	}
	return strings.EqualFold(a, b)
}
