package main

import (
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ---------------------------------------------------------------------------
// 파일 종류 분류
// ---------------------------------------------------------------------------

const nCat = 8

var catNames = [nCat]string{"영상", "이미지", "음악", "문서", "압축·설치 파일", "프로그램·게임", "개발·코드", "기타"}

var extCat = map[string]int{}

func init() {
	groups := map[int]string{
		0: "mp4 mkv avi mov wmv flv webm m4v ts mts m2ts 3gp mpg mpeg vob",
		1: "jpg jpeg png gif bmp tif tiff heic heif webp raw cr2 cr3 nef arw dng orf rw2 psd ai svg ico",
		2: "mp3 wav flac aac m4a ogg wma opus aiff alac mid midi",
		3: "pdf doc docx xls xlsx xlsm ppt pptx hwp hwpx txt rtf odt ods odp csv md key pages numbers epub",
		4: "zip rar 7z tar gz tgz bz2 xz zst alz egg iso dmg img msi msix pkg cab deb rpm appimage",
		5: "exe dll sys so dylib ocx drv pak vpk uasset ubulk utoc ucas bundle unity3d assets forge wad bsa ba2 big",
		6: "py pyc pyd js mjs cjs ts tsx jsx java class jar c cc cpp h hpp cs go rs rb php html css scss json " +
			"xml yml yaml lock map wasm ipynb sql o obj lib a pdb whl node",
	}
	for i, s := range groups {
		for _, e := range strings.Fields(s) {
			extCat[e] = i
		}
	}
}

func extOf(name string) string {
	i := strings.LastIndexByte(name, '.')
	if i <= 0 {
		return ""
	}
	return strings.ToLower(name[i+1:])
}

func catOf(name string) int {
	if c, ok := extCat[extOf(name)]; ok {
		return c
	}
	return 7
}

// ---------------------------------------------------------------------------
// 폴더 트리
// ---------------------------------------------------------------------------

type Node struct {
	ID        int32
	Name      string
	Parent    *Node
	Children  []*Node
	Own       int64 // 이 폴더에 바로 있는 파일 용량
	NOwn      int64
	Size      int64 // 하위 포함 전체 용량
	NFiles    int64
	NDirs     int64
	Comp      [nCat]int64
	Errs      int64
	Newest    int64 // 하위 포함 가장 최근에 수정된 파일의 시각 (유닉스 초)
	OwnNewest int64
	Deleted   bool // 휴지통으로 보내서 트리에서 빠짐
}

// FileRec: 1MB 이상 파일 (큰 파일·오래된 파일·중복 파일 찾기에 사용)
type FileRec struct {
	ID      int32
	Size    int64
	Mod     int64 // 수정 시각
	Used    int64 // 마지막 사용(접근·수정 중 늦은 쪽)
	Name    string
	Node    *Node
	Deleted bool
}

type dirEntry struct {
	Name  string
	Dir   bool
	Size  int64
	Mod   int64
	Atime int64
	Dev   uint64
	Ino   uint64
	Nlink uint64
}

type job struct {
	n    *Node
	path string
}

const (
	fileMin  = 1 << 20 // 1MB 이상만 목록에 보관
	maxFiles = 2000000
)

type Scanner struct {
	RootPath string
	Root     *Node
	nodes    []*Node
	Files    []*FileRec
	bySize   []*FileRec

	files, dirs, bytes, errors atomic.Int64
	current                    atomic.Value
	stopFlag                   atomic.Bool
	done                       atomic.Bool
	Stopped                    bool
	started                    time.Time
	Finished                   time.Time
	Elapsed                    time.Duration

	mu      sync.Mutex
	cond    *sync.Cond
	queue   []job
	pending int
	skip    map[string]bool

	linkMu sync.Mutex
	links  map[[2]uint64]bool
}

func NewScanner(root string) *Scanner {
	s := &Scanner{RootPath: root, links: map[[2]uint64]bool{}, skip: skipDirs(root)}
	s.current.Store(root)
	s.started = time.Now()
	return s
}

func (s *Scanner) Stop() {
	s.stopFlag.Store(true)
	s.mu.Lock()
	if s.cond != nil {
		s.cond.Broadcast()
	}
	s.mu.Unlock()
}

func (s *Scanner) ElapsedNow() time.Duration {
	if s.done.Load() {
		return s.Elapsed
	}
	return time.Since(s.started)
}

func (s *Scanner) NodeByID(id int) *Node {
	if !s.done.Load() || id < 0 || id >= len(s.nodes) {
		return nil
	}
	n := s.nodes[id]
	if !attached(n) {
		return nil
	}
	return n
}

func (s *Scanner) FileByID(id int) *FileRec {
	if !s.done.Load() || id < 0 || id >= len(s.Files) {
		return nil
	}
	f := s.Files[id]
	if f.Deleted || !attached(f.Node) {
		return nil
	}
	return f
}

// attached: 지워진 폴더(또는 그 안)에 있지 않은지
func attached(n *Node) bool {
	for x := n; x != nil; x = x.Parent {
		if x.Deleted {
			return false
		}
	}
	return true
}

// LiveFiles: 남아 있는 파일을 큰 순서로
func (s *Scanner) LiveFiles(fn func(f *FileRec) bool) {
	for _, f := range s.bySize {
		if f.Deleted || !attached(f.Node) {
			continue
		}
		if !fn(f) {
			return
		}
	}
}

func (s *Scanner) Run() {
	s.started = time.Now()
	root := &Node{ID: 0, Name: s.RootPath}
	s.mu.Lock()
	s.Root = root
	s.nodes = []*Node{root}
	s.queue = []job{{root, s.RootPath}}
	s.pending = 1
	s.cond = sync.NewCond(&s.mu)
	s.mu.Unlock()

	workers := runtime.NumCPU() * 2
	if workers < 4 {
		workers = 4
	}
	if workers > 16 {
		workers = 16
	}
	lists := make([][]*FileRec, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s.worker(&lists[i])
		}(i)
	}
	wg.Wait()
	s.Stopped = s.stopFlag.Load()

	aggregate(root)

	for _, l := range lists {
		s.Files = append(s.Files, l...)
	}
	for i, f := range s.Files {
		f.ID = int32(i)
	}
	s.resort()
	s.Finished = time.Now()
	s.Elapsed = time.Since(s.started)
	s.done.Store(true)
}

