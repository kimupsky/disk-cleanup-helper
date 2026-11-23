// 디스크 정리 도우미
// 내 컴퓨터에서 어떤 폴더가 용량을 많이 차지하는지, 그 폴더가 무엇인지, 지워도 되는지 알려 주는 앱.
package main

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed web
var webFS embed.FS

const appVersion = "2.0.0"

type App struct {
	token string
	port  int
	url   string

	mu      sync.Mutex
	scanner *Scanner
	clf     *Classifier
	cands   []Cand
	prev    *SnapInfo    // 이번 분석 직전의 분석 기록
	treeMu  sync.RWMutex // 삭제·복원(쓰기)와 화면 조회(읽기)가 겹치지 않도록

	settings *SettingsStore
	history  *History
	dups     *DupJob

	quit      chan struct{}
	once      sync.Once
	noWindow  bool
	lastPing  atomic.Int64
	byeAt     atomic.Int64
	winExitAt atomic.Int64
	trayOn    atomic.Bool
	alerted   sync.Map // 드라이브 → 마지막 알림 날짜
}

func instancePath() string { return filepath.Join(dataDir(), "instance.json") }

func main() {
	noWindow := flag.Bool("nowindow", false, "창을 띄우지 않고 주소만 출력")
	trayOnly := flag.Bool("tray", false, "창 없이 트레이로 시작")
	port := flag.Int("port", 0, "사용할 포트 (0 = 자동)")
	flag.Parse()

	// 이미 실행 중이면 그 앱의 창을 열고 끝냄
	if !*noWindow && !*trayOnly && handOffToRunning() {
		return
	}

	app := &App{quit: make(chan struct{}), noWindow: *noWindow, settings: loadSettings(), history: loadHistory()}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	app.token = hex.EncodeToString(b)

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		fmt.Fprintln(os.Stderr, "서버를 시작할 수 없습니다:", err)
		os.Exit(1)
	}
	app.port = ln.Addr().(*net.TCPAddr).Port
	app.url = fmt.Sprintf("http://127.0.0.1:%d/?t=%s", app.port, app.token)

	srv := &http.Server{Handler: app.routes()}
	go func() { _ = srv.Serve(ln) }()
	fmt.Println("디스크 정리 도우미:", app.url)

	if !*noWindow {
		_ = writeJSONFile(instancePath(), map[string]interface{}{"port": app.port, "token": app.token, "pid": os.Getpid()})
		defer os.Remove(instancePath())
		st := app.settings.Get()
		if (st.Tray || *trayOnly) && trayAvailable() {
			app.startTray()
		}
		if !*trayOnly {
			app.openWindow()
		}
		go app.watchdog()
		go app.alertLoop()
	}

	<-app.quit
	stopTray()
	_ = srv.Close()
}

// handOffToRunning: 실행 중인 앱이 있으면 창을 열어 달라고 부탁
func handOffToRunning() bool {
	var inst struct {
		Port  int    `json:"port"`
		Token string `json:"token"`
	}
	if readJSONFile(instancePath(), &inst) != nil || inst.Port == 0 {
		return false
	}
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/show", inst.Port), strings.NewReader("{}"))
	req.Header.Set("X-Token", inst.Token)
	cl := &http.Client{Timeout: 3 * time.Second}
	resp, err := cl.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == 200
}

func (a *App) openWindow() {
	a.winExitAt.Store(0)
	a.byeAt.Store(0)
	cmd, err := launchWindow(a.url)
	if err != nil {
		fmt.Fprintln(os.Stderr, "창을 열 수 없습니다. 브라우저에서 위 주소를 여세요:", err)
	}
	if cmd != nil {
		go func() {
			_ = cmd.Wait()
			a.winExitAt.Store(time.Now().UnixMilli())
		}()
	}
}

func (a *App) shutdown() { a.once.Do(func() { close(a.quit) }) }

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// watchdog: 창이 닫히면 프로그램을 끝냄 (트레이 상주 중이면 계속 실행)
func (a *App) watchdog() {
	start := time.Now()
	for {
		time.Sleep(time.Second)
		if a.trayOn.Load() {
			continue
		}
		now := time.Now().UnixMilli()
		last := a.lastPing.Load()
		bye := a.byeAt.Load()
		if bye != 0 && now-bye > 4000 && last < bye {
			a.shutdown()
			return
		}
		if ex := a.winExitAt.Load(); ex != 0 && now-max64(last, ex) > 20000 {
			a.shutdown()
			return
		}
		if last == 0 && time.Since(start) > 5*time.Minute {
			a.shutdown()
			return
		}
		if last != 0 && now-last > int64(3*time.Minute/time.Millisecond) {
			a.shutdown()
			return
		}
	}
}

