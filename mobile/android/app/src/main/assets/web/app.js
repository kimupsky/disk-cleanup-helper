"use strict";
// ============================================================================
// 디스크 정리 도우미 (Android) - 화면
// 앱 안에서는 window.Native(코틀린)와, 개발 서버에서는 /api/* 와 통신합니다.
// ============================================================================
const LV = [
  {name: "삭제 가능", c: "var(--l0)", b: "var(--l0b)"},
  {name: "확인 후 삭제", c: "var(--l1)", b: "var(--l1b)"},
  {name: "삭제 금지", c: "var(--l2)", b: "var(--l2b)"},
  {name: "개인 파일", c: "var(--l3)", b: "var(--l3b)"},
  {name: "미확인", c: "var(--l4)", b: "var(--l4b)"},
];
const ICON = {
  home: "M3 11l9-8 9 8M5 10v10h14V10",
  folders: "M3 6h6l2 2h10v11H3z",
  clean: "M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3",
  apps: "M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z",
  more: "M5 12h.01M12 12h.01M19 12h.01",
  chev: "M9 5l7 7-7 7",
  info: "M12 8h.01M11 12h1v5h1M12 3a9 9 0 1 0 0 18a9 9 0 0 0 0-18z",
  map: "M3 3h18v18H3zM12 3v18M3 12h9",
  list: "M4 6h16M4 12h16M4 18h16",
};
const TABS = [["home", "홈"], ["folders", "폴더"], ["clean", "정리"], ["apps", "앱"], ["more", "더보기"]];

let INFO = {}, SET = {}, scanState = "idle", summary = null, tab = "home", pollT = null, dupT = null;
let stacks = {home: [{p: "home"}], folders: [{p: "folders"}], clean: [{p: "clean"}], apps: [{p: "apps"}], more: [{p: "more"}]};
let folderPath = [], folderMode = "list", cleanSub = "cand", cache = {}, appSort = "size", appSys = false, appQ = "";