func (s *Scanner) resort() {
	s.bySize = append(s.bySize[:0], s.Files...)
	sort.Slice(s.bySize, func(i, j int) bool { return s.bySize[i].Size > s.bySize[j].Size })
}

func (s *Scanner) worker(list *[]*FileRec) {
	for {
		s.mu.Lock()
		for len(s.queue) == 0 && s.pending > 0 && !s.stopFlag.Load() {
			s.cond.Wait()
		}
		if len(s.queue) == 0 || s.stopFlag.Load() {
			s.cond.Broadcast()
			s.mu.Unlock()
			return
		}
		j := s.queue[len(s.queue)-1]
		s.queue = s.queue[:len(s.queue)-1]
		s.mu.Unlock()

		kids := s.process(j, list)

		s.mu.Lock()
		for _, k := range kids {
			k.n.ID = int32(len(s.nodes))
			s.nodes = append(s.nodes, k.n)
		}
		s.queue = append(s.queue, kids...)
		s.pending += len(kids) - 1
		if len(kids) > 0 || s.pending == 0 {
			s.cond.Broadcast()
		}
		s.mu.Unlock()
	}
}

func (s *Scanner) process(j job, list *[]*FileRec) []job {
	n := j.n
	s.current.Store(j.path)
	ents, err := listDir(j.path)
	if err != nil {
		n.Errs++
		s.errors.Add(1)
	}
	var kids []job
	var nf, nb int64
	for _, e := range ents {
		if e.Dir {
			full := filepath.Join(j.path, e.Name)
			if s.skip[full] {
				continue
			}
			c := &Node{Name: e.Name, Parent: n}
			n.Children = append(n.Children, c)
			kids = append(kids, job{c, full})
			continue
		}
		if e.Nlink > 1 {
			key := [2]uint64{e.Dev, e.Ino}
			s.linkMu.Lock()
			seen := s.links[key]
			s.links[key] = true
			s.linkMu.Unlock()
			if seen {
				continue
			}
		}
		n.Own += e.Size
		n.NOwn++
		n.Comp[catOf(e.Name)] += e.Size
		if e.Mod > n.OwnNewest {
			n.OwnNewest = e.Mod
		}
		nf++
		nb += e.Size
		if e.Size >= fileMin && len(*list) < maxFiles/4 {
			used := e.Mod
			if e.Atime > used {
				used = e.Atime
			}
			*list = append(*list, &FileRec{Size: e.Size, Mod: e.Mod, Used: used, Name: e.Name, Node: n})
		}
	}
	s.files.Add(nf)
	s.bytes.Add(nb)
	s.dirs.Add(int64(len(kids)))
	return kids
}

func aggregate(n *Node) {
	n.Newest = n.OwnNewest
	for _, c := range n.Children {
		aggregate(c)
		n.Size += c.Size
		n.NFiles += c.NFiles
		n.NDirs += c.NDirs + 1
		n.Errs += c.Errs
		if c.Newest > n.Newest {
			n.Newest = c.Newest
		}
		for i := 0; i < nCat; i++ {
			n.Comp[i] += c.Comp[i]
		}
	}
	n.Size += n.Own
	n.NFiles += n.NOwn
}

