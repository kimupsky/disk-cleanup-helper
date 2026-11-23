package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// uniqueIn: dir 안에서 겹치지 않는 이름
func uniqueIn(dir, name string) string {
	p := filepath.Join(dir, name)
	if _, err := os.Lstat(p); os.IsNotExist(err) {
		return p
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	stamp := time.Now().Format("15.04.05")
	for i := 0; ; i++ {
		cand := fmt.Sprintf("%s %s%s", stem, stamp, ext)
		if i > 0 {
			cand = fmt.Sprintf("%s %s-%d%s", stem, stamp, i, ext)
		}
		p = filepath.Join(dir, cand)
		if _, err := os.Lstat(p); os.IsNotExist(err) {
			return p
		}
	}
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// emptyDir: 폴더는 두고 안의 항목만 하나씩 휴지통으로 (사용 중인 파일은 건너뜀).
// 옮긴 항목은 entries 에 (원래 위치, 휴지통 위치)로 담음
func emptyDir(dir string) (entries []HistEntry, failed int, firstErr error) {
	ents, err := listDir(dir)
	if err != nil && len(ents) == 0 {
		return nil, 0, err
	}
	for _, e := range ents {
		p := filepath.Join(dir, e.Name)
		ref, err := trashPath(p)
		if err != nil || exists(p) {
			failed++
			if firstErr == nil {
				if err == nil {
					err = fmt.Errorf("지우지 못했습니다")
				}
				firstErr = err
			}
			continue
		}
		entries = append(entries, HistEntry{Path: p, Ref: ref})
	}
	return
}
