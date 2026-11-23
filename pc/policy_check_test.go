package main

import (
	"strings"
	"testing"
)

func TestKindsExist(t *testing.T) {
	kinds := map[string]bool{}
	for _, r := range rules {
		kinds[r.Kind] = true
	}
	for k := range delPolicyByKind {
		if !kinds[k] {
			t.Errorf("unknown kind in delPolicyByKind: %q", k)
		}
	}
	for k := range delWhyByKind {
		if !kinds[k] {
			t.Errorf("unknown kind in delWhyByKind: %q", k)
		}
	}
}

// 경로 문자열로 노드 체인을 만들어 판단
func chain(root string, rel string) *Node {
	n := &Node{Name: root}
	if rel == "" {
		return n
	}
	for _, part := range strings.Split(rel, `\`) {
		c := &Node{Name: part, Parent: n}
		n.Children = append(n.Children, c)
		n = c
	}
	return n
}

func TestPolicies(t *testing.T) {
	homeN = "c:/users/me"
	cases := []struct {
		rel     string
		allowed bool
		mode    string
	}{
		{`Windows`, false, ""},
		{`Windows\System32`, false, ""},
		{`Windows\Temp`, true, "contents"},
		{`Windows\SoftwareDistribution\Download`, true, "contents"},
		{`Windows\SoftwareDistribution\DataStore`, false, ""},
		{`Windows.old`, false, ""},
		{`$Recycle.Bin`, false, ""},
		{`Program Files\Google`, false, ""},
		{`Program Files (x86)\Steam\steamapps\common`, false, ""},
		{`Program Files (x86)\Steam\steamapps\common\Some Game`, true, "folder"},
		{`Program Files (x86)\Steam\steamapps\shadercache`, true, "contents"},
		{`Program Files\Microsoft VS Code\resources\app\node_modules`, false, ""},
		{`Users`, false, ""},
		{`Users\me`, false, ""},
		{`Users\other\Documents`, false, ""},
		{`Users\me\Downloads`, false, ""},
		{`Users\me\Downloads\setup_files`, true, "folder"},
		{`Users\me\Documents`, false, ""},
		{`Users\me\Documents\카카오톡 받은 파일`, true, "contents"},
		{`Users\me\AppData`, false, ""},
		{`Users\me\AppData\Local`, false, ""},
		{`Users\me\AppData\Local\Temp`, true, "contents"},
		{`Users\me\AppData\Local\Temp\abc`, true, "folder"},
		{`Users\me\AppData\Local\SomeOldApp`, true, "folder"},
		{`Users\me\AppData\Local\Google\Chrome\User Data`, false, ""},
		{`Users\me\AppData\Local\Google\Chrome\User Data\Default`, false, ""},
		{`Users\me\AppData\Local\Google\Chrome\User Data\Default\Cache`, true, "contents"},
		{`Users\me\AppData\Local\Packages\CanonicalGroupLimited.Ubuntu`, false, ""},
		{`Users\me\AppData\Local\Kakao\KakaoTalk`, false, ""},
		{`Users\me\AppData\Local\Programs\Discord`, false, ""},
		{`Users\me\projects\web\node_modules`, true, "folder"},
		{`Users\me\projects\web\.git`, false, ""},
		{`Riot Games\VALORANT`, false, ""},
	}
	for _, tc := range cases {
		c := NewClassifier()
		n := chain(`C:\`, tc.rel)
		// 경로 조합을 Windows 식으로 흉내
		c.paths[n] = `C:\` + tc.rel
		for x := n.Parent; x != nil; x = x.Parent {
			if x.Parent == nil {
				c.paths[x] = `C:\`
			}
		}
		var fill func(x *Node) string
		fill = func(x *Node) string {
			if p, ok := c.paths[x]; ok {
				return p
			}
			p := strings.TrimRight(fill(x.Parent), `\`) + `\` + x.Name
			c.paths[x] = p
			return p
		}
		for x := n; x != nil; x = x.Parent {
			fill(x)
		}
		p := c.Policy(n)
		if p.Allowed != tc.allowed || (tc.allowed && p.Mode != tc.mode) {
			r := c.Classify(n)
			t.Errorf("%-62s allowed=%v mode=%q (want %v %q) level=%s kind=%s reason=%s", tc.rel, p.Allowed, p.Mode, tc.allowed, tc.mode, levelName[r.Level], r.Kind, p.Reason)
		}
	}
}

func TestInside(t *testing.T) {
	homeN = "c:/users/me"
	mkTree := func(root string, rels map[string]int64) (*Node, *Classifier) {
		r := &Node{Name: root}
		idx := map[string]*Node{"": r}
		for rel, sz := range rels {
			cur := ""
			parent := r
			for _, part := range strings.Split(rel, `\`) {
				if cur == "" {
					cur = part
				} else {
					cur += `\` + part
				}
				n, ok := idx[cur]
				if !ok {
					n = &Node{Name: part, Parent: parent}
					parent.Children = append(parent.Children, n)
					idx[cur] = n
				}
				n.Size += sz
				parent = n
			}
		}
		return r, NewClassifier()
	}
	find := func(r *Node, rel string) *Node {
		n := r
		for _, part := range strings.Split(rel, `\`) {
			for _, ch := range n.Children {
				if ch.Name == part {
					n = ch
				}
			}
		}
		return n
	}
	root, c := mkTree(`C:`, map[string]int64{
		`Users\me\AppData\Local\Google\Chrome\User Data\Default\History`: 20 * MB,
		`Users\me\.cache\huggingface\hub`:                                900 * MB,
		`Users\me\.cache\pip\x`:                                          100 * MB,
		`Users\me\projects\web\.git\objects`:                             70 * MB,
	})
	if p := c.Policy(find(root, `Users\me\AppData\Local\Google`)); p.Allowed {
		t.Errorf("Google folder (contains Chrome profile) should be blocked: %+v", p)
	}
	if p := c.Policy(find(root, `Users\me\.cache`)); !p.Allowed || !p.Strong || p.Note == "" {
		t.Errorf(".cache should be allowed but strong with note: %+v", p)
	}
	if p := c.Policy(find(root, `Users\me\projects\web`)); !p.Allowed {
		t.Errorf("project folder with .git should be deletable: %+v", p)
	}
	t.Logf(".cache note: %s", c.Policy(find(root, `Users\me\.cache`)).Note)
}
