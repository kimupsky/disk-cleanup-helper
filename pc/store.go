package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// 앱 데이터 폴더 (설정, 정리 기록, 분석 기록)
// ---------------------------------------------------------------------------

func dataDir() string {
	var base string
	switch runtime.GOOS {
	case "windows":
		base = os.Getenv("LOCALAPPDATA")
		if base == "" {
			base = filepath.Join(homeDir, "AppData", "Local")
		}
	case "darwin":
		base = filepath.Join(homeDir, "Library", "Application Support")
	default:
		base = os.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			base = filepath.Join(homeDir, ".config")
		}
	}
	d := filepath.Join(base, "DiskCleanupHelper")
	_ = os.MkdirAll(d, 0o755)
	return d
}

func readJSONFile(path string, v interface{}) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// writeJSONFile: 임시 파일에 쓴 뒤 바꿔치기 (쓰다가 꺼져도 망가지지 않게)
func writeJSONFile(path string, v interface{}) error {
	b, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ---------------------------------------------------------------------------
// 설정
// ---------------------------------------------------------------------------

type Settings struct {
	Theme        string `json:"theme"`        // system | light | dark
	Tray         bool   `json:"tray"`         // 창을 닫아도 트레이에 남기
	Autostart    bool   `json:"autostart"`    // 컴퓨터 시작 시 트레이로 실행
	Alert        bool   `json:"alert"`        // 디스크가 차면 알림
	AlertPercent int    `json:"alertPercent"` // 알림 기준 (%)
	TreeSort     string `json:"treeSort"`     // size | name | newest | oldest
	OldDays      int    `json:"oldDays"`
	OldMinMB     int    `json:"oldMinMB"`
	DupMinMB     int    `json:"dupMinMB"`
}

func defaultSettings() Settings {
	return Settings{Theme: "system", Alert: true, AlertPercent: 90, TreeSort: "size", OldDays: 365, OldMinMB: 100, DupMinMB: 1}
}

func (s *Settings) normalize() {
	d := defaultSettings()
	switch s.Theme {
	case "system", "light", "dark":
	default:
		s.Theme = d.Theme
	}
	switch s.TreeSort {
	case "size", "name", "newest", "oldest":
	default:
		s.TreeSort = d.TreeSort
	}
	if s.AlertPercent < 50 || s.AlertPercent > 99 {
		s.AlertPercent = d.AlertPercent
	}
	if s.OldDays <= 0 {
		s.OldDays = d.OldDays
	}
	if s.OldMinMB <= 0 {
		s.OldMinMB = d.OldMinMB
	}
	if s.DupMinMB <= 0 {
		s.DupMinMB = d.DupMinMB
	}
	if !s.Tray {
		s.Autostart = false
	}
}

type SettingsStore struct {
	mu   sync.Mutex
	s    Settings
	path string
}

func loadSettings() *SettingsStore {
	st := &SettingsStore{path: filepath.Join(dataDir(), "settings.json"), s: defaultSettings()}
	_ = readJSONFile(st.path, &st.s)
	st.s.normalize()
	return st
}

func (st *SettingsStore) Get() Settings {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.s
}

func (st *SettingsStore) Set(ns Settings) Settings {
	ns.normalize()
	st.mu.Lock()
	st.s = ns
	_ = writeJSONFile(st.path, st.s)
	st.mu.Unlock()
	return ns
}

// ---------------------------------------------------------------------------
// 정리 기록
// ---------------------------------------------------------------------------

type HistEntry struct {
	Path string `json:"path"`          // 원래 위치
	Ref  string `json:"ref,omitempty"` // 휴지통 안 위치 (복원에 사용)
}

type HistItem struct {
	Name       string      `json:"name"`
	Path       string      `json:"path"`
	Kind       string      `json:"kind"`
	Level      int         `json:"level"`
	Mode       string      `json:"mode"` // folder | contents | file | app
	Freed      int64       `json:"freed"`
	Entries    []HistEntry `json:"entries"`
	Truncated  bool        `json:"truncated,omitempty"`
	RestoredAt int64       `json:"restoredAt,omitempty"`
}

type HistAction struct {
	ID     string      `json:"id"`
	Time   int64       `json:"time"`
	Source string      `json:"source"` // 정리 | 중복 파일 | 오래된 파일 | 프로그램 제거 ...
	Root   string      `json:"root"`
	Freed  int64       `json:"freed"`
	Items  []*HistItem `json:"items"`
}

const maxHistActions = 300
const maxHistEntries = 20000

type History struct {
	mu      sync.Mutex
	path    string
	Actions []*HistAction
}

func loadHistory() *History {
	h := &History{path: filepath.Join(dataDir(), "history.json")}
	_ = readJSONFile(h.path, &h.Actions)
	return h
}

func (h *History) save() { _ = writeJSONFile(h.path, h.Actions) }

func (h *History) Add(a *HistAction) {
	if len(a.Items) == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	a.ID = fmt.Sprintf("%d", time.Now().UnixNano())
	h.Actions = append(h.Actions, a)
	if len(h.Actions) > maxHistActions {
		h.Actions = h.Actions[len(h.Actions)-maxHistActions:]
	}
	h.save()
}

func (h *History) find(id string) *HistAction {
	for _, a := range h.Actions {
		if a.ID == id {
			return a
		}
	}
	return nil
}

// 화면에 보낼 형태 (항목별 휴지통에 남은 개수 포함)
type HistItemView struct {
	Index      int    `json:"index"`
	Name       string `json:"name"`
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	Level      int    `json:"level"`
	Mode       string `json:"mode"`
	Freed      int64  `json:"freed"`
	Total      int    `json:"total"`
	InTrash    int    `json:"inTrash"`
	Truncated  bool   `json:"truncated,omitempty"`
	RestoredAt int64  `json:"restoredAt,omitempty"`
}

type HistActionView struct {
	ID     string         `json:"id"`
	Time   int64          `json:"time"`
	Source string         `json:"source"`
	Root   string         `json:"root"`
	Freed  int64          `json:"freed"`
	Items  []HistItemView `json:"items"`
}

func (h *History) View() []HistActionView {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := []HistActionView{}
	for i := len(h.Actions) - 1; i >= 0; i-- {
		a := h.Actions[i]
		v := HistActionView{ID: a.ID, Time: a.Time, Source: a.Source, Root: a.Root, Freed: a.Freed}
		for j, it := range a.Items {
			iv := HistItemView{Index: j, Name: it.Name, Path: it.Path, Kind: it.Kind, Level: it.Level, Mode: it.Mode,
				Freed: it.Freed, Total: len(it.Entries), Truncated: it.Truncated, RestoredAt: it.RestoredAt}
			for _, e := range it.Entries {
				if e.Ref != "" && refExists(e.Ref) {
					iv.InTrash++
				}
			}
			v.Items = append(v.Items, iv)
		}
		out = append(out, v)
	}
	return out
}

type RestoreResult struct {
	Restored int      `json:"restored"`
	Failed   int      `json:"failed"`
	Missing  int      `json:"missing"`
	Errors   []string `json:"errors,omitempty"`
	Paths    []string `json:"-"`
}

// Restore: 항목(들)을 휴지통에서 원래 자리로
func (h *History) Restore(actionID string, itemIdx []int) (RestoreResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	a := h.find(actionID)
	if a == nil {
		return RestoreResult{}, fmt.Errorf("기록을 찾을 수 없습니다")
	}
	if len(itemIdx) == 0 {
		for i := range a.Items {
			itemIdx = append(itemIdx, i)
		}
	}
	var res RestoreResult
	seenErr := map[string]bool{}
	for _, i := range itemIdx {
		if i < 0 || i >= len(a.Items) {
			continue
		}
		it := a.Items[i]
		ok := 0
		for k := range it.Entries {
			e := &it.Entries[k]
			if e.Ref == "" || !refExists(e.Ref) {
				res.Missing++
				continue
			}
			if err := restoreRef(e.Ref, e.Path); err != nil {
				res.Failed++
				if msg := err.Error(); !seenErr[msg] && len(res.Errors) < 5 {
					seenErr[msg] = true
					res.Errors = append(res.Errors, msg)
				}
				continue
			}
			ok++
			res.Restored++
			res.Paths = append(res.Paths, e.Path)
		}
		if ok > 0 {
			it.RestoredAt = time.Now().Unix()
		}
	}
	h.save()
	return res, nil
}

// ---------------------------------------------------------------------------
// 분석 기록 (지난 분석과 비교)
// ---------------------------------------------------------------------------

type Snapshot struct {
	Root    string           `json:"root"`
	Time    int64            `json:"time"`
	Size    int64            `json:"size"`
	Files   int64            `json:"files"`
	Entries map[string]int64 `json:"entries"` // 상대 경로("/" 구분) → 크기 (1MB 이상 폴더)
}

type SnapInfo struct {
	Time  int64 `json:"time"`
	Size  int64 `json:"size"`
	Files int64 `json:"files"`
}

func snapDir(root string) string {
	key := norm(root)
	var h uint32 = 2166136261
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619
	}
	d := filepath.Join(dataDir(), "snapshots", fmt.Sprintf("%08x", h))
	_ = os.MkdirAll(d, 0o755)
	return d
}

