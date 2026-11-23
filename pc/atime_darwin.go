//go:build darwin

package main

import "syscall"

func statAtime(st *syscall.Stat_t) int64 { return int64(st.Atimespec.Sec) }
