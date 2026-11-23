package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func readBody(r *http.Request, v interface{}) {
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(v)
	}
}

func intParam(r *http.Request, name string, def int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return def
	}
	return v
}

const notReady = "분석이 아직 끝나지 않았습니다."

// 분석이 끝난 결과 (정리 후보 계산까지 끝나야 준비 완료)
func (a *App) ready() (*Scanner, *Classifier) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.scanner == nil || !a.scanner.done.Load() || a.cands == nil {
		return nil, nil
	}
	return a.scanner, a.clf
}

func (a *App) lockTree() (*Scanner, *Classifier, func()) {
	a.treeMu.RLock()
	s, c := a.ready()
	if s == nil {
		a.treeMu.RUnlock()
		return nil, nil, func() {}
	}
	return s, c, a.treeMu.RUnlock
}

// 트리가 바뀐 뒤 판단·정리 후보 다시 계산 (treeMu 쓰기 잠금 상태에서 호출)
func (a *App) recompute(s *Scanner) {
	nc := NewClassifier()
	cands := nc.Candidates(s.Root, MB)
	if cands == nil {
		cands = []Cand{}
	}
	a.mu.Lock()
	a.clf = nc
	a.cands = cands
	a.mu.Unlock()
}

// ---------------------------------------------------------------------------
// 데이터 형식
// ---------------------------------------------------------------------------

type Row struct {
	ID      int32   `json:"id"`
	Name    string  `json:"name"`
	Path    string  `json:"path,omitempty"`
	Size    int64   `json:"size"`
	Ratio   float64 `json:"ratio"`
	Files   int64   `json:"files"`
	Mod     int64   `json:"mod"`
	Level   int     `json:"level"`
	Kind    string  `json:"kind"`
	HasKids bool    `json:"hasKids"`
	Own     bool    `json:"own,omitempty"`
	Del     *Policy `json:"del,omitempty"`
}

type FileRow struct {
	ID    int32   `json:"id"`
	Name  string  `json:"name"`
	Dir   string  `json:"dir"`
	Size  int64   `json:"size"`
	Ratio float64 `json:"ratio"`
	Mod   int64   `json:"mod"`
	Used  int64   `json:"used"`
	Level int     `json:"level"`
	Kind  string  `json:"kind"`
	Del   Policy  `json:"del"`
}

type Judg struct {
	Level      int    `json:"level"`
	LevelName  string `json:"levelName"`
	Kind       string `json:"kind"`
	Desc       string `json:"desc"`
	Advice     string `json:"advice"`
	Source     string `json:"source"`
	OriginName string `json:"originName,omitempty"`
	OriginPath string `json:"originPath,omitempty"`
}

type CompItem struct {
	Name  string  `json:"name"`
	Size  int64   `json:"size"`
	Ratio float64 `json:"ratio"`
}

func judg(c *Classifier, r *Result, self *Node) Judg {
	j := Judg{Level: r.Level, LevelName: levelName[r.Level], Kind: r.Kind, Desc: r.Desc, Advice: r.Advice, Source: r.Source}
	if r.Origin != nil && r.Origin != self && r.Source == "inherit" {
		j.OriginName = r.Origin.Name
		j.OriginPath = c.Path(r.Origin)
	}
	return j
}

func row(c *Classifier, n *Node, parentSize int64, withPath bool) Row {
	r := c.Classify(n)
	ratio := 0.0
	if parentSize > 0 {
		ratio = float64(n.Size) / float64(parentSize)
	}
	rw := Row{ID: n.ID, Name: n.Name, Size: n.Size, Ratio: ratio, Files: n.NFiles, Mod: n.Newest, Level: r.Level, Kind: r.Kind, HasKids: len(n.Children) > 0}
	if withPath || n.Parent == nil {
		rw.Path = c.Path(n)
	}
	return rw
}

func filePath(c *Classifier, f *FileRec) string { return filepath.Join(c.Path(f.Node), f.Name) }

func fileRow(s *Scanner, c *Classifier, f *FileRec) FileRow {
	res := c.ClassifyFile(f.Name, f.Node)
	ratio := 0.0
	if s.Root.Size > 0 {
		ratio = float64(f.Size) / float64(s.Root.Size)
	}
	return FileRow{f.ID, f.Name, c.Path(f.Node), f.Size, ratio, f.Mod, f.Used, res.Level, res.Kind, c.FilePolicy(f.Name, f.Node)}
}