func listSnapshots(root string) []SnapInfo {
	d := snapDir(root)
	ents, _ := os.ReadDir(d)
	var out []SnapInfo
	for _, e := range ents {
		var t int64
		if _, err := fmt.Sscanf(e.Name(), "%d.json", &t); err != nil {
			continue
		}
		var info struct {
			Size  int64 `json:"size"`
			Files int64 `json:"files"`
		}
		_ = readJSONFile(filepath.Join(d, fmt.Sprintf("%d.meta", t)), &info)
		out = append(out, SnapInfo{Time: t, Size: info.Size, Files: info.Files})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return out
}

func loadSnapshot(root string, t int64) (*Snapshot, error) {
	var s Snapshot
	err := readJSONFile(filepath.Join(snapDir(root), fmt.Sprintf("%d.json", t)), &s)
	return &s, err
}

const keepSnapshots = 12

func saveSnapshot(s *Scanner) {
	if s.Stopped {
		return
	}
	snap := Snapshot{Root: s.RootPath, Time: s.Finished.Unix(), Size: s.Root.Size, Files: s.Root.NFiles, Entries: map[string]int64{}}
	var walk func(n *Node, rel string)
	walk = func(n *Node, rel string) {
		for _, c := range n.Children {
			if c.Size < MB {
				continue
			}
			r := c.Name
			if rel != "" {
				r = rel + "/" + c.Name
			}
			snap.Entries[r] = c.Size
			walk(c, r)
		}
	}
	walk(s.Root, "")
	d := snapDir(s.RootPath)
	_ = writeJSONFile(filepath.Join(d, fmt.Sprintf("%d.json", snap.Time)), snap)
	_ = writeJSONFile(filepath.Join(d, fmt.Sprintf("%d.meta", snap.Time)), SnapInfo{snap.Time, snap.Size, snap.Files})
	all := listSnapshots(s.RootPath)
	for i := keepSnapshots; i < len(all); i++ {
		_ = os.Remove(filepath.Join(d, fmt.Sprintf("%d.json", all[i].Time)))
		_ = os.Remove(filepath.Join(d, fmt.Sprintf("%d.meta", all[i].Time)))
	}
}
