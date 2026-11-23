//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
)

func listDir(dir string) ([]dirEntry, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	ents, rerr := f.ReadDir(-1)
	out := make([]dirEntry, 0, len(ents))
	for _, e := range ents {
		t := e.Type()
		if t&os.ModeSymlink != 0 {
			continue
		}
		if t.IsDir() {
			out = append(out, dirEntry{Name: e.Name(), Dir: true})
			continue
		}
		if !t.IsRegular() {
			continue
		}
		fi, err := e.Info()
		if err != nil {
			continue
		}
		de := dirEntry{Name: e.Name(), Size: fi.Size(), Mod: fi.ModTime().Unix()}
		if st, ok := fi.Sys().(*syscall.Stat_t); ok {
			de.Atime = statAtime(st)
			de.Size = int64(st.Blocks) * 512 // 실제 디스크에서 차지하는 크기
			de.Nlink = uint64(st.Nlink)
			de.Dev = uint64(st.Dev)
			de.Ino = uint64(st.Ino)
		}
		out = append(out, de)
	}
	return out, rerr
}

func skipDirs(root string) map[string]bool {
	m := map[string]bool{}
	if real, err := filepath.EvalSymlinks(root); err == nil && real == "/" {
		for _, p := range []string{"/proc", "/sys", "/dev", "/run", "/System/Volumes", "/Volumes", "/mnt", "/media"} {
			m[p] = true
		}
	}
	return m
}

func diskUsage(path string) (total, free uint64, err error) {
	var st syscall.Statfs_t
	if err = syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	return uint64(st.Blocks) * uint64(st.Bsize), uint64(st.Bavail) * uint64(st.Bsize), nil
}

func defaultRoot() string { return homeDir }

func isAdmin() bool { return os.Geteuid() == 0 }

func canElevate() bool { return false }

func relaunchAdmin() error { return os.ErrPermission }