// FindNode: 경로로 노드 찾기 (분석한 범위 밖이면 nil)
func (s *Scanner) FindNode(path string) *Node {
	root := s.Root
	if !underPath(path, s.RootPath) {
		return nil
	}
	rel := strings.TrimLeft(path[len(strings.TrimRight(s.RootPath, `/\`)):], `/\`)
	n := root
	if rel == "" {
		return n
	}
	for _, part := range strings.FieldsFunc(rel, func(r rune) bool { return r == '/' || r == '\\' }) {
		var next *Node
		for _, ch := range n.Children {
			if pathEq(ch.Name, part) {
				next = ch
				break
			}
		}
		if next == nil {
			return nil
		}
		n = next
	}
	return n
}

// ---------------------------------------------------------------------------
// 삭제·복원 후 트리 갱신
// ---------------------------------------------------------------------------

func adjust(n *Node, dSize, dFiles, dDirs int64, dComp [nCat]int64) {
	for x := n; x != nil; x = x.Parent {
		x.Size += dSize
		x.NFiles += dFiles
		x.NDirs += dDirs
		for i := 0; i < nCat; i++ {
			x.Comp[i] += dComp[i]
		}
	}
}

func negComp(c [nCat]int64) [nCat]int64 {
	for i := range c {
		c[i] = -c[i]
	}
	return c
}

// underPath: p 가 dir 이거나 dir 안에 있는지
func underPath(p, dir string) bool {
	if pathEq(p, dir) {
		return true
	}
	d := strings.TrimRight(dir, `/\`)
	if d == "" { // 루트 "/"
		return strings.HasPrefix(p, "/")
	}
	return len(p) > len(d)+1 && pathEq(p[:len(d)], d) && (p[len(d)] == '/' || p[len(d)] == '\\')
}

// DetachNode: 폴더가 통째로 사라졌을 때
func (s *Scanner) DetachNode(n *Node) {
	p := n.Parent
	if p == nil {
		return
	}
	for i, ch := range p.Children {
		if ch == n {
			p.Children = append(p.Children[:i], p.Children[i+1:]...)
			break
		}
	}
	n.Deleted = true
	adjust(p, -n.Size, -n.NFiles, -(n.NDirs + 1), negComp(n.Comp))
}

// RemoveFile: 목록에 있는 파일 하나가 사라졌을 때
func (s *Scanner) RemoveFile(f *FileRec) {
	n := f.Node
	n.Own -= f.Size
	n.NOwn--
	var dc [nCat]int64
	dc[catOf(f.Name)] = -f.Size
	adjust(n, -f.Size, -1, 0, dc)
	f.Deleted = true
}

// Rescan: 일부만 지워졌거나 내용만 비웠거나 복원했을 때 그 폴더를 다시 재서 반영
func (s *Scanner) Rescan(n *Node, path string) {
	sub := NewScanner(path)
	sub.skip = s.skip
	sub.Run()
	nr := sub.Root
	dSize, dFiles, dDirs := nr.Size-n.Size, nr.NFiles-n.NFiles, nr.NDirs-n.NDirs
	var dc [nCat]int64
	for i := range dc {
		dc[i] = nr.Comp[i] - n.Comp[i]
	}
	for _, ch := range n.Children {
		ch.Deleted = true
	}
	n.Children = nr.Children
	for _, ch := range n.Children {
		ch.Parent = n
	}
	var assign func(x *Node)
	assign = func(x *Node) {
		for _, ch := range x.Children {
			ch.ID = int32(len(s.nodes))
			s.nodes = append(s.nodes, ch)
			assign(ch)
		}
	}
	assign(n)
	n.Own, n.NOwn, n.Size, n.NFiles, n.NDirs, n.Comp, n.Errs = nr.Own, nr.NOwn, nr.Size, nr.NFiles, nr.NDirs, nr.Comp, nr.Errs
	n.Newest, n.OwnNewest = nr.Newest, nr.OwnNewest
	if n.Parent != nil {
		adjust(n.Parent, dSize, dFiles, dDirs, dc)
		for x := n.Parent; x != nil; x = x.Parent {
			if n.Newest > x.Newest {
				x.Newest = n.Newest
			}
		}
	}
	// 이 폴더에 바로 있던 파일 기록은 새로 잰 것으로 바꿈 (하위 폴더 파일은 노드가 빠지면서 자동 제외)
	for _, f := range s.Files {
		if f.Node == n {
			f.Deleted = true
		}
	}
	for _, f := range sub.Files {
		if f.Node == nr {
			f.Node = n
		}
		f.ID = int32(len(s.Files))
		s.Files = append(s.Files, f)
	}
	s.resort()
}
