package main

import (
	"fmt"
	"net/http"
	"path/filepath"
	"time"
)

type DelResult struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	OK      bool   `json:"ok"`
	Partial bool   `json:"partial"`
	Freed   int64  `json:"freed"`
	Error   string `json:"error,omitempty"`
}

// hDelete: 폴더·파일을 휴지통으로 보내고 정리 기록에 남김
func (a *App) hDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "잘못된 요청")
		return
	}
	var req struct {
		IDs    []int  `json:"ids"`
		Files  []int  `json:"files"`
		Source string `json:"source"`
	}
	readBody(r, &req)
	if req.Source == "" {
		req.Source = "정리"
	}

	a.treeMu.Lock()
	defer a.treeMu.Unlock()
	s, c := a.ready()
	if s == nil {
		jsonErr(w, 409, notReady)
		return
	}
	start := time.Now()
	action := &HistAction{Time: start.Unix(), Source: req.Source, Root: s.RootPath}

	// 대상을 먼저 확정 (지우는 도중 트리가 바뀌므로)
	type nodeT struct {
		n    *Node
		path string
	}
	var nodes []nodeT
	for _, id := range req.IDs {
		if n := s.NodeByID(id); n != nil {
			nodes = append(nodes, nodeT{n, c.Path(n)})
		}
	}
	type fileT struct {
		f    *FileRec
		path string
	}
	var files []fileT
	for _, id := range req.Files {
		if f := s.FileByID(id); f != nil {
			files = append(files, fileT{f, filePath(c, f)})
		}
	}

	var results []DelResult
	var total int64
	for _, t := range nodes {
		n := t.n
		if !attached(n) { // 앞에서 상위 폴더를 이미 지운 경우
			continue
		}
		res := DelResult{Name: n.Name, Path: t.path}
		pol := c.Policy(n)
		if !pol.Allowed {
			res.Error = pol.Reason
			results = append(results, res)
			continue
		}
		cr := c.Classify(n)
		item := &HistItem{Name: n.Name, Path: t.path, Kind: cr.Kind, Level: cr.Level, Mode: pol.Mode}
		before := n.Size
		switch pol.Mode {
		case "contents":
			entries, failed, err := emptyDir(t.path)
			item.Entries = entries
			s.Rescan(n, t.path)
			res.Freed = before - n.Size
			res.OK = failed == 0 && err == nil
			res.Partial = !res.OK && res.Freed > 0
			if err != nil {
				res.Error = fmt.Sprintf("%d개 항목은 지우지 못했습니다 (%s). 관련 프로그램을 종료한 뒤 다시 시도해 보세요.", failed, err.Error())
			}
		default:
			ref, err := trashPath(t.path)
			if !exists(t.path) {
				s.DetachNode(n)
				res.Freed, res.OK = before, true
				item.Entries = []HistEntry{{Path: t.path, Ref: ref}}
			} else {
				s.Rescan(n, t.path)
				res.Freed = before - n.Size
				res.Partial = res.Freed > 0
				msg := "지우지 못했습니다"
				if err != nil {
					msg = err.Error()
				}
				res.Error = msg
			}
		}
		total += res.Freed
		results = append(results, res)
		if len(item.Entries) > 0 {
			item.Freed = res.Freed
			action.Items = append(action.Items, item)
		}
	}
	for _, t := range files {
		f := t.f
		if f.Deleted || !attached(f.Node) {
			continue
		}
		res := DelResult{Name: f.Name, Path: t.path}
		pol := c.FilePolicy(f.Name, f.Node)
		if !pol.Allowed {
			res.Error = pol.Reason
			results = append(results, res)
			continue
		}
		cr := c.ClassifyFile(f.Name, f.Node)
		ref, err := trashPath(t.path)
		if !exists(t.path) {
			s.RemoveFile(f)
			res.OK, res.Freed = true, f.Size
			total += f.Size
			action.Items = append(action.Items, &HistItem{Name: f.Name, Path: t.path, Kind: cr.Kind, Level: cr.Level,
				Mode: "file", Freed: f.Size, Entries: []HistEntry{{Path: t.path, Ref: ref}}})
		} else if err != nil {
			res.Error = err.Error()
		} else {
			res.Error = "지우지 못했습니다"
		}
		results = append(results, res)
	}

	// 휴지통 안 위치 찾기 (Windows) → 기록 저장
	var paths, refs []string
	for _, it := range action.Items {
		for _, e := range it.Entries {
			paths = append(paths, e.Path)
			refs = append(refs, e.Ref)
		}
	}
	resolveRefs(paths, refs, start)
	k := 0
	for _, it := range action.Items {
		for i := range it.Entries {
			it.Entries[i].Ref = refs[k]
			k++
		}
		if len(it.Entries) > maxHistEntries {
			it.Entries, it.Truncated = it.Entries[:maxHistEntries], true
		}
		action.Freed += it.Freed
	}
	a.history.Add(action)
	a.recompute(s)
	writeJSON(w, map[string]interface{}{"results": results, "freed": total, "trash": trashName()})
}

func (a *App) hHistory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, a.history.View())
}

// hRestore: 정리 기록에서 휴지통 항목을 원래 자리로 되돌림
func (a *App) hRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "잘못된 요청")
		return
	}
	var req struct {
		Action string `json:"action"`
		Items  []int  `json:"items"`
	}
	readBody(r, &req)
	res, err := a.history.Restore(req.Action, req.Items)
	if err != nil {
		jsonErr(w, 404, err.Error())
		return
	}
	// 분석 결과에 반영: 되돌린 항목이 들어간 폴더를 다시 잼
	refreshed := false
	if len(res.Paths) > 0 {
		a.treeMu.Lock()
		if s, _ := a.ready(); s != nil {
			targets := map[*Node]string{}
			for _, p := range res.Paths {
				dir := filepath.Dir(p)
				for {
					if n := s.FindNode(dir); n != nil && attached(n) {
						targets[n] = dir
						break
					}
					next := filepath.Dir(dir)
					if next == dir {
						break
					}
					dir = next
				}
			}
			for n, p := range targets {
				covered := false
				for m := range targets {
					if m != n && isAncestor(m, n) {
						covered = true
						break
					}
				}
				if !covered && attached(n) {
					s.Rescan(n, p)
					refreshed = true
				}
			}
			if refreshed {
				a.recompute(s)
			}
		}
		a.treeMu.Unlock()
	}
	writeJSON(w, map[string]interface{}{"restored": res.Restored, "failed": res.Failed, "missing": res.Missing,
		"errors": res.Errors, "refreshed": refreshed})
}

func isAncestor(a, n *Node) bool {
	for x := n.Parent; x != nil; x = x.Parent {
		if x == a {
			return true
		}
	}
	return false
}
