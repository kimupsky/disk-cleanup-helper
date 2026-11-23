package main

import (
	"encoding/binary"
	"time"
	"unicode/utf16"
)

// parseRecycleInfo: Windows 휴지통의 $I 파일에서 원래 경로와 지운 시각을 읽음 (Vista~11 형식)
func parseRecycleInfo(b []byte) (orig string, deleted time.Time, ok bool) {
	if len(b) < 24 {
		return "", time.Time{}, false
	}
	ver := binary.LittleEndian.Uint64(b[0:8])
	ft := int64(binary.LittleEndian.Uint64(b[16:24])) // 1601-01-01 부터 100ns 단위
	deleted = time.Unix(0, (ft-116444736000000000)*100)
	var raw []byte
	switch ver {
	case 2:
		if len(b) < 28 {
			return "", deleted, false
		}
		n := int(binary.LittleEndian.Uint32(b[24:28]))
		if n <= 0 || 28+n*2 > len(b) {
			return "", deleted, false
		}
		raw = b[28 : 28+n*2]
	case 1:
		if len(b) < 24+520 {
			return "", deleted, false
		}
		raw = b[24 : 24+520]
	default:
		return "", deleted, false
	}
	u := make([]uint16, len(raw)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(raw[i*2:])
	}
	for i, c := range u {
		if c == 0 {
			u = u[:i]
			break
		}
	}
	return string(utf16.Decode(u)), deleted, true
}
