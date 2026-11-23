package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

// ---------------------------------------------------------------------------
// 오래 안 쓴 파일
// ---------------------------------------------------------------------------

func (a *App) hOld(w http.ResponseWriter, r *http.Request) {
	st := a.settings.Get()
	minMB := intParam(r, "minMB", st.OldMinMB)
	days := intParam(r, "days", st.OldDays)
	if minMB < 1 {
		minMB = 1
	}
	if days < 1 {
		days = 1
	}
	if minMB != st.OldMinMB || days != st.OldDays {
		st.OldMinMB, st.OldDays = minMB, days
		a.settings.Set(st)
	}
	s, c, unlock := a.lockTree()
	defer unlock()
	if s == nil {
		jsonErr(w, 409, notReady)
		return
	}
	cut := time.Now().AddDate(0, 0, -days).Unix()
	min := int64(minMB) * MB
	rows := []FileRow{}
	var total int64
	count := 0
	s.LiveFiles(func(f *FileRec) bool {
		if f.Size < min {
			return false
		}
		if f.Used > 0 && f.Used < cut {
			count++
			total += f.Size
			if len(rows) < 2000 {
				rows = append(rows, fileRow(s, c, f))
			}
		}
		return true
	})
	writeJSON(w, map[string]interface{}{"rows": rows, "count": count, "total": total, "minMB": minMB, "days": days, "os": runtime.GOOS})
}

// ---------------------------------------------------------------------------
// 중복 파일
// ---------------------------------------------------------------------------

type dupCand struct {
	f    *FileRec
	path string
}

type DupJob struct {
	cancel     atomic.Bool
	phase      atomic.Value // 준비 | 빠른 비교 | 내용 비교 | 완료 | 취소됨
	total      atomic.Int64
	doneN      atomic.Int64
	bytesTotal atomic.Int64
	bytesDone  atomic.Int64
	minMB      int
	started    time.Time
	finished   atomic.Int64

	mu     sync.Mutex
	groups [][]*FileRec
}

func (j *DupJob) Cancel() { j.cancel.Store(true) }

func (a *App) hDupsStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		MinMB int `json:"minMB"`
	}
	readBody(r, &req)
	st := a.settings.Get()
	if req.MinMB <= 0 {
		req.MinMB = st.DupMinMB
	}
	if req.MinMB != st.DupMinMB {
		st.DupMinMB = req.MinMB
		a.settings.Set(st)
	}
	s, c, unlock := a.lockTree()
	if s == nil {
		unlock()
		jsonErr(w, 409, notReady)
		return
	}
	// 크기가 같은 파일끼리 묶기 (시스템·보호 폴더 파일은 제외)
	min := int64(req.MinMB) * MB
	bySize := map[int64][]dupCand{}
	s.LiveFiles(func(f *FileRec) bool {
		if f.Size < min {
			return false
		}
		if !c.FilePolicy(f.Name, f.Node).Allowed {
			return true
		}
		bySize[f.Size] = append(bySize[f.Size], dupCand{f, filePath(c, f)})
		return true
	})
	unlock()
	var groups [][]dupCand
	var n, bytes int64
	for _, g := range bySize {
		if len(g) > 1 {
			groups = append(groups, g)
			n += int64(len(g))
			bytes += int64(len(g)) * g[0].f.Size
		}
	}
	job := &DupJob{minMB: req.MinMB, started: time.Now()}
	job.phase.Store("빠른 비교")
	job.total.Store(n)
	job.bytesTotal.Store(bytes)
	a.mu.Lock()
	if a.dups != nil {
		a.dups.Cancel()
	}
	a.dups = job
	a.mu.Unlock()
	go job.run(groups)
	writeJSON(w, map[string]interface{}{"ok": true, "candidates": n})
}

func (a *App) hDupsCancel(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	if a.dups != nil {
		a.dups.Cancel()
	}
	a.mu.Unlock()
	writeJSON(w, map[string]bool{"ok": true})
}