func composition(n *Node) []CompItem {
	var total int64
	for _, v := range n.Comp {
		total += v
	}
	if total == 0 {
		return nil
	}
	var items []CompItem
	for i, v := range n.Comp {
		if v > 0 {
			items = append(items, CompItem{catNames[i], v, float64(v) / float64(total)})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Size > items[j].Size })
	if len(items) > 5 {
		items = items[:5]
	}
	return items
}

func cleanInputPath(p string) string {
	p = strings.TrimSpace(strings.Trim(strings.TrimSpace(p), `"`))
	if runtime.GOOS == "windows" && len(p) == 2 && p[1] == ':' {
		p += `\`
	}
	if strings.HasPrefix(p, "~") {
		p = filepath.Join(homeDir, p[1:])
	}
	return p
}

// ---------------------------------------------------------------------------
// 기본 API
// ---------------------------------------------------------------------------

func (a *App) hInfo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{
		"os": runtime.GOOS, "home": homeDir, "defaultRoot": defaultRoot(), "quick": quickLocations(),
		"admin": isAdmin(), "canElevate": canElevate(), "version": appVersion, "trayAvailable": trayAvailable(),
		"settings": a.settings.Get(),
	})
}

func (a *App) hSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		old := a.settings.Get()
		ns := old
		readBody(r, &ns)
		if !trayAvailable() {
			ns.Tray, ns.Autostart = false, false
		}
		ns = a.settings.Set(ns)
		var warn string
		if ns.Tray != old.Tray {
			if ns.Tray {
				a.startTray()
			} else {
				stopTray()
				a.trayOn.Store(false)
			}
		}
		if ns.Autostart != old.Autostart {
			if err := setAutostart(ns.Autostart); err != nil {
				warn = "시작 프로그램 등록에 실패했습니다: " + err.Error()
			}
		}
		writeJSON(w, map[string]interface{}{"settings": ns, "warn": warn})
		return
	}
	writeJSON(w, a.settings.Get())
}

func (a *App) hShow(w http.ResponseWriter, r *http.Request) {
	go a.openWindow()
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *App) hDisk(w http.ResponseWriter, r *http.Request) {
	p := cleanInputPath(r.URL.Query().Get("path"))
	total, free, err := diskUsage(p)
	if err != nil || total == 0 {
		writeJSON(w, map[string]interface{}{"ok": false})
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true, "total": total, "free": free, "used": total - free})
}

func (a *App) hBrowse(w http.ResponseWriter, r *http.Request) {
	var req struct{ Path string }
	readBody(r, &req)
	p, cancelled, err := browseFolder(cleanInputPath(req.Path))
	if err != nil {
		jsonErr(w, 500, "폴더 선택 창을 열 수 없습니다. 경로를 직접 입력해 주세요.")
		return
	}
	writeJSON(w, map[string]interface{}{"path": p, "cancelled": cancelled})
}

func (a *App) hScan(w http.ResponseWriter, r *http.Request) {
	var req struct{ Path string }
	readBody(r, &req)
	p := cleanInputPath(req.Path)
	st, err := os.Stat(p)
	if err != nil || !st.IsDir() {
		jsonErr(w, 400, "폴더를 찾을 수 없습니다: "+p)
		return
	}
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	a.mu.Lock()
	if a.scanner != nil && !a.scanner.done.Load() {
		a.mu.Unlock()
		jsonErr(w, 409, "이미 분석 중입니다.")
		return
	}
	if a.dups != nil {
		a.dups.Cancel()
		a.dups = nil
	}
	s := NewScanner(p)
	c := NewClassifier()
	a.scanner, a.clf, a.cands, a.prev = s, c, nil, nil
	a.mu.Unlock()
	go func() {
		s.Run()
		cands := c.Candidates(s.Root, MB)
		if cands == nil {
			cands = []Cand{}
		}
		var prev *SnapInfo
		if snaps := listSnapshots(s.RootPath); len(snaps) > 0 {
			prev = &snaps[0]
		}
		saveSnapshot(s)
		a.mu.Lock()
		if a.scanner == s {
			a.cands, a.prev = cands, prev
		}
		a.mu.Unlock()
	}()
	writeJSON(w, map[string]interface{}{"ok": true, "path": p})
}

func (a *App) hStop(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	s := a.scanner
	a.mu.Unlock()
	if s != nil {
		s.Stop()
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *App) hProgress(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	s := a.scanner
	ready := a.cands != nil
	a.mu.Unlock()
	if s == nil {
		writeJSON(w, map[string]interface{}{"state": "idle"})
		return
	}
	state := "running"
	if s.done.Load() {
		state = "aggregating"
		if ready {
			state = "done"
		}
	}
	cur, _ := s.current.Load().(string)
	writeJSON(w, map[string]interface{}{
		"state": state, "files": s.files.Load(), "dirs": s.dirs.Load(), "bytes": s.bytes.Load(),
		"errors": s.errors.Load(), "current": cur, "elapsed": s.ElapsedNow().Seconds(), "stopped": s.Stopped,
		"root": s.RootPath,
	})
}

func (a *App) hSummary(w http.ResponseWriter, r *http.Request) {
	s, c, unlock := a.lockTree()
	defer unlock()
	if s == nil {
		jsonErr(w, 409, notReady)
		return
	}
	root := s.Root
	kids := append([]*Node(nil), root.Children...)
	sort.Slice(kids, func(i, j int) bool { return kids[i].Size > kids[j].Size })
	if len(kids) > 8 {
		kids = kids[:8]
	}
	top := []Row{}
	for _, k := range kids {
		top = append(top, row(c, k, root.Size, false))
	}
	hot := []Row{}
	for _, n := range Hotspots(root, 5) {
		hot = append(hot, row(c, n, root.Size, true))
	}
	totals := map[int]int64{}
	counts := map[int]int{}
	a.mu.Lock()
	cands, prev := a.cands, a.prev
	a.mu.Unlock()
	for _, cd := range cands {
		totals[cd.R.Level] += cd.N.Size
		counts[cd.R.Level]++
	}
	total, free, _ := diskUsage(s.RootPath)
	writeJSON(w, map[string]interface{}{
		"root": row(c, root, root.Size, true), "dirs": root.NDirs, "files": root.NFiles,
		"elapsed": s.Elapsed.Seconds(), "errors": s.errors.Load(), "stopped": s.Stopped, "finished": s.Finished.Unix(),
		"top": top, "hot": hot, "prev": prev,
		"safe": totals[SAFE], "caution": totals[CAUTION], "personal": totals[PERSONAL],
		"safeN": counts[SAFE], "cautionN": counts[CAUTION], "personalN": counts[PERSONAL],
		"diskTotal": total, "diskFree": free, "os": runtime.GOOS, "admin": isAdmin(),
	})
}

// hChildren: 하위 항목 (정렬: size | name | newest | oldest)
func (a *App) hChildren(w http.ResponseWriter, r *http.Request) {
	s, c, unlock := a.lockTree()
	defer unlock()
	if s == nil {
		jsonErr(w, 409, notReady)
		return
	}
	n := s.NodeByID(intParam(r, "id", -1))
	if n == nil {
		jsonErr(w, 404, "항목을 찾을 수 없습니다.")
		return
	}
	order := r.URL.Query().Get("sort")
	kids := append([]*Node(nil), n.Children...)
	switch order {
	case "name":
		sort.Slice(kids, func(i, j int) bool { return natLess(kids[i].Name, kids[j].Name) })
	case "newest":
		sort.Slice(kids, func(i, j int) bool { return kids[i].Newest > kids[j].Newest })
	case "oldest":
		sort.Slice(kids, func(i, j int) bool {
			// 파일이 하나도 없는 폴더(날짜 없음)는 맨 뒤로
			a, b := kids[i].Newest, kids[j].Newest
			if a == 0 || b == 0 {
				return b == 0 && a != 0
			}
			return a < b
		})
	default:
		order = "size"
		sort.Slice(kids, func(i, j int) bool { return kids[i].Size > kids[j].Size })
	}
	const limit = 300
	rows := []Row{}
	ownRow := func() Row {
		ratio := 0.0
		if n.Size > 0 {
			ratio = float64(n.Own) / float64(n.Size)
		}
		return Row{ID: n.ID, Name: fmt.Sprintf("이 폴더에 바로 있는 파일 %d개", n.NOwn),
			Size: n.Own, Ratio: ratio, Files: n.NOwn, Mod: n.OwnNewest, Level: -1, Own: true}
	}
	ownPlaced := n.Own <= 0
	var restN int
	var restSize int64
	for i, k := range kids {
		if order == "size" && !ownPlaced && n.Own >= k.Size {
			rows = append(rows, ownRow())
			ownPlaced = true
		}
		if i >= limit {
			restN++
			restSize += k.Size
			continue
		}
		rows = append(rows, row(c, k, n.Size, false))
	}
	if !ownPlaced {
		rows = append(rows, ownRow())
	}
	res := map[string]interface{}{"rows": rows, "sort": order}
	if restN > 0 {
		res["rest"] = map[string]interface{}{"n": restN, "size": restSize}
	}
	writeJSON(w, res)
}

// natLess: 대소문자 무시 + 숫자는 크기대로 (file2 < file10)
func natLess(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	for a != "" && b != "" {
		ca, cb := a[0], b[0]
		if ca >= '0' && ca <= '9' && cb >= '0' && cb <= '9' {
			i, j := 0, 0
			for i < len(a) && a[i] >= '0' && a[i] <= '9' {
				i++
			}
			for j < len(b) && b[j] >= '0' && b[j] <= '9' {
				j++
			}
			na, _ := strconv.ParseUint(a[:min(i, 18)], 10, 64)
			nb, _ := strconv.ParseUint(b[:min(j, 18)], 10, 64)
			if na != nb {
				return na < nb
			}
			a, b = a[i:], b[j:]
			continue
		}
		if ca != cb {
			return a < b
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func (a *App) hNode(w http.ResponseWriter, r *http.Request) {
	s, c, unlock := a.lockTree()
	defer unlock()
	if s == nil {
		jsonErr(w, 409, notReady)
		return
	}
	n := s.NodeByID(intParam(r, "id", -1))
	if n == nil {
		jsonErr(w, 404, "항목을 찾을 수 없습니다.")
		return
	}
	own := r.URL.Query().Get("own") == "1"
	res := c.Classify(n)
	total := s.Root.Size
	size, files, mod := n.Size, n.NFiles, n.Newest
	if own {
		size, files, mod = n.Own, n.NOwn, n.OwnNewest
	}
	pct := 0.0
	if total > 0 {
		pct = float64(size) / float64(total)
	}
	kids := []Row{}
	if !own {
		ks := append([]*Node(nil), n.Children...)
		sort.Slice(ks, func(i, j int) bool { return ks[i].Size > ks[j].Size })
		if len(ks) > 6 {
			ks = ks[:6]
		}
		for _, k := range ks {
			kids = append(kids, row(c, k, n.Size, false))
		}
	}
	var pol Policy
	if own {
		pol = Policy{Reason: "폴더에 바로 있는 파일들은 '큰 파일'·'오래 안 쓴 파일' 메뉴에서 고르거나, 폴더를 열어 직접 지우세요."}
	} else {
		pol = c.Policy(n)
	}
	writeJSON(w, map[string]interface{}{
		"id": n.ID, "name": n.Name, "path": c.Path(n), "size": size, "pct": pct, "own": own, "mod": mod,
		"files": files, "dirs": n.NDirs, "errs": n.Errs,
		"judg": judg(c, res, n), "comp": composition(n), "kids": kids, "isRoot": n.Parent == nil, "del": pol,
	})
}

func (a *App) hFile(w http.ResponseWriter, r *http.Request) {
	s, c, unlock := a.lockTree()
	defer unlock()
	if s == nil {
		jsonErr(w, 409, notReady)
		return
	}
	f := s.FileByID(intParam(r, "id", -1))
	if f == nil {
		jsonErr(w, 404, "항목을 찾을 수 없습니다.")
		return
	}
	res := c.ClassifyFile(f.Name, f.Node)
	pct := 0.0
	if s.Root.Size > 0 {
		pct = float64(f.Size) / float64(s.Root.Size)
	}
	writeJSON(w, map[string]interface{}{
		"id": f.ID, "name": f.Name, "path": filePath(c, f), "dir": c.Path(f.Node), "size": f.Size, "pct": pct,
		"mod": f.Mod, "used": f.Used, "ext": extOf(f.Name), "cat": catNames[catOf(f.Name)],
		"judg": judg(c, res, nil), "del": c.FilePolicy(f.Name, f.Node),
	})
}

func (a *App) hHotspots(w http.ResponseWriter, r *http.Request) {
	s, c, unlock := a.lockTree()
	defer unlock()
	if s == nil {
		jsonErr(w, 409, notReady)
		return
	}
	rows := []Row{}
	for _, n := range Hotspots(s.Root, 200) {
		rows = append(rows, row(c, n, s.Root.Size, true))
	}
	writeJSON(w, rows)
}

func (a *App) hCandidates(w http.ResponseWriter, r *http.Request) {
	s, c, unlock := a.lockTree()
	defer unlock()
	if s == nil {
		jsonErr(w, 409, notReady)
		return
	}
	a.mu.Lock()
	cands := a.cands
	a.mu.Unlock()
	rows := []Row{}
	for _, cd := range cands {
		if !attached(cd.N) {
			continue
		}
		rw := row(c, cd.N, s.Root.Size, true)
		rw.Level, rw.Kind = cd.R.Level, cd.R.Kind
		p := c.Policy(cd.N)
		rw.Del = &p
		rows = append(rows, rw)
	}
	writeJSON(w, rows)
}

func (a *App) hFiles(w http.ResponseWriter, r *http.Request) {
	s, c, unlock := a.lockTree()
	defer unlock()
	if s == nil {
		jsonErr(w, 409, notReady)
		return
	}
	rows := []FileRow{}
	s.LiveFiles(func(f *FileRec) bool {
		rows = append(rows, fileRow(s, c, f))
		return len(rows) < 300
	})
	writeJSON(w, rows)
}

func (a *App) hOpen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID   *int   `json:"id"`
		File *int   `json:"file"`
		Path string `json:"path"`
	}
	readBody(r, &req)
	var path string
	reveal := false
	if req.Path != "" { // 프로그램·기록 화면: 실제로 있는 경로만
		if !exists(req.Path) {
			jsonErr(w, 404, "그 위치가 더 이상 없습니다.")
			return
		}
		path = req.Path
		if st, err := os.Stat(path); err == nil && !st.IsDir() {
			reveal = true
		}
	} else {
		s, c, unlock := a.lockTree()
		defer unlock()
		if s == nil {
			jsonErr(w, 409, notReady)
			return
		}
		switch {
		case req.File != nil:
			f := s.FileByID(*req.File)
			if f == nil {
				jsonErr(w, 404, "항목을 찾을 수 없습니다.")
				return
			}
			path, reveal = filePath(c, f), true
		case req.ID != nil:
			n := s.NodeByID(*req.ID)
			if n == nil {
				jsonErr(w, 404, "항목을 찾을 수 없습니다.")
				return
			}
			path = c.Path(n)
		default:
			jsonErr(w, 400, "잘못된 요청")
			return
		}
	}
	if err := openPath(path, reveal); err != nil {
		jsonErr(w, 500, "폴더를 열 수 없습니다: "+err.Error())
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *App) hElevate(w http.ResponseWriter, r *http.Request) {
	if !canElevate() {
		jsonErr(w, 400, "이 환경에서는 지원하지 않습니다.")
		return
	}
	// 새 관리자 창이 이 앱에 창을 넘겨받지 않도록 실행 정보 파일을 먼저 지움
	_ = os.Remove(instancePath())
	if err := relaunchAdmin(); err != nil {
		_ = writeJSONFile(instancePath(), map[string]interface{}{"port": a.port, "token": a.token, "pid": os.Getpid()})
		jsonErr(w, 400, err.Error())
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
	go func() {
		time.Sleep(1500 * time.Millisecond)
		a.shutdown()
	}()
}

func (a *App) hPing(w http.ResponseWriter, r *http.Request) {
	a.lastPing.Store(time.Now().UnixMilli())
	writeJSON(w, map[string]bool{"ok": true})
}

func (a *App) hBye(w http.ResponseWriter, r *http.Request) {
	a.byeAt.Store(time.Now().UnixMilli())
	w.WriteHeader(http.StatusNoContent)
}
