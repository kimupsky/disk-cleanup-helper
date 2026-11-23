package main

import (
	"encoding/binary"
	"testing"
	"time"
	"unicode/utf16"
)

func mkInfo(ver uint64, path string, t time.Time) []byte {
	u := append(utf16.Encode([]rune(path)), 0)
	ft := uint64(t.UnixNano()/100 + 116444736000000000)
	b := make([]byte, 24)
	binary.LittleEndian.PutUint64(b[0:], ver)
	binary.LittleEndian.PutUint64(b[8:], 12345)
	binary.LittleEndian.PutUint64(b[16:], ft)
	if ver == 2 {
		n := make([]byte, 4)
		binary.LittleEndian.PutUint32(n, uint32(len(u)))
		b = append(b, n...)
		for _, c := range u {
			b = binary.LittleEndian.AppendUint16(b, c)
		}
	} else {
		raw := make([]byte, 520)
		for i, c := range u {
			binary.LittleEndian.PutUint16(raw[i*2:], c)
		}
		b = append(b, raw...)
	}
	return b
}

func TestRecycleInfo(t *testing.T) {
	when := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)
	for _, ver := range []uint64{1, 2} {
		p := `C:\Users\나\AppData\Local\Temp\설치 파일.exe`
		got, at, ok := parseRecycleInfo(mkInfo(ver, p, when))
		if !ok || got != p || !at.Equal(when) {
			t.Errorf("v%d: got %q %v %v", ver, got, at, ok)
		}
	}
	if _, _, ok := parseRecycleInfo([]byte{1, 2, 3}); ok {
		t.Error("short input should fail")
	}
}

func TestUninstallCommand(t *testing.T) {
	cases := []struct{ in, exe, args string }{
		{`"C:\Program Files\Zoom\uninstall.exe" /S`, `C:\Program Files\Zoom\uninstall.exe`, `/S`},
		{`C:\Program Files (x86)\Foo\unins000.exe`, `C:\Program Files (x86)\Foo\unins000.exe`, ``},
		{`MsiExec.exe /I{1234-ABCD}`, `MsiExec.exe`, `/I{1234-ABCD}`},
		{`C:\Users\me\AppData\Local\Discord\Update.exe --uninstall`, `C:\Users\me\AppData\Local\Discord\Update.exe`, `--uninstall`},
	}
	for _, c := range cases {
		e, a := splitCommand(c.in)
		if e != c.exe || a != c.args {
			t.Errorf("%q → %q %q", c.in, e, a)
		}
	}
	if got := fixMsiArgs("MsiExec.exe", "/I{1234-ABCD}"); got != "/X{1234-ABCD}" {
		t.Errorf("msi fix: %q", got)
	}
	if got := fixMsiArgs("MsiExec.exe", "/X{1234} /qb"); got != "/X{1234} /qb" {
		t.Errorf("msi keep: %q", got)
	}
}

func TestLeftoverMatching(t *testing.T) {
	keys := programKeys([]Program{
		{Name: "카카오톡", Publisher: "Kakao Corp."},
		{Name: "Zoom Workplace", Publisher: "Zoom Communications, Inc."},
		{Name: "PyCharm Community Edition 2024.2", Publisher: "JetBrains s.r.o."},
		{Name: "Spotify", BundleID: "com.spotify.client"},
	})
	for _, f := range []string{"Kakao", "Zoom", "JetBrains", "com.spotify.client.savedState", "Spotify"} {
		if !matchesProgram(f, keys) {
			t.Errorf("%s should match an installed program", f)
		}
	}
	for _, f := range []string{"Bandizip", "OldGameLauncher", "com.tinyspeck.slackmacgap"} {
		if matchesProgram(f, keys) {
			t.Errorf("%s should NOT match", f)
		}
	}
}

func TestNatLess(t *testing.T) {
	if !natLess("file2", "file10") || natLess("file10", "file2") || !natLess("Apple", "banana") || !natLess("가나", "다라") {
		t.Error("natural sort wrong")
	}
}
