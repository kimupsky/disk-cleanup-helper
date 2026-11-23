package main

import (
	"net/http"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

type Program struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version,omitempty"`
	Publisher   string `json:"publisher,omitempty"`
	Location    string `json:"location,omitempty"`
	InstallDate string `json:"installDate,omitempty"`
	Size        int64  `json:"size"`
	SizeFrom    string `json:"sizeFrom,omitempty"` // 분석 결과 | 설치 정보 | 직접 계산
	LastUsed    int64  `json:"lastUsed,omitempty"`
	UsedKind    string `json:"usedKind,omitempty"` // 실행 | 변경
	NodeID      int32  `json:"nodeId"`
	CanRemove   bool   `json:"canRemove"`
	RemoveNote  string `json:"removeNote,omitempty"`
	Kind        string `json:"kind"` // win | app
	BundleID    string `json:"bundleId,omitempty"`
	uninstall   string
}

var progCache struct {
	sync.Mutex
	list []Program
	note string
	at   time.Time
}

func cachedPrograms(refresh bool) ([]Program, string, error) {
	progCache.Lock()
	defer progCache.Unlock()
	if !refresh && progCache.list != nil && time.Since(progCache.at) < 10*time.Minute {
		return progCache.list, progCache.note, nil
	}
	list, note, err := listPrograms()
	if err != nil {
		return nil, "", err
	}
	progCache.list, progCache.note, progCache.at = list, note, time.Now()
	return list, note, nil
}

func (a *App) hPrograms(w http.ResponseWriter, r *http.Request) {
	list, note, err := cachedPrograms(r.URL.Query().Get("refresh") == "1")
	if err != nil {
		jsonErr(w, 500, "프로그램 목록을 읽을 수 없습니다: "+err.Error())
		return
	}
	if list == nil {
		writeJSON(w, map[string]interface{}{"unsupported": true, "note": note})
		return
	}
	out := make([]Program, len(list))
	copy(out, list)
	// 분석 결과가 있으면 실제 폴더 크기와 최근 변경일로 보강
	s, _, unlock := a.lockTree()
	scanned := s != nil
	for i := range out {
		p := &out[i]
		p.NodeID = -1
		if scanned && p.Location != "" {
			if n := s.FindNode(p.Location); n != nil && n.Parent != nil {
				p.Size, p.SizeFrom, p.NodeID = n.Size, "분석 결과", n.ID
				if p.LastUsed == 0 && n.Newest > 0 {
					p.LastUsed, p.UsedKind = n.Newest, "변경"
				}
			}
		}
	}
	unlock()
	if runtime.GOOS == "darwin" {
		fillAppSizes(out)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	var total int64
	for _, p := range out {
		total += p.Size
	}
	writeJSON(w, map[string]interface{}{"programs": out, "note": note, "total": total, "scanned": scanned, "os": runtime.GOOS})
}

func (a *App) hUninstall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	readBody(r, &req)
	list, _, err := cachedPrograms(false)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	var p *Program
	for i := range list {
		if list[i].ID == req.ID {
			p = &list[i]
			break
		}
	}
	if p == nil {
		jsonErr(w, 404, "프로그램을 찾을 수 없습니다. 목록을 새로 고쳐 주세요.")
		return
	}
	if !p.CanRemove {
		jsonErr(w, 400, p.RemoveNote)
		return
	}
	if p.Kind == "app" {
		a.removeApp(w, p)
		return
	}
	if err := runUninstaller(p.uninstall); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	progCache.Lock()
	progCache.at = time.Time{} // 다음 조회 때 새로 읽기
	progCache.Unlock()
	writeJSON(w, map[string]interface{}{"started": true,
		"message": p.Name + " 제거 프로그램을 열었습니다. 제거 창의 안내를 따라 주세요. 끝나면 [새로 고침]을 누르세요."})
}

// removeApp: Mac 앱(.app)을 휴지통으로 보내고 정리 기록에 남김
func (a *App) removeApp(w http.ResponseWriter, p *Program) {
	start := time.Now()
	ref, err := trashPath(p.Location)
	if exists(p.Location) {
		msg := "휴지통으로 옮기지 못했습니다"
		if err != nil {
			msg = err.Error()
		}
		jsonErr(w, 500, msg)
		return
	}
	refs := []string{ref}
	resolveRefs([]string{p.Location}, refs, start)
	a.history.Add(&HistAction{Time: start.Unix(), Source: "프로그램 제거", Root: p.Location, Freed: p.Size,
		Items: []*HistItem{{Name: p.Name, Path: p.Location, Kind: "응용 프로그램", Level: CAUTION, Mode: "app", Freed: p.Size,
			Entries: []HistEntry{{Path: p.Location, Ref: refs[0]}}}}})
	a.treeMu.Lock()
	if s, _ := a.ready(); s != nil {
		if n := s.FindNode(p.Location); n != nil && attached(n) && n.Parent != nil {
			s.DetachNode(n)
			a.recompute(s)
		}
	}
	a.treeMu.Unlock()
	progCache.Lock()
	progCache.at = time.Time{}
	progCache.Unlock()
	writeJSON(w, map[string]interface{}{"removed": true, "freed": p.Size,
		"message": p.Name + " 앱을 휴지통으로 옮겼습니다. '정리 기록'에서 되돌릴 수 있습니다."})
}

// splitCommand: 제거 명령을 실행 파일과 인자로 나눔
func splitCommand(cmd string) (exe, args string) {
	cmd = strings.TrimSpace(cmd)
	if strings.HasPrefix(cmd, `"`) {
		if i := strings.Index(cmd[1:], `"`); i >= 0 {
			return cmd[1 : i+1], strings.TrimSpace(cmd[i+2:])
		}
	}
	low := strings.ToLower(cmd)
	if i := strings.Index(low, ".exe"); i >= 0 {
		return cmd[:i+4], strings.TrimSpace(cmd[i+4:])
	}
	if i := strings.IndexByte(cmd, ' '); i >= 0 {
		return cmd[:i], strings.TrimSpace(cmd[i+1:])
	}
	return cmd, ""
}

// msiexec 의 /I(설치·수정)는 /X(제거)로 바꿈
func fixMsiArgs(exe, args string) string {
	base := strings.ToLower(exe)
	if strings.HasSuffix(base, "msiexec.exe") || strings.HasSuffix(base, "msiexec") {
		fields := strings.Fields(args)
		for i, f := range fields {
			lf := strings.ToLower(f)
			if strings.HasPrefix(lf, "/i") && len(f) > 2 && (f[2] == '{' || f[2] == ' ') {
				fields[i] = "/X" + f[2:]
			} else if lf == "/i" {
				fields[i] = "/X"
			}
		}
		return strings.Join(fields, " ")
	}
	return args
}