// alertLoop: 트레이 상주 중 디스크가 설정한 비율 이상 차면 알림 (드라이브마다 하루 한 번)
func (a *App) alertLoop() {
	time.Sleep(time.Minute)
	for {
		a.checkDisks(false)
		time.Sleep(30 * time.Minute)
	}
}

func (a *App) checkDisks(force bool) {
	st := a.settings.Get()
	if !a.trayOn.Load() || (!st.Alert && !force) {
		return
	}
	today := time.Now().Format("2006-01-02")
	var lines []string
	for _, l := range quickLocations() {
		if l.Path == homeDir && len(quickLocations()) > 1 && strings.HasSuffix(l.Label, "폴더") {
			continue
		}
		total, free, err := diskUsage(l.Path)
		if err != nil || total == 0 {
			continue
		}
		pct := int((total - free) * 100 / total)
		if pct < st.AlertPercent && !force {
			continue
		}
		if !force {
			if v, ok := a.alerted.Load(l.Path); ok && v.(string) == today {
				continue
			}
			a.alerted.Store(l.Path, today)
		}
		lines = append(lines, fmt.Sprintf("%s %d%% 사용 · 남은 공간 %s", l.Label, pct, humanSize(int64(free))))
	}
	if len(lines) > 0 {
		title := "디스크 공간이 부족해요"
		if force {
			title = "디스크 상태"
		}
		trayNotify(title, strings.Join(lines, "\n"))
	} else if force {
		trayNotify("디스크 상태", "모든 드라이브에 여유 공간이 충분합니다.")
	}
}

// ---------------------------------------------------------------------------
// 라우팅
// ---------------------------------------------------------------------------

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(sub))
	mux.Handle("/", a.hostCheck(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			a.serveIndex(w)
			return
		}
		files.ServeHTTP(w, r)
	})))
	api := map[string]http.HandlerFunc{
		"info": a.hInfo, "disk": a.hDisk, "browse": a.hBrowse, "scan": a.hScan, "stop": a.hStop,
		"progress": a.hProgress, "summary": a.hSummary, "children": a.hChildren, "node": a.hNode,
		"file": a.hFile, "hotspots": a.hHotspots, "candidates": a.hCandidates, "files": a.hFiles,
		"open": a.hOpen, "elevate": a.hElevate, "ping": a.hPing, "bye": a.hBye, "show": a.hShow,
		"delete": a.hDelete, "history": a.hHistory, "restore": a.hRestore,
		"settings": a.hSettings, "old": a.hOld, "dups": a.hDups, "dups/start": a.hDupsStart, "dups/cancel": a.hDupsCancel,
		"snapshots": a.hSnapshots, "compare": a.hCompare, "programs": a.hPrograms, "uninstall": a.hUninstall,
		"leftovers": a.hLeftovers, "tools": a.hTools, "tool": a.hTool,
	}
	for name, h := range api {
		mux.Handle("/api/"+name, a.hostCheck(a.tokenCheck(h)))
	}
	return mux
}

// 저장된 테마를 미리 넣어 두어 처음 그릴 때 깜빡이지 않게
func (a *App) serveIndex(w http.ResponseWriter) {
	b, err := webFS.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, "not found", 404)
		return
	}
	theme := a.settings.Get().Theme
	b = bytes.Replace(b, []byte(`data-theme="system"`), []byte(`data-theme="`+theme+`"`), 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}

// DNS 리바인딩 방지: 127.0.0.1/localhost 로 들어온 요청만 허용
func (a *App) hostCheck(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if i := strings.LastIndexByte(host, ':'); i >= 0 {
			host = host[:i]
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		h.ServeHTTP(w, r)
	})
}

// 다른 웹사이트가 내 파일 목록을 읽지 못하도록 실행할 때마다 바뀌는 토큰 확인
func (a *App) tokenCheck(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t := r.Header.Get("X-Token")
		if t == "" {
			t = r.URL.Query().Get("t")
		}
		if t != a.token {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}