// 앞·뒤 64KB 비교 → 같은 것끼리 전체 내용(SHA-256) 비교
func (j *DupJob) run(groups [][]dupCand) {
	const part = 64 * 1024
	quick := func(d dupCand) string {
		f, err := os.Open(d.path)
		if err != nil {
			return ""
		}
		defer f.Close()
		h := sha256.New()
		buf := make([]byte, part)
		n, _ := io.ReadFull(f, buf)
		h.Write(buf[:n])
		if d.f.Size > 2*part {
			if _, err := f.Seek(-part, io.SeekEnd); err == nil {
				n, _ = io.ReadFull(f, buf)
				h.Write(buf[:n])
			}
		}
		return hex.EncodeToString(h.Sum(nil))
	}
	full := func(d dupCand) string {
		f, err := os.Open(d.path)
		if err != nil {
			return ""
		}
		defer f.Close()
		h := sha256.New()
		buf := make([]byte, 1<<20)
		for {
			if j.cancel.Load() {
				return ""
			}
			n, err := f.Read(buf)
			if n > 0 {
				h.Write(buf[:n])
				j.bytesDone.Add(int64(n))
			}
			if err != nil {
				break
			}
		}
		return hex.EncodeToString(h.Sum(nil))
	}
	split := func(gs [][]dupCand, hash func(dupCand) string, count bool) [][]dupCand {
		var out [][]dupCand
		var mu sync.Mutex
		work := make(chan []dupCand)
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for g := range work {
					m := map[string][]dupCand{}
					for _, d := range g {
						if j.cancel.Load() {
							return
						}
						if hv := hash(d); hv != "" {
							m[hv] = append(m[hv], d)
						}
						if count {
							j.doneN.Add(1)
						}
					}
					mu.Lock()
					for _, sg := range m {
						if len(sg) > 1 {
							out = append(out, sg)
						}
					}
					mu.Unlock()
				}
			}()
		}
		for _, g := range gs {
			if j.cancel.Load() {
				break
			}
			work <- g
		}
		close(work)
		wg.Wait()
		return out
	}
	stage1 := split(groups, quick, true)
	if j.cancel.Load() {
		j.phase.Store("취소됨")
		return
	}
	// 앞·뒤 비교로 파일 전체를 다 본 작은 파일은 그대로 확정
	var need, done [][]dupCand
	var bytes int64
	for _, g := range stage1 {
		if g[0].f.Size <= 2*part {
			done = append(done, g)
		} else {
			need = append(need, g)
			bytes += int64(len(g)) * g[0].f.Size
		}
	}
	j.bytesTotal.Store(bytes)
	j.bytesDone.Store(0)
	j.phase.Store("내용 비교")
	stage2 := split(need, full, false)
	if j.cancel.Load() {
		j.phase.Store("취소됨")
		return
	}
	var res [][]*FileRec
	for _, g := range append(done, stage2...) {
		var fs []*FileRec
		for _, d := range g {
			fs = append(fs, d.f)
		}
		res = append(res, fs)
	}
	j.mu.Lock()
	j.groups = res
	j.mu.Unlock()
	j.finished.Store(time.Now().Unix())
	j.phase.Store("완료")
}

type DupFileView struct {
	FileRow
	Keep bool `json:"keep"`
}

type DupGroupView struct {
	Size   int64         `json:"size"`
	Wasted int64         `json:"wasted"`
	Files  []DupFileView `json:"files"`
}

