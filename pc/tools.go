package main

import "net/http"

// Tool: '시스템 정리 도구' 화면의 한 항목
type Tool struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Desc     string `json:"desc"`
	Status   string `json:"status,omitempty"`
	Button   string `json:"button,omitempty"`
	Admin    bool   `json:"admin,omitempty"`
	Danger   bool   `json:"danger,omitempty"`
	Confirm  string `json:"confirm,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
	Hint     string `json:"hint,omitempty"` // 버튼 대신 보여 줄 명령어 등
}

func (a *App) hTools(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]interface{}{"tools": listTools(), "admin": isAdmin()})
}

func (a *App) hTool(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		jsonErr(w, 405, "잘못된 요청")
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	readBody(r, &req)
	msg, err := runTool(req.ID)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true, "message": msg})
}