const $ = s => document.querySelector(s);
const esc = s => String(s ?? "").replace(/[&<>"']/g, c => ({"&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"}[c]));
const svg = k => `<svg viewBox="0 0 24 24"><path d="${ICON[k]}"/></svg>`;
function el(tag, cls, html) { const e = document.createElement(tag); if (cls) e.className = cls; if (html != null) e.innerHTML = html; return e; }
function size(n) {
  const u = ["B", "KB", "MB", "GB", "TB"]; let i = 0; n = Number(n) || 0; const neg = n < 0; n = Math.abs(n);
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return (neg ? "-" : "") + (i < 2 || n >= 100 ? n.toFixed(0) : n.toFixed(1)) + " " + u[i];
}
const signed = n => (n > 0 ? "+" : "") + size(n);
const pct = r => (r * 100 >= 10 ? (r * 100).toFixed(0) : (r * 100).toFixed(1)) + "%";
const num = n => Number(n || 0).toLocaleString("ko-KR");
const dur = s => { s = Math.round(s); return s < 60 ? s + "초" : Math.floor(s / 60) + "분 " + s % 60 + "초"; };
function fmtDate(t) { if (!t) return "-"; const d = new Date(t * 1000); return `${d.getFullYear()}.${String(d.getMonth() + 1).padStart(2, "0")}.${String(d.getDate()).padStart(2, "0")}`; }
function fmtDT(t) { const d = new Date(t * 1000); return `${fmtDate(t)} ${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`; }
function rel(t) {
  if (!t) return "-";
  const s = Date.now() / 1000 - t, day = 86400;
  if (s < day) return "오늘"; if (s < 2 * day) return "어제"; if (s < 30 * day) return Math.floor(s / day) + "일 전";
  if (s < 365 * day) return Math.min(11, Math.floor(s / (30 * day))) + "개월 전";
  const y = Math.floor(s / (365 * day)), m = Math.floor((s - y * 365 * day) / (30 * day));
  return y + "년" + (m ? " " + m + "개월" : "") + " 전";
}
const pill = lv => lv == null || lv < 0 ? "" : `<span class="pill" style="color:${LV[lv].c};background:${LV[lv].b}">${LV[lv].name}</span>`;
const barc = lv => lv == null || lv < 0 ? "var(--muted)" : LV[lv].c;
function toast(msg, ms = 2600) { const t = $("#toast"); t.textContent = msg; t.classList.add("show"); clearTimeout(t._h); t._h = setTimeout(() => t.classList.remove("show"), ms); }
const loading = () => `<div class="loading"><span class="spin"></span>불러오는 중…</div>`;

// ---------------------------------------------------------------------------
// 네이티브 통신
// ---------------------------------------------------------------------------
const pending = {}; let seq = 0;
window.__nativeCb = (id, payload) => {
  const p = pending[id]; delete pending[id]; if (!p) return;
  const d = typeof payload === "string" ? JSON.parse(payload) : payload;
  if (d.ok) p.res(d.data); else { const e = new Error(d.error || "오류"); e.status = d.status; p.rej(e); }
};
async function api(method, args = {}) {
  if (window.Native) return new Promise((res, rej) => { const id = "c" + (++seq); pending[id] = {res, rej}; Native.call(id, method, JSON.stringify(args)); });
  const r = await fetch("/api/" + method, {method: "POST", body: JSON.stringify(args)});
  const d = await r.json();
  if (!d.ok) { const e = new Error(d.error || "오류"); e.status = d.status; throw e; }
  return d.data;
}

// ---------------------------------------------------------------------------
// 시작 · 테마 · 뒤로 가기
// ---------------------------------------------------------------------------
async function init() {
  $("#tabbar").innerHTML = TABS.map(([k, t]) => `<button class="tab" data-t="${k}">${svg(k)}<span>${t}</span><i class="dot hidden" id="dot-${k}"></i></button>`).join("");
  document.querySelectorAll(".tab").forEach(b => b.onclick = () => setTab(b.dataset.t));
  document.documentElement.style.setProperty("--tabh", $("#tabbar").offsetHeight + "px");
  $("#back").onclick = () => goBack();
  await loadInfo();
  try { const p = await api("progress"); if (p.state === "running" || p.state === "aggregating") { scanState = "running"; poll(); } else if (p.state === "done") await onDone(true); } catch {}
  setTab("home");
}
async function loadInfo() {
  try { INFO = await api("info"); SET = INFO.settings; } catch (e) { toast(e.message); }
  applyTheme();
}
function isDark() {
  if (SET.theme === "dark") return true;
  if (SET.theme === "light") return false;
  return window.Native ? !!INFO.dark : matchMedia("(prefers-color-scheme: dark)").matches;
}
function applyTheme() {
  const dark = isDark();
  document.documentElement.dataset.theme = dark ? "dark" : "light";
  if (window.Native && Native.setBars) Native.setBars(dark, getComputedStyle(document.body).backgroundColor);
}
window.onNativeTheme = dark => { INFO.dark = dark; applyTheme(); };
window.onNativeResume = async () => {
  const had = {f: INFO.fileAccess, u: INFO.usageAccess};
  await loadInfo();
  if (had.f !== INFO.fileAccess || had.u !== INFO.usageAccess || tab === "apps") { if (tab === "apps") cache.apps = null; render(); }
};
window.onNativeBack = () => {
  if (!$("#sheet").classList.contains("hidden")) { if (!$("#sheet")._busy) closeSheet(); return true; }
  if (stacks[tab].length > 1) { goBack(); return true; }
  if (tab === "folders" && folderPath.length > 1) { folderPath.pop(); render(); return true; }
  if (tab !== "home") { setTab("home"); return true; }
  return false;
};
function goBack() {
  if (stacks[tab].length > 1) { stacks[tab].pop(); render(); }
  else if (tab === "folders" && folderPath.length > 1) { folderPath.pop(); render(); }
}
function setTab(t) {
  tab = t;
  document.querySelectorAll(".tab").forEach(b => b.classList.toggle("on", b.dataset.t === t));
  render();
}
function push(p, params = {}) { stacks[tab].push(Object.assign({p}, params)); render(); }

// ---------------------------------------------------------------------------
// 화면 그리기
// ---------------------------------------------------------------------------
function setHead(title, sub = "", back = false) {
  $("#title").textContent = title; $("#subtitle").textContent = sub;
  $("#back").classList.toggle("hidden", !back);
  $("#barTools").innerHTML = "";
}
function setAction(html) {
  const a = $("#actionbar");
  if (!html) { a.classList.add("hidden"); $("#page").classList.remove("with-action"); return null; }
  a.innerHTML = html; a.classList.remove("hidden"); $("#page").classList.add("with-action");
  return a;
}
async function render() {
  clearTimeout(dupT);
  setAction(null);
  const top = stacks[tab][stacks[tab].length - 1];
  const main = $("#page");
  updateDots();
  try { await PAGES[top.p](main, top); } catch (e) { main.innerHTML = `<div class="empty">${esc(e.message)}</div>`; }
}
function updateDots() {
  const n = summary ? summary.safeN : 0;
  const d = $("#dot-clean"); if (d) { d.textContent = n; d.classList.toggle("hidden", !n); }
}
function needScan(main) {
  if (scanState === "done") return false;
  main.innerHTML = scanState === "running" ? progressHTML() : `<div class="empty"><h2>먼저 분석이 필요해요</h2><p>홈에서 [분석 시작]을 누르면 휴대폰 저장공간을 살펴봅니다.</p>
    <button class="btn pri" id="goScan">홈으로 가기</button></div>`;
  const g = $("#goScan"); if (g) g.onclick = () => setTab("home");
  return true;
}
function progressHTML() {
  return `<div class="card"><h3>분석하는 중…</h3><div class="pbar"><i></i></div>
    <div class="stats"><div class="stat"><b id="pf">0</b><span>파일</span></div><div class="stat"><b id="pb">0 B</b><span>확인한 용량</span></div></div>
    <div class="pcur" id="pc"></div><div class="btns"><button class="btn" id="stopBtn">중지</button></div></div>`;
}
function bindProgress() { const b = $("#stopBtn"); if (b) b.onclick = () => api("stop").catch(() => {}); }

const PAGES = {};

// ---------- 홈 ----------
PAGES.home = async main => {
  setHead("디스크 정리 도우미", "휴대폰 저장공간 분석");
  const used = INFO.total - INFO.free, r = INFO.total ? used / INFO.total : 0;
  let h = `<div class="card"><div class="row2"><b>휴대폰 저장공간</b><span class="small muted">남은 공간 ${size(INFO.free)}</span></div>
    <div class="meter"><i style="width:${(r * 100).toFixed(1)}%;background:${r > 0.9 ? "var(--l2)" : "var(--ink)"}"></i></div>
    <div class="row2"><span><span class="big">${size(used)}</span> <span class="muted">/ ${size(INFO.total)}</span></span><span class="muted">${pct(r)} 사용</span></div></div>`;
  if (!INFO.fileAccess) h += `<div class="banner"><b>파일 접근 권한이 필요해요</b><p>저장공간의 폴더와 파일 크기를 살펴보려면 '모든 파일 접근' 권한을 허용해 주세요. 이 앱은 파일을 밖으로 보내지 않습니다.</p>
    <button class="btn pri sm" id="permF">권한 허용하러 가기</button></div>`;
  if (scanState === "running") h += progressHTML();
  else if (scanState === "done" && summary) {
    const s = summary;
    h += `<div class="card"><div class="row2"><b>분석 결과</b><span class="small muted">${rel(s.finished)} · ${dur(s.elapsed)}</span></div>
      <div class="small muted" style="margin:2px 0 10px">파일 ${num(s.files)}개 · ${size(s.root.size)}${s.stopped ? " · 중지됨(일부만 분석)" : ""}</div>
      <div class="tiles">
        <button class="tile" data-go="cand" style="background:var(--l0b);color:var(--l0)"><b>${size(s.safe)}</b><span>바로 지워도 되는 곳</span></button>
        <button class="tile" data-go="cand" style="background:var(--l1b);color:var(--l1)"><b>${size(s.caution)}</b><span>확인 후 정리</span></button>
        <button class="tile" data-go="cand" style="background:var(--l3b);color:var(--l3)"><b>${size(s.personal)}</b><span>내 파일 정리 후보</span></button>
      </div>
      ${s.prev ? `<div class="note" style="margin:12px 0 0" id="toCmp">지난 분석(${fmtDate(s.prev.time)})보다 <b class="${s.root.size - s.prev.size > 0 ? "plus" : "minus"}">${signed(s.root.size - s.prev.size)}</b> · 자세히</div>` : ""}
      <div class="btns"><button class="btn" id="rescan">다시 분석</button><button class="btn pri" id="goClean">정리하러 가기</button></div></div>`;
    if (INFO.trash && INFO.trash.size > 0) h += `<div class="card tap" id="toTrash"><div class="row2"><b>이 앱의 휴지통</b><b>${size(INFO.trash.size)}</b></div>
      <div class="small muted">휴지통을 비워야 실제 공간이 생깁니다. 비우기 전까지는 되돌릴 수 있어요.</div></div>`;
    h += `<div class="sec">용량이 몰려 있는 곳</div><div class="list">${s.hot.map(rw =>
      `<div class="item" data-id="${rw.id}"><div class="main"><div class="t1">${esc(rw.name)}</div><div class="t2">${pill(rw.level)}<span class="k">${esc(rw.kind)}</span></div><div class="t3">&lrm;${esc(rw.path.replace(INFO.root, "") || "/")}</div></div><div class="side"><b>${size(rw.size)}</b></div></div>`).join("") || `<div class="item muted">큰 폴더가 없습니다.</div>`}</div>`;
  } else {
    h += `<div class="card"><h3>무엇이 저장공간을 차지할까요?</h3><p class="small muted" style="margin:0">사진·다운로드·메신저 파일 등 폴더별 용량을 재고, 각 폴더가 무엇인지와 지워도 되는지를 알려 드립니다. 지운 파일은 앱 휴지통에 보관되어 되돌릴 수 있어요.</p>
      <div class="btns"><button class="btn pri" id="scanBtn" ${INFO.fileAccess ? "" : "disabled"}>분석 시작</button></div></div>`;
  }
  main.innerHTML = h;
  bindProgress();
  const on = (id, fn) => { const e = $("#" + id); if (e) e.onclick = fn; };
  on("permF", () => api("request", {what: "files"}));
  on("scanBtn", startScan); on("rescan", startScan);
  on("goClean", () => { cleanSub = "cand"; setTab("clean"); });
  on("toCmp", () => { setTab("more"); push("compare"); });
  on("toTrash", () => { setTab("more"); push("trash"); });
  main.querySelectorAll("[data-go]").forEach(b => b.onclick = () => { cleanSub = b.dataset.go; setTab("clean"); });
  main.querySelectorAll(".item[data-id]").forEach(it => it.onclick = () => showNode(+it.dataset.id));
};
async function startScan() {
  try { await api("scan"); } catch (e) { toast(e.message); return; }
  scanState = "running"; summary = null; cache = {}; folderPath = [];
  render(); poll();
}
async function poll() {
  clearTimeout(pollT);
  let p; try { p = await api("progress"); } catch { pollT = setTimeout(poll, 800); return; }
  if ($("#pf")) { $("#pf").textContent = num(p.files); $("#pb").textContent = size(p.bytes); $("#pc").textContent = "‎" + (p.current || "/"); }
  if (p.state === "done") return onDone();
  pollT = setTimeout(poll, 300);
}
async function onDone(quiet) {
  try { summary = await api("summary"); } catch (e) { toast(e.message); scanState = "idle"; return; }
  scanState = "done"; cache = {};
  folderPath = [{id: 0, name: "내장 저장공간"}];
  await loadInfo();
  if (!quiet) render();
}

// ---------- 폴더 ----------
PAGES.folders = async main => {
  setHead("폴더", "폴더별 용량");
  if (needScan(main)) { bindProgress(); return; }
  if (!folderPath.length) folderPath = [{id: 0, name: "내장 저장공간"}];
  const sort = el("select", "sel", [["size", "용량순"], ["name", "이름순"], ["newest", "최근 수정순"], ["oldest", "오래된 순"]]
    .map(([v, t]) => `<option value="${v}" ${SET.treeSort === v ? "selected" : ""}>${t}</option>`).join(""));
  sort.onchange = async () => { SET = await api("settings", {treeSort: sort.value}); render(); };
  const mode = el("button", "iconbtn", svg(folderMode === "list" ? "map" : "list"));
  mode.setAttribute("aria-label", "보기 방식 바꾸기");
  mode.onclick = () => { folderMode = folderMode === "list" ? "map" : "list"; render(); };
  $("#barTools").append(sort, mode);
  $("#back").classList.toggle("hidden", folderPath.length < 2);
  const cur = folderPath[folderPath.length - 1];
  main.innerHTML = loading();
  let d; try { d = await api("children", {id: cur.id, sort: folderMode === "map" ? "size" : SET.treeSort}); }
  catch (e) { folderPath = [{id: 0, name: "내장 저장공간"}]; main.innerHTML = `<div class="empty">${esc(e.message)}</div>`; return; }
  const crumbs = folderPath.map((f, i) => `${i ? '<span class="sep">›</span>' : ""}<button data-i="${i}">${esc(f.name)}</button>`).join("");
  let h = `<div class="crumbs">${crumbs}</div>`;
  const total = d.rows.reduce((a, r) => a + r.size, 0) + (d.rest ? d.rest.size : 0);
  h += `<div class="card tap" id="curInfo" style="padding:12px 14px"><div class="row2"><span><b>${esc(cur.name)}</b> <span class="small muted">전체</span></span><span><b>${size(total)}</b> ${svg("info").replace("<svg", '<svg style="width:18px;height:18px;vertical-align:-4px;color:var(--muted)"')}</span></div></div>`;
  main.innerHTML = h;
  const crumbBar = main.querySelector(".crumbs"); crumbBar.scrollLeft = 9999;
  crumbBar.querySelectorAll("button").forEach(b => b.onclick = () => { folderPath = folderPath.slice(0, +b.dataset.i + 1); render(); });
  $("#curInfo").onclick = () => showNode(cur.id);
  if (folderMode === "map") { drawMap(main, d); return; }
  const list = el("div", "list");
  const rows = d.rows.concat(d.rest ? [{rest: true, name: `나머지 폴더 ${num(d.rest.n)}개`, size: d.rest.size, ratio: d.rest.size / (total || 1), level: -1}] : []);
  if (!rows.length) list.innerHTML = `<div class="item muted">비어 있는 폴더입니다.</div>`;
  rows.forEach(r => {
    const it = el("div", "item" + (r.own ? " own" : "") + (r.rest ? " rest" : ""),
      `<div class="main"><div class="t1">${esc(r.name)}</div><div class="t2">${pill(r.level)}<span class="k">${esc(r.kind || "")}</span>${r.mod ? `<span>· ${fmtDate(r.mod)}</span>` : ""}</div>
       <div class="bar"><i style="width:${Math.max(r.ratio * 100, r.size ? 1 : 0).toFixed(1)}%;background:${barc(r.level)}"></i></div></div>
       <div class="side"><b>${size(r.size)}</b><span>${pct(r.ratio)}</span></div>${r.hasKids ? `<span class="chev">${svg("chev")}</span>` : ""}`);
    if (!r.rest) it.onclick = () => {
      if (r.hasKids) { folderPath.push({id: r.id, name: r.name}); render(); main.scrollTop = 0; }
      else showNode(r.id, r.own);
    };
    list.append(it);
  });
  main.append(list);
};
function drawMap(main, d) {
  const box = el("div"); box.id = "map";
  main.append(box);
  const items = d.rows.filter(r => r.size > 0).map(r => ({r, v: r.size}));
  if (d.rest && d.rest.size > 0) items.push({r: {rest: true, name: `나머지 ${num(d.rest.n)}개`, size: d.rest.size, level: -1}, v: d.rest.size});
  const W = box.clientWidth, H = Math.max(main.clientHeight - 150, 320);
  box.style.height = H + "px";
  layout(items, 0, 0, W, H).forEach(b => {
    const r = b.r, plain = r.own || r.rest;
    const blk = el("div", "blk");
    Object.assign(blk.style, {left: b.x + "px", top: b.y + "px", width: b.w + "px", height: b.h + "px",
      background: plain ? "var(--code)" : LV[r.level].b, color: plain ? "var(--muted)" : LV[r.level].c});
    if (b.w > 50 && b.h > 34) blk.innerHTML = `<div class="bn">${esc(r.own ? "(이 폴더의 파일)" : r.name)}</div><div class="bs">${size(r.size)}</div>`;
    if (!r.rest) blk.onclick = () => { if (r.hasKids) { folderPath.push({id: r.id, name: r.name}); render(); } else showNode(r.id, r.own); };
    box.append(blk);
  });
}
function layout(items, x, y, w, h) {
  const sum = items.reduce((s, i) => s + i.v, 0); if (!sum) return [];
  const sc = w * h / sum, nodes = items.map(i => Object.assign({}, i, {a: i.v * sc}));
  const out = []; let rect = {x, y, w, h}, row = [], i = 0;
  const worst = (row, side) => { const s = row.reduce((a, r) => a + r.a, 0); let mx = 0, mn = Infinity; row.forEach(r => { mx = Math.max(mx, r.a); mn = Math.min(mn, r.a); }); return Math.max(side * side * mx / (s * s), (s * s) / (side * side * mn)); };
  const place = () => {
    const s = row.reduce((a, r) => a + r.a, 0);
    if (rect.w >= rect.h) { const cw = s / rect.h; let yy = rect.y; row.forEach(r => { const hh = r.a / cw; out.push(Object.assign(r, {x: rect.x, y: yy, w: cw, h: hh})); yy += hh; }); rect = {x: rect.x + cw, y: rect.y, w: rect.w - cw, h: rect.h}; }
    else { const rh = s / rect.w; let xx = rect.x; row.forEach(r => { const ww = r.a / rh; out.push(Object.assign(r, {x: xx, y: rect.y, w: ww, h: rh})); xx += ww; }); rect = {x: rect.x, y: rect.y + rh, w: rect.w, h: rect.h - rh}; }
    row = [];
  };
  while (i < nodes.length) { const side = Math.min(rect.w, rect.h), n = nodes[i]; if (!row.length || worst(row.concat([n]), side) <= worst(row, side)) { row.push(n); i++; } else place(); }
  if (row.length) place();
  return out;
}

// ---------- 정리 ----------
const CLEAN = [["cand", "정리 후보"], ["big", "큰 파일"], ["old", "오래된 파일"], ["dup", "중복 파일"], ["left", "남은 찌꺼기"]];
PAGES.clean = async main => {
  setHead("정리", "지울 수 있는 것 찾기");
  if (needScan(main)) { bindProgress(); return; }
  main.innerHTML = `<div class="chips">${CLEAN.map(([k, t]) => `<button class="chip ${cleanSub === k ? "on" : ""}" data-k="${k}">${t}</button>`).join("")}</div><div id="sub">${loading()}</div>`;
  main.querySelectorAll(".chip").forEach(c => c.onclick = () => { cleanSub = c.dataset.k; render(); });
  const on = main.querySelector(".chip.on"); if (on) on.scrollIntoView({inline: "center", block: "nearest"});
  await CLEAN_VIEWS[cleanSub]($("#sub"));
};
// 체크 목록 + 하단 동작 막대
function selectList(box, rows, opt) {
  rows.forEach(r => { const c = opt.check(r); r._ok = c.ok; r._ck = c.ok && c.on; });
  const list = el("div", "list");
  rows.forEach(r => {
    const it = el("div", "item", `<label class="ck"><input type="checkbox" ${r._ok ? "" : "disabled"} ${r._ck ? "checked" : ""}></label>${opt.html(r)}`);
    const ck = it.querySelector("input");
    it.querySelector(".ck").onclick = e => e.stopPropagation();
    ck.onchange = () => { r._ck = ck.checked; upd(); };
    it.onclick = () => opt.open(r);
    list.append(it);
  });
  box.append(list);
  const bar = setAction(`<div class="info"></div><div class="btns">${opt.safeBtn ? `<button class="btn sm" data-a="safe">삭제 가능만</button>` : ""}<button class="btn sm" data-a="none">선택 해제</button><button class="btn sm danger" data-a="go">휴지통으로</button></div>`);
  const sync = () => list.querySelectorAll("input").forEach((c, i) => c.checked = rows[i]._ck);
  const upd = () => {
    const sel = rows.filter(r => r._ck);
    bar.querySelector(".info").innerHTML = sel.length ? `<b>${sel.length}개</b> 선택 · 약 <b>${size(sel.reduce((a, r) => a + r.size, 0))}</b>` : "정리할 항목을 체크하세요";
    bar.querySelector('[data-a="go"]').disabled = !sel.length;
  };
  const s = bar.querySelector('[data-a="safe"]'); if (s) s.onclick = () => { rows.forEach(r => { if (r._ok) r._ck = r.level === 0; }); sync(); upd(); };
  bar.querySelector('[data-a="none"]').onclick = () => { rows.forEach(r => r._ck = false); sync(); upd(); };
  bar.querySelector('[data-a="go"]').onclick = () => { const items = rows.filter(r => r._ck).map(opt.item); if (items.length) confirmDelete(items, opt.source); };
  upd();
}
const nodeItem = r => ({id: r.id, name: r.name, path: r.path, size: r.size, level: r.level, kind: r.kind, mode: r.del && r.del.mode, strong: r.del && r.del.strong, note: r.del && r.del.note});
const fileItem = r => ({file: r.id, name: r.name, path: r.dir + "/" + r.name, size: r.size, level: r.level, kind: r.kind, mode: "file", strong: r.del && r.del.strong});
const short = p => (p || "").replace(INFO.root, "") || "/";
const nodeRowHTML = r => `<div class="main"><div class="t1">${esc(r.name)}</div><div class="t2">${pill(r.level)}<span class="k">${esc(r.kind)}${r.del && r.del.mode === "contents" ? " (내용만 비움)" : ""}</span></div><div class="t3">&lrm;${esc(short(r.path))}</div></div><div class="side"><b>${size(r.size)}</b></div>`;
const fileRowHTML = (r, extra = "") => `<div class="main"><div class="t1">${esc(r.name)}</div><div class="t2">${pill(r.level)}<span class="k">${extra || esc(r.kind)}</span></div><div class="t3">&lrm;${esc(short(r.dir))}</div></div><div class="side"><b>${size(r.size)}</b></div>`;
const CLEAN_VIEWS = {
  cand: async box => {
    const rows = cache.cand || (cache.cand = await api("candidates"));
    box.innerHTML = rows.length ? `<p class="note">체크한 항목을 한 번에 앱 휴지통으로 옮깁니다. '삭제 가능'은 미리 체크되어 있어요.</p>` : `<div class="empty">정리할 후보가 없습니다.</div>`;
    if (rows.length) selectList(box, rows.map(r => Object.assign({}, r)), {
      check: r => ({ok: r.del && r.del.allowed, on: r.level === 0}), html: nodeRowHTML, open: r => showNode(r.id), item: nodeItem, safeBtn: true});
  },
  big: async box => {
    const rows = cache.big || (cache.big = await api("files"));
    box.innerHTML = rows.length ? "" : `<div class="empty">1MB 이상인 파일이 없습니다.</div>`;
    if (rows.length) selectList(box, rows.map(r => Object.assign({}, r)), {
      check: r => ({ok: r.del.allowed, on: false}), html: r => fileRowHTML(r), open: r => showFile(r.id), item: fileItem, source: "큰 파일"});
  },
  old: async box => {
    const days = [[180, "6개월"], [365, "1년"], [730, "2년"], [1095, "3년"]], mins = [[10, "10MB"], [50, "50MB"], [100, "100MB"], [500, "500MB"]];
    box.innerHTML = `<div class="row2" style="gap:8px;margin-bottom:10px"><select class="sel" id="oDays" style="flex:1;max-width:none">${days.map(([v, t]) => `<option value="${v}" ${SET.oldDays == v ? "selected" : ""}>${t} 넘게 안 바뀐</option>`).join("")}</select>
      <select class="sel" id="oMin" style="flex:1;max-width:none">${mins.map(([v, t]) => `<option value="${v}" ${SET.oldMinMB == v ? "selected" : ""}>${t} 이상</option>`).join("")}</select></div><div id="oList">${loading()}</div>`;
    const go = () => { SET.oldDays = +$("#oDays").value; SET.oldMinMB = +$("#oMin").value; cache.old = null; render(); };
    $("#oDays").onchange = go; $("#oMin").onchange = go;
    const d = cache.old || (cache.old = await api("old", {days: SET.oldDays, minMB: SET.oldMinMB}));
    const lb = $("#oList");
    lb.innerHTML = `<p class="note"><b>${num(d.count)}개 · ${size(d.total)}</b> — 마지막으로 수정한 날짜가 오래된 큰 파일입니다.</p>`;
    if (!d.rows.length) { lb.innerHTML += `<div class="empty">조건에 맞는 파일이 없습니다.</div>`; return; }
    selectList(lb, d.rows.map(r => Object.assign({}, r)), {
      check: r => ({ok: r.del.allowed, on: false}), html: r => fileRowHTML(r, `${rel(r.mod)} 수정`), open: r => showFile(r.id), item: fileItem, source: "오래된 파일"});
  },
  dup: async box => {
    const d = await api("dups");
    if (d.state === "idle" || d.state === "취소됨") {
      box.innerHTML = `<div class="card"><h3>중복 파일 찾기</h3><p class="small muted" style="margin:0">이름이 달라도 내용이 완전히 같은 사진·영상·파일을 찾습니다. 카톡·다운로드에서 같은 사진이 여러 번 저장된 경우가 많아요.</p>
        <div class="btns"><select class="sel" id="dMin" style="max-width:none;flex:1;height:48px">${[[1, "1MB 이상"], [10, "10MB 이상"], [100, "100MB 이상"]].map(([v, t]) => `<option value="${v}" ${(d.minMB || 1) == v ? "selected" : ""}>${t}</option>`).join("")}</select>
        <button class="btn pri" id="dGo" style="flex:1.4">찾기 시작</button></div></div>`;
      $("#dGo").onclick = async () => { await api("dupsStart", {minMB: +$("#dMin").value}); render(); };
      return;
    }
    if (d.state !== "완료") {
      const ratio = d.state === "빠른 비교" ? (d.total ? d.done / d.total : 0) : (d.bytesTotal ? d.bytesDone / d.bytesTotal : 0);
      box.innerHTML = `<div class="card"><h3>중복 파일을 찾는 중… (${d.state})</h3><div class="pbar det"><i style="width:${(ratio * 100).toFixed(1)}%"></i></div>
        <div class="small muted">비교 대상 ${num(d.total)}개 · ${dur(d.elapsed)}</div><div class="btns"><button class="btn" id="dStop">취소</button></div></div>`;
      $("#dStop").onclick = async () => { await api("dupsCancel"); render(); };
      dupT = setTimeout(() => { if (tab === "clean" && cleanSub === "dup") render(); }, 700);
      return;
    }
    const groups = d.groups || [];
    box.innerHTML = `<div class="tiles" style="grid-template-columns:1fr 1fr;margin-bottom:12px"><div class="tile" style="background:var(--code)"><b>${num(groups.length)}묶음</b><span>같은 내용의 파일</span></div>
      <div class="tile" style="background:var(--l0b);color:var(--l0)"><b>${size(d.wasted || 0)}</b><span>하나씩만 남기면 확보</span></div></div>
      ${groups.length ? `<p class="note">묶음마다 하나는 꼭 남겨야 해요. '남김'은 다운로드·메신저 폴더가 아닌 곳의 가장 오래된 파일을 추천한 것입니다.</p>` : `<div class="empty">중복 파일이 없습니다.</div>`}
      <button class="btn sm" id="dAgain" style="margin-bottom:10px">다시 찾기</button>`;
    $("#dAgain").onclick = async () => { await api("dupsStart", {minMB: d.minMB}); render(); };
    const all = [];
    groups.forEach(g => {
      const list = el("div", "list", `<div class="item" style="min-height:44px;background:var(--code)"><div class="main"><b>${size(g.size)}</b> <span class="small muted">× ${g.files.length}개</span></div><span class="small" style="color:var(--l0);font-weight:700">${size(g.wasted)} 확보</span></div>`);
      g.files.forEach(f => {
        f._ck = !f.keep && f.del.allowed; all.push(f);
        const it = el("div", "item", `<label class="ck"><input type="checkbox" ${f._ck ? "checked" : ""} ${f.del.allowed ? "" : "disabled"}></label>
          <div class="main"><div class="t1">${esc(f.name)}</div><div class="t2">${f.keep ? '<span class="tag keep">남김 추천</span>' : ""}<span class="k">${fmtDate(f.mod)}</span></div><div class="t3">&lrm;${esc(short(f.dir))}</div></div>`);
        const ck = it.querySelector("input");
        it.querySelector(".ck").onclick = e => e.stopPropagation();
        ck.onchange = () => { f._ck = ck.checked; if (g.files.every(x => x._ck)) { f._ck = false; ck.checked = false; toast("묶음마다 하나는 남겨야 합니다."); } upd(); };
        it.onclick = () => showFile(f.id);
        list.append(it);
      });
      box.append(list);
    });
    if (!groups.length) return;
    const bar = setAction(`<div class="info"></div><div class="btns"><button class="btn sm" data-a="rec">추천대로</button><button class="btn sm" data-a="none">선택 해제</button><button class="btn sm danger" data-a="go">휴지통으로</button></div>`);
    const sync = () => box.querySelectorAll(".item input").forEach((c, i) => c.checked = all[i]._ck);
    const upd = () => {
      const sel = all.filter(f => f._ck);
      bar.querySelector(".info").innerHTML = sel.length ? `<b>${sel.length}개</b> 선택 · 약 <b>${size(sel.reduce((a, f) => a + f.size, 0))}</b>` : "지울 파일을 체크하세요";
      bar.querySelector('[data-a="go"]').disabled = !sel.length;
    };
    bar.querySelector('[data-a="rec"]').onclick = () => { all.forEach(f => f._ck = !f.keep && f.del.allowed); sync(); upd(); };
    bar.querySelector('[data-a="none"]').onclick = () => { all.forEach(f => f._ck = false); sync(); upd(); };
    bar.querySelector('[data-a="go"]').onclick = () => {
      if (groups.some(g => g.files.every(f => f._ck))) { toast("묶음마다 하나는 남겨야 합니다."); return; }
      confirmDelete(all.filter(f => f._ck).map(fileItem), "중복 파일");
    };
    upd();
  },
  left: async box => {
    const d = cache.left || (cache.left = await api("leftovers"));
    box.innerHTML = `<p class="note">이미 지운 앱이 'Android/media' 폴더에 남긴 사진·영상·파일입니다. 설치된 앱 목록과 대조해 찾았어요.</p>`;
    if (!d.rows.length) { box.innerHTML += `<div class="empty">남은 찌꺼기가 없습니다.</div>`; return; }
    selectList(box, d.rows.map(r => Object.assign({}, r)), {
      check: r => ({ok: r.del && r.del.allowed, on: false}), html: nodeRowHTML, open: r => showNode(r.id), item: nodeItem, source: "남은 찌꺼기"});
  },
};

// ---------- 앱 ----------
PAGES.apps = async main => {
  setHead("앱", "설치된 앱과 크기");
  main.innerHTML = loading();
  let d; try { d = cache.apps || (cache.apps = await api("apps")); } catch (e) { main.innerHTML = `<div class="empty">${esc(e.message)}</div>`; return; }
  let h = "";
  if (!d.usageAccess) h += `<div class="banner"><b>앱별 크기를 보려면 권한이 필요해요</b><p>'사용 정보 접근'을 허용하면 앱마다 차지하는 용량, 캐시, 마지막 사용일을 볼 수 있습니다.</p><button class="btn pri sm" id="permU">허용하러 가기</button></div>`;
  else h += `<div class="tiles" style="grid-template-columns:1fr 1fr;margin-bottom:12px"><div class="tile" style="background:var(--code)"><b>${size(d.total)}</b><span>내가 설치한 앱 ${num(d.userCount)}개</span></div>
    <div class="tile" style="background:var(--l0b);color:var(--l0)"><b>${size(d.cache)}</b><span>그중 캐시 (앱별로 삭제 가능)</span></div></div>`;
  h += `<input class="search" id="aq" placeholder="앱 이름 검색" value="${esc(appQ)}">
    <div class="chips">${[["size", "용량순"], ["unused", "오래 안 쓴 순"], ["name", "이름순"], ["new", "최근 설치순"]].map(([k, t]) => `<button class="chip ${appSort === k ? "on" : ""}" data-s="${k}">${t}</button>`).join("")}
    <button class="chip ${appSys ? "on" : ""}" id="aSys">시스템 앱 포함</button></div><div id="alist"></div>`;
  main.innerHTML = h;
  const p = $("#permU"); if (p) p.onclick = () => api("request", {what: "usage"});
  main.querySelectorAll("[data-s]").forEach(c => c.onclick = () => { appSort = c.dataset.s; render(); });
  $("#aSys").onclick = () => { appSys = !appSys; render(); };
  const draw = () => {
    const q = appQ.trim().toLowerCase();
    let list = d.apps.filter(a => (appSys || !a.system) && (!q || a.label.toLowerCase().includes(q) || a.pkg.includes(q)));
    const by = {size: (a, b) => b.size - a.size, unused: (a, b) => (a.lastUsed || 0) - (b.lastUsed || 0), name: (a, b) => a.label.localeCompare(b.label, "ko"), new: (a, b) => b.installed - a.installed};
    list.sort(by[appSort]);
    const box = $("#alist"); box.innerHTML = "";
    const l = el("div", "list");
    if (!list.length) l.innerHTML = `<div class="item muted">앱이 없습니다.</div>`;
    list.slice(0, 400).forEach(a => {
      const it = el("div", "item", `<div class="avatar">${a.icon ? `<img src="${a.icon}" alt="">` : esc(a.label.slice(0, 1))}</div>
        <div class="main"><div class="t1">${esc(a.label)}</div><div class="t2"><span class="k">${a.lastUsed ? "마지막 사용 " + rel(a.lastUsed) : (d.usageAccess ? "최근 사용 기록 없음" : "설치 " + fmtDate(a.installed))}${a.cacheBytes > 10 * 1048576 ? " · 캐시 " + size(a.cacheBytes) : ""}</span></div></div>
        <div class="side"><b>${a.size ? size(a.size) : "-"}</b></div>`);
      it.onclick = () => showApp(a);
      l.append(it);
    });
    box.append(l);
  };
  $("#aq").oninput = e => { appQ = e.target.value; draw(); };
  draw();
};

// ---------- 더보기 ----------
PAGES.more = async main => {
  setHead("더보기");
  const tr = INFO.trash || {size: 0};
  const items = [
    ["history", "정리 기록", "지운 항목을 원래 자리로 되돌리기"],
    ["compare", "지난 분석과 비교", "어디가 늘고 줄었는지"],
    ["trash", "앱 휴지통", tr.size ? size(tr.size) + " 보관 중" : "비어 있음"],
    ["storage", "Android 저장공간 설정", "시스템의 정리 기능 열기"],
    ["settings", "설정", "테마, 휴지통 자동 비우기"],
    ["perms", "권한", "파일 접근, 사용 정보 접근"],
  ];
  main.innerHTML = `<div class="list menu">${items.map(([k, t, s]) => `<div class="item" data-k="${k}"><div class="main"><div class="t1">${t}</div><div class="t2">${esc(s)}</div></div><span class="chev">${svg("chev")}</span></div>`).join("")}</div>
    <p class="small muted" style="text-align:center">디스크 정리 도우미 ${esc(INFO.version)} · 파일은 앱 휴지통으로만 옮기며, 분석 결과는 이 휴대폰에만 저장됩니다.</p>`;
  main.querySelectorAll(".item").forEach(it => it.onclick = () => it.dataset.k === "storage" ? api("request", {what: "storage"}) : push(it.dataset.k));
};
PAGES.history = async main => {
  setHead("정리 기록", "휴지통을 비우기 전까지 되돌릴 수 있어요", true);
  main.innerHTML = loading();
  const acts = await api("history");
  if (!acts.length) { main.innerHTML = `<div class="empty"><h2>아직 정리한 기록이 없어요</h2><p>이 앱으로 지운 항목이 여기에 남습니다.</p></div>`; return; }
  main.innerHTML = "";
  acts.forEach(a => {
    const c = el("div", "list hact", `<header><b>${fmtDT(a.time)}</b><span class="small muted">${esc(a.source)} · ${size(a.freed)}</span></header>`);
    if (a.items.some(i => i.inTrash > 0)) { const b = el("button", "btn sm", "모두 되돌리기"); b.style.margin = "10px 14px 0"; b.onclick = () => restore(a, null); c.append(b); }
    a.items.forEach(it => {
      const st = it.inTrash > 0 ? `<span class="st-ok">휴지통에 있음${it.total > 1 ? ` (${num(it.inTrash)}/${num(it.total)})` : ""}</span>` : it.restoredAt ? `<span class="st-back">되돌림 · ${fmtDate(it.restoredAt)}</span>` : `<span class="st-gone">휴지통에서 비워짐</span>`;
      const row = el("div", "item", `<div class="main"><div class="t1">${esc(it.name)}</div><div class="t2">${st}<span>· ${size(it.freed)}</span></div><div class="t3">&lrm;${esc(short(it.path))}</div></div>`);
      if (it.inTrash > 0) { const b = el("button", "btn sm", "되돌리기"); b.onclick = e => { e.stopPropagation(); restore(a, it); }; row.append(b); }
      c.append(row);
    });
    main.append(c);
  });
};
function restore(a, it) {
  const items = it ? [it] : a.items.filter(i => i.inTrash > 0);
  sheet(`<h2>원래 자리로 되돌릴까요?</h2><div class="mlist">${items.map(i => `<div><div class="t"><span class="n">${esc(i.name)}</span><b>${size(i.freed)}</b></div><div class="small muted">${esc(short(i.path))}</div></div>`).join("")}</div>
    <ul class="mnote"><li>원래 위치에 같은 이름의 파일이 새로 생겼다면 그 항목은 건너뜁니다.</li></ul>
    <div class="btns"><button class="btn" id="sNo">취소</button><button class="btn pri" id="sGo">되돌리기</button></div>`);
  $("#sNo").onclick = closeSheet;
  $("#sGo").onclick = async () => {
    $("#sGo").disabled = true;
    try {
      const r = await api("restore", {action: a.id, items: it ? [it.index] : []});
      closeSheet();
      toast(r.failed ? `${num(r.restored)}개 되돌림, ${num(r.failed)}개 실패: ${(r.errors || [])[0] || ""}` : `${num(r.restored)}개 항목을 되돌렸습니다.`, 4000);
      if (r.refreshed) await refreshAfterChange(); else { await loadInfo(); render(); }
    } catch (e) { closeSheet(); toast(e.message); }
  };
}
PAGES.compare = async main => {
  setHead("지난 분석과 비교", "", true);
  if (needScan(main)) { bindProgress(); return; }
  main.innerHTML = loading();
  const snaps = await api("snapshots");
  if (!snaps.length) { main.innerHTML = `<div class="empty"><h2>비교할 이전 분석이 아직 없어요</h2><p>나중에 다시 분석하면 그사이 어디가 늘고 줄었는지 보여 드립니다.</p></div>`; return; }
  const sel = el("select", "sel", snaps.map(s => `<option value="${s.time}">${fmtDate(s.time)}</option>`).join(""));
  if (cache.snapSel) sel.value = cache.snapSel;
  sel.onchange = () => { cache.snapSel = sel.value; render(); };
  $("#barTools").append(sel);
  const d = await api("compare", {snap: +sel.value});
  let h = `<div class="tiles" style="margin-bottom:12px"><div class="tile" style="background:var(--code)"><b>${size(d.oldSize)}</b><span>${fmtDate(d.snap)}</span></div>
    <div class="tile" style="background:var(--code)"><b>${size(d.curSize)}</b><span>지금</span></div>
    <div class="tile" style="background:var(--code)"><b class="${d.delta > 0 ? "plus" : "minus"}">${signed(d.delta)}</b><span>변화</span></div></div>`;
  const sec = (items, title) => `<div class="sec">${title}</div><div class="list">${items.map(r => `<div class="item" data-id="${r.id}"><div class="main"><div class="t1">${esc(r.name)}</div>
    <div class="t2">${r.status === "gone" ? '<span class="tag">사라짐</span>' : r.status === "new" ? '<span class="tag">새로 생김</span>' : pill(r.level)}<span class="k">${size(r.old)} → ${r.status === "gone" ? "없음" : size(r.cur)}</span></div><div class="t3">&lrm;${esc(short(r.path))}</div></div>
    <div class="side"><b class="${r.delta > 0 ? "plus" : "minus"}">${signed(r.delta)}</b></div></div>`).join("") || `<div class="item muted">눈에 띄는 변화가 없습니다.</div>`}</div>`;
  main.innerHTML = h + sec(d.grow, "늘어난 곳") + sec(d.shrink, "줄어든 곳");
  main.querySelectorAll(".item[data-id]").forEach(it => { if (+it.dataset.id >= 0) it.onclick = () => showNode(+it.dataset.id); });
};
PAGES.trash = async main => {
  setHead("앱 휴지통", "", true);
  const t = await api("trashInfo");
  main.innerHTML = `<div class="card"><div class="row2"><b>보관 중</b><span class="big">${size(t.size)}</span></div>
    <p class="small muted">이 앱으로 지운 파일은 여기에 보관됩니다. 비우기 전까지는 [정리 기록]에서 되돌릴 수 있고, 비워야 실제 저장공간이 생깁니다.</p>
    <button class="btn danger full" id="emp" ${t.size ? "" : "disabled"}>휴지통 비우기</button></div>
    <div class="card"><h3>자동으로 비우기</h3><p class="small muted" style="margin-top:0">앱을 열 때 정한 기간이 지난 항목을 자동으로 비웁니다.</p>
    <div class="seg">${[[0, "안 함"], [7, "7일 뒤"], [30, "30일 뒤"]].map(([v, l]) => `<button data-v="${v}" class="${t.days == v ? "on" : ""}">${l}</button>`).join("")}</div></div>`;
  $("#emp").onclick = () => {
    sheet(`<h2>휴지통을 비울까요?</h2><p>${size(t.size)}가 완전히 지워집니다. 비운 뒤에는 <b>되돌릴 수 없습니다.</b></p>
      <div class="btns"><button class="btn" id="sNo">취소</button><button class="btn danger" id="sGo">비우기</button></div>`);
    $("#sNo").onclick = closeSheet;
    $("#sGo").onclick = async () => { await api("emptyTrash"); closeSheet(); toast(`${size(t.size)}를 확보했습니다.`); await loadInfo(); if (scanState === "done") await refreshAfterChange(); else render(); };
  };
  main.querySelectorAll(".seg button").forEach(b => b.onclick = async () => { SET = await api("settings", {trashDays: +b.dataset.v}); render(); });
};
PAGES.settings = async main => {
  setHead("설정", "", true);
  main.innerHTML = `<div class="card"><h3>테마</h3><p class="small muted" style="margin-top:0">'시스템'은 휴대폰의 다크 모드 설정을 그대로 따릅니다.</p>
    <div class="seg" id="thm">${[["system", "시스템"], ["light", "밝게"], ["dark", "어둡게"]].map(([v, l]) => `<button data-v="${v}" class="${SET.theme === v ? "on" : ""}">${l}</button>`).join("")}</div></div>
    <div class="card"><h3>폴더 기본 정렬</h3><div class="seg" id="srt">${[["size", "용량"], ["name", "이름"], ["newest", "최신"], ["oldest", "오래된"]].map(([v, l]) => `<button data-v="${v}" class="${SET.treeSort === v ? "on" : ""}">${l}</button>`).join("")}</div></div>`;
  main.querySelectorAll("#thm button").forEach(b => b.onclick = async () => { SET = await api("settings", {theme: b.dataset.v}); applyTheme(); render(); });
  main.querySelectorAll("#srt button").forEach(b => b.onclick = async () => { SET = await api("settings", {treeSort: b.dataset.v}); render(); });
};
PAGES.perms = async main => {
  setHead("권한", "", true);
  const row = (ok, t, d, w) => `<div class="card"><div class="row2"><b>${t}</b><span class="pill" style="color:${ok ? "var(--l0)" : "var(--l1)"};background:${ok ? "var(--l0b)" : "var(--l1b)"}">${ok ? "허용됨" : "필요"}</span></div>
    <p class="small muted">${d}</p>${ok ? "" : `<button class="btn pri sm" data-w="${w}">허용하러 가기</button>`}</div>`;
  main.innerHTML = row(INFO.fileAccess, "모든 파일 접근", "저장공간의 폴더를 분석하고, 지운 파일을 앱 휴지통으로 옮기는 데 필요합니다.", "files")
    + row(INFO.usageAccess, "사용 정보 접근", "앱별 용량·캐시 크기와 마지막 사용일을 보는 데 필요합니다. (선택)", "usage")
    + `<p class="note">이 앱은 인터넷을 쓰지 않으며, 분석 결과와 기록은 이 휴대폰 안에만 저장됩니다.</p>`;
  main.querySelectorAll("[data-w]").forEach(b => b.onclick = () => api("request", {what: b.dataset.w}));
};

// ---------------------------------------------------------------------------
// 아래에서 올라오는 상세 창
// ---------------------------------------------------------------------------
function sheet(html) { $("#sheetBox").innerHTML = html; $("#sheet").classList.remove("hidden"); $("#sheetBox").scrollTop = 0; }
function closeSheet() { $("#sheet").classList.add("hidden"); $("#sheetBox").innerHTML = ""; }
$("#sheet").addEventListener("click", e => { if (e.target.id === "sheet" && !$("#sheet")._busy) closeSheet(); });

function verdictHTML(j) {
  const l = LV[j.level];
  const basis = j.source === "rule" ? "알려진 폴더와 일치" : j.source === "guess" ? "안에 든 파일 종류로 추정" : j.source === "file" ? "파일 이름·종류로 판단"
    : j.originPath ? `상위 폴더 '${esc(j.originName)}'의 판단을 따름` : "들어 있는 폴더 기준";
  return `<div class="verdict" style="background:${l.b}"><div class="vl"><span class="vbig" style="color:${l.c}">${l.name}</span><span class="vk">${esc(j.kind)}</span></div><div class="basis">${basis}</div></div>
    <div class="dsec"><h3>무엇인가요?</h3><p>${esc(j.desc)}</p></div>
    <div class="dsec"><h3>지워도 되나요? 어떻게 하나요?</h3><p class="advice" style="border-color:${l.c}">${esc(j.advice)}</p></div>`;
}
function delHTML(del) {
  if (!del) return "";
  if (!del.allowed) return `<div class="dsec"><h3>이 앱에서 지우기</h3><div class="blocked">${esc(del.reason)}</div></div>`;
  const label = del.mode === "contents" ? "안의 내용을 휴지통으로 비우기" : del.mode === "file" ? "파일을 휴지통으로" : "폴더를 휴지통으로";
  return `<div class="dsec"><h3>이 앱에서 지우기</h3>${del.note ? `<div class="warnbox" style="margin:0 0 10px"><b>함께 지워짐</b> ${esc(del.note.replace(/^안에 함께 들어 있는 항목: /, ""))}</div>` : ""}
    <button class="btn danger full" id="delBtn">${label}</button><p class="small muted">앱 휴지통으로 옮기며 [정리 기록]에서 되돌릴 수 있습니다.</p></div>`;
}
async function showNode(id, own) {
  let d; try { d = await api("node", {id, own: !!own}); } catch (e) { toast(e.message); return; }
  let h = `<h2>${esc(d.isRoot ? "내장 저장공간" : d.name)}${own ? " (바로 있는 파일)" : ""}</h2><div class="path">${esc(short(d.path))}</div>
    <div class="stats"><div class="stat"><b>${size(d.size)}</b><span>크기 · 전체의 ${pct(d.pct)}</span></div><div class="stat"><b>${num(d.files)}</b><span>파일${own ? "" : " · 폴더 " + num(d.dirs)}</span></div>
    <div class="stat"><b>${d.mod ? fmtDate(d.mod) : "-"}</b><span>최근 수정 ${d.mod ? "· " + rel(d.mod) : ""}</span></div>${d.errs ? `<div class="stat"><b>${num(d.errs)}</b><span>열 수 없는 항목</span></div>` : ""}</div>` + verdictHTML(d.judg);
  if (d.comp.length) h += `<div class="dsec"><h3>파일 구성</h3><div class="comp">${d.comp.map(c => `<span>${esc(c.name)}</span><div class="rb"><i style="width:${(c.ratio * 100).toFixed(1)}%"></i></div><span class="v">${pct(c.ratio)}</span><span class="v">${size(c.size)}</span>`).join("")}</div></div>`;
  if (d.kids.length) h += `<div class="dsec"><h3>가장 큰 하위 폴더</h3><div class="list" style="margin:0">${d.kids.map(k => `<div class="item" data-id="${k.id}" style="min-height:48px"><div class="main"><div class="t1">${esc(k.name)}</div></div>${pill(k.level)}<div class="side"><b>${size(k.size)}</b></div></div>`).join("")}</div></div>`;
  h += delHTML(d.del);
  sheet(h);
  $("#sheetBox").querySelectorAll(".item[data-id]").forEach(it => it.onclick = () => showNode(+it.dataset.id));
  const b = $("#delBtn");
  if (b) b.onclick = () => confirmDelete([{id, name: d.name, path: d.path, size: d.size, level: d.judg.level, kind: d.judg.kind, advice: d.judg.advice, mode: d.del.mode, strong: d.del.strong, note: d.del.note}]);
}
async function showFile(id) {
  let d; try { d = await api("file", {id}); } catch (e) { toast(e.message); return; }
  sheet(`<h2>${esc(d.name)}</h2><div class="path">${esc(short(d.path))}</div>
    <div class="stats"><div class="stat"><b>${size(d.size)}</b><span>크기 · 전체의 ${pct(d.pct)}</span></div><div class="stat"><b>${fmtDate(d.mod)}</b><span>수정 · ${rel(d.mod)}</span></div></div>
    <button class="btn full" id="openF">파일 열어 보기</button>` + verdictHTML(d.judg) + delHTML(d.del));
  $("#openF").onclick = () => api("openFile", {id}).catch(e => toast(e.message));
  const b = $("#delBtn");
  if (b) b.onclick = () => confirmDelete([{file: id, name: d.name, path: d.path, size: d.size, level: d.judg.level, kind: d.judg.kind, advice: d.judg.advice, mode: "file", strong: d.del.strong}]);
}
function showApp(a) {
  sheet(`<div style="display:flex;gap:12px;align-items:center;margin-top:6px"><div class="avatar" style="width:52px;height:52px">${a.icon ? `<img src="${a.icon}" alt="">` : esc(a.label.slice(0, 1))}</div>
    <div style="min-width:0"><h2 style="margin:0">${esc(a.label)}</h2><div class="small muted">${esc(a.pkg)}${a.version ? " · " + esc(a.version) : ""}</div></div></div>
    <div class="stats"><div class="stat"><b>${a.size ? size(a.size) : "-"}</b><span>전체 크기</span></div><div class="stat"><b>${a.lastUsed ? rel(a.lastUsed) : "-"}</b><span>마지막 사용</span></div>
    <div class="stat"><b>${size(a.appBytes)}</b><span>앱 · 데이터 ${size(a.dataBytes)}</span></div><div class="stat"><b>${size(a.cacheBytes)}</b><span>캐시</span></div></div>
    <p class="small muted">설치 ${fmtDate(a.installed)}${a.system ? " · 시스템 앱" : ""}</p>
    ${a.cacheBytes > 0 ? `<div class="note">캐시는 지워도 앱이 다시 만듭니다. [앱 정보 → 저장공간 → 캐시 삭제]를 누르세요. (Android 정책상 다른 앱의 캐시는 이 앱이 직접 지울 수 없습니다.)</div>` : ""}
    <div class="btns"><button class="btn" id="aInfo">앱 정보 (캐시 삭제)</button>${a.system ? "" : `<button class="btn danger" id="aDel">앱 삭제</button>`}</div>`);
  $("#aInfo").onclick = () => api("appAction", {pkg: a.pkg, action: "details"});
  const del = $("#aDel");
  if (del) del.onclick = async () => { await api("appAction", {pkg: a.pkg, action: "uninstall"}); closeSheet(); cache.apps = null; };
}

// ---------------------------------------------------------------------------
// 휴지통으로 보내기
// ---------------------------------------------------------------------------
const MODE_TXT = {contents: "안의 내용만 비움", folder: "폴더째", file: "파일"};
function confirmDelete(items, source) {
  const tot = items.reduce((a, i) => a + (i.size || 0), 0), strong = items.some(i => i.strong), one = items.length === 1 ? items[0] : null;
  sheet(`<h2>${one ? "휴지통으로 옮길까요?" : `${items.length}개 항목을 휴지통으로 옮길까요?`}</h2><p class="muted" style="margin:0">약 <b>${size(tot)}</b>를 정리합니다.</p>
    <div class="mlist">${items.map(i => `<div><div class="t">${pill(i.level)}<span class="n">${esc(i.name)}</span><b>${size(i.size)}</b></div><div class="small muted">${esc(i.kind || "")} · ${MODE_TXT[i.mode] || ""}</div>${i.note ? `<div class="er">${esc(i.note)}</div>` : ""}</div>`).join("")}</div>
    ${one && one.strong && one.advice ? `<div class="warnbox"><b>안내</b> ${esc(one.advice)}</div>` : ""}
    <ul class="mnote"><li>앱 휴지통으로 옮기며 <b>[정리 기록]에서 되돌릴 수 있어요.</b></li><li>실제 공간은 <b>휴지통을 비워야</b> 생깁니다.</li></ul>
    ${strong ? `<label class="ack"><input type="checkbox" id="ack">내용을 직접 확인했고, 지워도 된다는 것을 이해했습니다.</label>` : ""}
    <div class="btns"><button class="btn" id="sNo">취소</button><button class="btn danger" id="sGo" ${strong ? "disabled" : ""}>휴지통으로</button></div>`);
  $("#sNo").onclick = closeSheet;
  if (strong) $("#ack").onchange = e => $("#sGo").disabled = !e.target.checked;
  $("#sGo").onclick = () => runDelete(items, source);
}
async function runDelete(items, source) {
  const s = $("#sheet"); s._busy = true;
  $("#sheetBox").innerHTML = `<h2>정리하는 중…</h2><div class="pbar"><i></i></div>`;
  let res;
  try { res = await api("delete", {ids: items.filter(i => i.id != null).map(i => i.id), files: items.filter(i => i.file != null).map(i => i.file), source: source || "정리"}); }
  catch (e) { s._busy = false; sheet(`<h2>정리하지 못했습니다</h2><p>${esc(e.message)}</p><div class="btns"><button class="btn" id="sOk">확인</button></div>`); $("#sOk").onclick = closeSheet; return; }
  s._busy = false;
  const bad = res.results.filter(r => !r.ok);
  sheet(`<h2>${bad.length ? (res.freed > 0 ? "일부를 정리했습니다" : "정리하지 못했습니다") : "정리했습니다"}</h2><div class="bigfree">${size(res.freed)}</div>
    <p class="muted" style="margin-top:0">를 앱 휴지통으로 옮겼습니다. <b>휴지통을 비우면</b> 이만큼 공간이 생겨요.</p>
    <div class="mlist">${res.results.map(r => `<div><div class="t"><span class="n">${esc(r.name)}</span><b>${size(r.freed || 0)}</b></div>${r.ok ? `<div class="ok">휴지통으로 옮김</div>` : `<div class="er">${esc(r.error || "지우지 못했습니다")}</div>`}</div>`).join("")}</div>
    <div class="btns"><button class="btn" id="sHist">정리 기록</button><button class="btn pri" id="sOk">확인</button></div>`);
  $("#sOk").onclick = closeSheet;
  $("#sHist").onclick = () => { closeSheet(); setTab("more"); stacks.more = [{p: "more"}, {p: "history"}]; render(); };
  await refreshAfterChange();
}
async function refreshAfterChange() {
  try { summary = await api("summary"); } catch { return; }
  const keep = {snapSel: cache.snapSel};
  cache = keep;
  await loadInfo();
  render();
}

init();