// 남길 파일 추천: 다운로드·임시 폴더나 '복사본'이 아닌 것 중 가장 오래된 것
func keepScore(path string) int {
	p := strings.ToLower(path)
	score := 0
	for _, w := range []string{"download", "다운로드", "카카오톡 받은 파일", "/temp/", `\temp\`, "/tmp/", "cache", "복사본", " copy", "(1)", "(2)", " - 복사"} {
		if strings.Contains(p, w) {
			score += 10
		}
	}
	return score
}

func (a *App) hDups(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	j := a.dups
	a.mu.Unlock()
	if j == nil {
		writeJSON(w, map[string]interface{}{"state": "idle", "minMB": a.settings.Get().DupMinMB})
		return
	}
	phase, _ := j.phase.Load().(string)
	res := map[string]interface{}{
		"state": phase, "total": j.total.Load(), "done": j.doneN.Load(), "bytesTotal": j.bytesTotal.Load(),
		"bytesDone": j.bytesDone.Load(), "elapsed": time.Since(j.started).Seconds(), "minMB": j.minMB,
	}
	if phase != "완료" {
		writeJSON(w, res)
		return
	}
	s, c, unlock := a.lockTree()
	defer unlock()
	if s == nil {
		jsonErr(w, 409, notReady)
		return
	}
	j.mu.Lock()
	groups := j.groups
	j.mu.Unlock()
	views := []DupGroupView{}
	var wasted int64
	for _, g := range groups {
		var live []*FileRec
		for _, f := range g {
			if !f.Deleted && attached(f.Node) {
				live = append(live, f)
			}
		}
		if len(live) < 2 {
			continue
		}
		v := DupGroupView{Size: live[0].Size, Wasted: live[0].Size * int64(len(live)-1)}
		best, bestScore := 0, 1<<30
		for i, f := range live {
			fr := fileRow(s, c, f)
			v.Files = append(v.Files, DupFileView{FileRow: fr})
			sc := keepScore(filePath(c, f))*1000000 + 0
			if sc < bestScore || (sc == bestScore && f.Mod < live[best].Mod) {
				best, bestScore = i, sc
			}
		}
		v.Files[best].Keep = true
		wasted += v.Wasted
		views = append(views, v)
	}
	sort.Slice(views, func(i, j int) bool { return views[i].Wasted > views[j].Wasted })
	if len(views) > 500 {
		views = views[:500]
	}
	res["groups"] = views
	res["wasted"] = wasted
	writeJSON(w, res)
}

// ---------------------------------------------------------------------------
// 지난 분석과 비교
// ---------------------------------------------------------------------------

func (a *App) hSnapshots(w http.ResponseWriter, r *http.Request) {
	s, _, unlock := a.lockTree()
	defer unlock()
	if s == nil {
		jsonErr(w, 409, notReady)
		return
	}
	out := []SnapInfo{}
	for _, sn := range listSnapshots(s.RootPath) {
		if sn.Time != s.Finished.Unix() {
			out = append(out, sn)
		}
	}
	writeJSON(w, out)
}

type cmpN struct {
	name   string
	old    int64
	cur    int64
	id     int32
	hasCur bool
	kids   map[string]*cmpN
}

type ChangeItem struct {
	ID     int32  `json:"id"`
	Name   string `json:"name"`
	Path   string `json:"path"`
	Old    int64  `json:"old"`
	Cur    int64  `json:"cur"`
	Delta  int64  `json:"delta"`
	Status string `json:"status"` // new | gone | changed
	Level  int    `json:"level"`
	Kind   string `json:"kind"`
}

func abs64(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

func (a *App) hCompare(w http.ResponseWriter, r *http.Request) {
	s, c, unlock := a.lockTree()
	defer unlock()
	if s == nil {
		jsonErr(w, 409, notReady)
		return
	}
	var t int64
	if v := r.URL.Query().Get("snap"); v != "" {
		t, _ = strconv.ParseInt(v, 10, 64)
	} else {
		for _, sn := range listSnapshots(s.RootPath) {
			if sn.Time != s.Finished.Unix() {
				t = sn.Time
				break
			}
		}
	}
	if t == 0 {
		writeJSON(w, map[string]interface{}{"none": true})
		return
	}
	snap, err := loadSnapshot(s.RootPath, t)
	if err != nil {
		jsonErr(w, 404, "이전 분석 기록을 읽을 수 없습니다.")
		return
	}
	key := func(n string) string {
		if runtime.GOOS == "linux" {
			return n
		}
		return strings.ToLower(n)
	}
	root := &cmpN{old: snap.Size, cur: s.Root.Size, hasCur: true, kids: map[string]*cmpN{}}
	for rel, sz := range snap.Entries {
		n := root
		for _, part := range strings.Split(rel, "/") {
			ch := n.kids[key(part)]
			if ch == nil {
				ch = &cmpN{name: part, id: -1, kids: map[string]*cmpN{}}
				n.kids[key(part)] = ch
			}
			n = ch
		}
		n.old = sz
	}
	var addCur func(n *Node, cn *cmpN)
	addCur = func(n *Node, cn *cmpN) {
		for _, ch := range n.Children {
			k := cn.kids[key(ch.Name)]
			if k == nil {
				if ch.Size < MB {
					continue
				}
				k = &cmpN{name: ch.Name, id: -1, kids: map[string]*cmpN{}}
				cn.kids[key(ch.Name)] = k
			}
			k.cur, k.id, k.hasCur = ch.Size, ch.ID, true
			addCur(ch, k)
		}
	}
	addCur(s.Root, root)

	thr := 20 * MB
	if t := s.Root.Size / 5000; t > thr {
		thr = t
	}
	var grow, shrink []ChangeItem
	var rec func(cn *cmpN, path string, onlySign int)
	rec = func(cn *cmpN, path string, onlySign int) {
		d := cn.cur - cn.old
		var big []*cmpN
		dominant := false
		for _, k := range cn.kids {
			kd := k.cur - k.old
			if abs64(kd) >= thr {
				big = append(big, k)
				if (kd > 0) == (d > 0) && abs64(kd)*2 >= abs64(d) {
					dominant = true
				}
			}
		}
		reported := false
		if cn != root && abs64(d) >= thr && !dominant && (onlySign == 0 || (d > 0) == (onlySign > 0)) {
			it := ChangeItem{ID: cn.id, Name: cn.name, Path: path, Old: cn.old, Cur: cn.cur, Delta: d, Status: "changed", Level: -1}
			if cn.old == 0 {
				it.Status = "new"
			}
			if !cn.hasCur {
				it.Status, it.ID = "gone", -1
			} else if n := s.NodeByID(int(cn.id)); n != nil {
				res := c.Classify(n)
				it.Level, it.Kind = res.Level, res.Kind
			}
			if d > 0 {
				grow = append(grow, it)
			} else {
				shrink = append(shrink, it)
			}
			reported = true
		}
		for _, k := range big {
			sign := 0
			if reported { // 이미 보고한 폴더 안에서는 반대 방향 변화만 더 찾음
				if d > 0 {
					sign = -1
				} else {
					sign = 1
				}
			}
			rec(k, filepath.Join(path, k.name), sign)
		}
	}
	rec(root, s.RootPath, 0)
	sort.Slice(grow, func(i, j int) bool { return grow[i].Delta > grow[j].Delta })
	sort.Slice(shrink, func(i, j int) bool { return shrink[i].Delta < shrink[j].Delta })
	if len(grow) > 100 {
		grow = grow[:100]
	}
	if len(shrink) > 100 {
		shrink = shrink[:100]
	}
	writeJSON(w, map[string]interface{}{
		"snap": t, "oldSize": snap.Size, "curSize": s.Root.Size, "delta": s.Root.Size - snap.Size,
		"oldFiles": snap.Files, "curFiles": s.Root.NFiles, "grow": grow, "shrink": shrink, "threshold": thr,
	})
}

// ---------------------------------------------------------------------------
// 지운 프로그램의 찌꺼기
// ---------------------------------------------------------------------------

func normName(s string) string {
	s = strings.ToLower(s)
	for _, suf := range []string{" incorporated", " inc.", " inc", " corporation", " corp.", " corp", " co., ltd.", " co.,ltd.",
		" co., ltd", " ltd.", " ltd", " llc", " gmbh", " s.r.o.", " limited", " software", " technologies", " co."} {
		s = strings.TrimSuffix(s, suf)
	}
	var b strings.Builder
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// 이름이 비슷한 설치 프로그램이 있으면 '사용 중'으로 봄 (헷갈리면 찌꺼기로 보지 않는 쪽으로)
func programKeys(progs []Program) []string {
	seen := map[string]bool{}
	var keys []string
	add := func(s string) {
		k := normName(s)
		if len(k) >= 3 && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for _, p := range progs {
		add(p.Name)
		add(p.Publisher)
		if p.Location != "" {
			add(filepath.Base(p.Location))
		}
		if f := strings.Fields(p.Name); len(f) > 0 && len(f[0]) >= 4 {
			add(f[0])
		}
		if p.BundleID != "" {
			add(p.BundleID)
			for _, part := range strings.Split(p.BundleID, ".") {
				switch part {
				case "com", "org", "net", "app", "io", "co", "inc", "mac", "macos", "desktop", "client":
					continue
				}
				if len(part) >= 4 {
					add(part)
				}
			}
		}
	}
	return keys
}

func matchesProgram(folder string, keys []string) bool {
	f := normName(strings.TrimSuffix(strings.TrimSuffix(folder, ".savedState"), ".savedstate"))
	if len(f) < 3 {
		return true
	}
	for _, k := range keys {
		if strings.Contains(f, k) || (len(f) >= 4 && strings.Contains(k, f)) {
			return true
		}
	}
	return false
}

var leftoverIgnore = map[string]bool{}

func init() {
	for _, n := range strings.Split("microsoft,packages,temp,programs,comms,connecteddevicesplatform,d3dscache,crashdumps,"+
		"placeholdertilelogofolder,virtualstore,publishers,isolatedstorage,assembly,history,microsofthelp,windows,"+
		"windowsdefender,windowsnt,windowsmail,windowsmediaplayer,windowsphotoviewer,windowssidebar,windowsportabledevices,"+
		"windowspowershell,internetexplorer,commonfiles,modifiablewindowsapps,windowsapps,uninstallinformation,"+
		"referenceassemblies,msbuild,dotnet,packagecache,regid199106commicrosoft,usoprivate,usoshared,softwaredistribution,"+
		"ssh,desktop,documents,start menu,startmenu,templates,favorites,application data,applicationdata,ntuser,"+
		"default,public,peernetworking,sru,wer,diagnosis,clicktorun,ssl,oem,"+
		"apple,addressbook,callhistorydb,callhistorytransactions,cloudkit,clouddocs,crashreporter,dock,familycircle,fileprovider,"+
		"icloud,knowledge,mobilesync,siri,syncservices,ubiquity,com,accounts,animoji,containermanager,"+
		"homeenergyd,metadata,geoservices,familysettings,identityservices,quicklook,spotlight,locationaccessstore", ",") {
		leftoverIgnore[normName(n)] = true
	}
}

type LeftoverRow struct {
	Row
	Area string `json:"area"`
}

func (a *App) hLeftovers(w http.ResponseWriter, r *http.Request) {
	roots := leftoverRoots()
	if len(roots) == 0 {
		writeJSON(w, map[string]interface{}{"unsupported": true})
		return
	}
	progs, _, err := listPrograms()
	if err != nil || len(progs) == 0 {
		jsonErr(w, 500, "설치된 프로그램 목록을 읽을 수 없어 찌꺼기를 판단할 수 없습니다.")
		return
	}
	keys := programKeys(progs)
	s, c, unlock := a.lockTree()
	defer unlock()
	if s == nil {
		jsonErr(w, 409, notReady)
		return
	}
	cut := time.Now().AddDate(0, 0, -60).Unix()
	rows := []LeftoverRow{}
	var missing []string
	var total int64
	for _, rt := range roots {
		n := s.FindNode(rt.Path)
		if n == nil {
			missing = append(missing, rt.Path)
			continue
		}
		for _, ch := range n.Children {
			if ch.Size < MB || ch.Newest > cut {
				continue
			}
			if leftoverIgnore[normName(ch.Name)] || strings.HasPrefix(strings.ToLower(ch.Name), "com.apple") {
				continue
			}
			res := c.Classify(ch)
			if res.Source == "rule" { // 이미 무엇인지 아는 폴더
				continue
			}
			if matchesProgram(ch.Name, keys) {
				continue
			}
			rw := row(c, ch, s.Root.Size, true)
			rw.Kind = "설치 목록에 없는 프로그램의 폴더 (추정)"
			p := c.Policy(ch)
			rw.Del = &p
			rows = append(rows, LeftoverRow{Row: rw, Area: rt.Label})
			total += ch.Size
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Size > rows[j].Size })
	writeJSON(w, map[string]interface{}{"rows": rows, "total": total, "missing": missing, "programs": len(progs)})
}

type leftRoot struct {
	Label string
	Path  string
}
