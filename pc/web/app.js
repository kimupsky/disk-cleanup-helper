"use strict";
// ============================================================================
// 디스크 정리 도우미 - 화면
// ============================================================================
const TOKEN = new URLSearchParams(location.search).get("t") || "";
const LV = [
  {name: "삭제 가능", c: "var(--l0)", b: "var(--l0b)", help: "캐시·임시 파일 등. 지워도 다시 만들어지거나 필요 없음"},
  {name: "확인 후 삭제", c: "var(--l1)", b: "var(--l1b)", help: "지울 수는 있지만 영향이 있음. 안내된 방법으로 정리"},
  {name: "삭제 금지", c: "var(--l2)", b: "var(--l2b)", help: "시스템·프로그램이 사용 중. 직접 지우면 안 됨"},
  {name: "개인 파일", c: "var(--l3)", b: "var(--l3b)", help: "내가 만들거나 받은 파일. 직접 보고 판단"},
  {name: "미확인", c: "var(--l4)", b: "var(--l4b)", help: "판단 근거 부족. 모르면 지우지 않는 것이 안전"},
];
const ICON = {
  tree: "M4 4v16M4 8h5M4 16h5M11 5h9v6h-9zM11 13h9v6h-9z",
  map: "M3 3h18v18H3zM12 3v18M3 12h9",
  hot: "M5 20V10M12 20V4M19 20v-7",
  change: "M3 17l6-6 4 4 8-8M15 7h6v6",
  cand: "M5 12l4 4L19 6",
  big: "M6 3h8l4 4v14H6zM14 3v4h4",
  old: "M12 7v5l3 3M12 3a9 9 0 1 0 0 18a9 9 0 0 0 0-18z",
  dup: "M8 8h12v12H8zM4 16V4h12",
  left: "M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3",
  prog: "M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z",
  tools: "M4 6h9M17 6h3M4 12h3M11 12h9M4 18h11M19 18h1M15 4v4M9 10v4M17 16v4",
  history: "M3 12a9 9 0 1 0 3-6.7M3 4v5h5",
  settings: "M12 15a3 3 0 1 0 0-6a3 3 0 0 0 0 6zM19.4 15a1.7 1.7 0 0 0 .3 1.8l.1.1a2 2 0 1 1-2.8 2.8l-.1-.1a1.7 1.7 0 0 0-1.8-.3a1.7 1.7 0 0 0-1 1.5V21a2 2 0 1 1-4 0v-.1a1.7 1.7 0 0 0-1.1-1.5a1.7 1.7 0 0 0-1.8.3l-.1.1a2 2 0 1 1-2.8-2.8l.1-.1a1.7 1.7 0 0 0 .3-1.8a1.7 1.7 0 0 0-1.5-1H3a2 2 0 1 1 0-4h.1a1.7 1.7 0 0 0 1.5-1.1a1.7 1.7 0 0 0-.3-1.8l-.1-.1a2 2 0 1 1 2.8-2.8l.1.1a1.7 1.7 0 0 0 1.8.3H9a1.7 1.7 0 0 0 1-1.5V3a2 2 0 1 1 4 0v.1a1.7 1.7 0 0 0 1 1.5a1.7 1.7 0 0 0 1.8-.3l.1-.1a2 2 0 1 1 2.8 2.8l-.1.1a1.7 1.7 0 0 0-.3 1.8V9a1.7 1.7 0 0 0 1.5 1H21a2 2 0 1 1 0 4h-.1a1.7 1.7 0 0 0-1.5 1z",
};
const NAV = [
  {g: "분석", items: [["tree", "폴더 트리"], ["map", "한눈에 보기"], ["hot", "큰 폴더 순위"], ["change", "지난 분석과 비교"]]},
  {g: "정리", items: [["cand", "정리 후보"], ["big", "큰 파일"], ["old", "오래 안 쓴 파일"], ["dup", "중복 파일"], ["left", "남은 찌꺼기"]]},
  {g: "프로그램", items: [["prog", "설치된 프로그램"]]},
  {g: "관리", items: [["tools", "시스템 정리 도구"], ["history", "정리 기록"], ["settings", "설정"]]},
];
const TITLES = Object.fromEntries(NAV.flatMap(g => g.items));
const NEEDS_SCAN = new Set(["tree", "map", "hot", "change", "cand", "big", "old", "dup", "left"]);
const FULL = new Set(["tools", "history", "settings"]);
const HINTS = {
  tree: "폴더를 펼치면 하위 폴더가 나옵니다. 막대와 %는 바로 위 폴더 대비 비율, '최근 수정'은 그 안에서 가장 최근에 바뀐 파일의 날짜입니다.",
  map: "상자 크기 = 용량입니다. 상자를 누르면 그 폴더 안으로 들어갑니다. 위의 경로를 눌러 돌아갈 수 있습니다.",
  hot: "용량이 <b>실제로 몰려 있는</b> 폴더입니다. 큰 하위 폴더 하나가 대부분인 상위 폴더는 빼고 더 구체적인 폴더를 보여 줍니다. 더블클릭: 폴더 열기",
  change: "같은 위치를 예전에 분석했던 결과와 비교해 <b>어디가 늘고 줄었는지</b> 보여 줍니다. 분석할 때마다 자동으로 기록됩니다(위치별 최근 12번).",
  cand: "<b>지워도 되거나 정리 방법이 정해진</b> 폴더입니다. 체크한 항목을 한 번에 휴지통으로 보낼 수 있습니다.",
  big: "용량이 큰 파일 300개입니다. 제목을 누르면 정렬이 바뀝니다. 더블클릭: 파일 위치 열기",
  old: "정한 기간 동안 <b>열거나 수정한 적이 없는</b> 큰 파일입니다.",
  dup: "이름이 달라도 <b>내용이 완전히 같은</b> 파일을 찾습니다. 시스템·프로그램 폴더는 제외합니다.",
  left: "설치된 프로그램 목록에 없는 프로그램의 데이터 폴더로 <b>추정</b>되는 곳입니다. 최근 60일 동안 바뀐 적 없는 1MB 이상 폴더만 보여 줍니다.",
  prog: "설치된 프로그램과 크기입니다. 안 쓰는 프로그램은 여기서 바로 제거할 수 있습니다.",
  tools: "운영체제에 들어 있는 정리 기능을 바로 실행합니다.",
  history: "이 앱으로 휴지통에 보낸 항목입니다. <b>휴지통을 비우기 전까지</b>는 원래 자리로 되돌릴 수 있습니다.",
  settings: "",
};

let INFO = {}, SET = {}, state = "idle", summary = null, view = "tree", selected = null, cache = {}, mapStack = [], pollT = null;
const $ = s => document.querySelector(s);
const esc = s => String(s ?? "").replace(/[&<>"']/g, c => ({"&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;"}[c]));
function el(tag, cls, html) { const e = document.createElement(tag); if (cls) e.className = cls; if (html != null) e.innerHTML = html; return e; }
function size(n) {
  const u = ["B", "KB", "MB", "GB", "TB"]; let i = 0; n = Number(n); const neg = n < 0; n = Math.abs(n);
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return (neg ? "-" : "") + (i < 2 || n >= 100 ? n.toFixed(0) : n.toFixed(1)) + " " + u[i];
}
const signed = n => (n > 0 ? "+" : "") + size(n);
const pct = r => (r * 100 >= 10 ? (r * 100).toFixed(0) : (r * 100).toFixed(1)) + "%";
const num = n => Number(n).toLocaleString("ko-KR");
const dur = s => { s = Math.round(s); return s < 60 ? s + "초" : Math.floor(s / 60) + "분 " + String(s % 60).padStart(2, "0") + "초"; };
function fmtDate(t) { if (!t) return "-"; const d = new Date(t * 1000); return `${d.getFullYear()}.${String(d.getMonth() + 1).padStart(2, "0")}.${String(d.getDate()).padStart(2, "0")}`; }
function fmtDateTime(t) { const d = new Date(t * 1000); return `${fmtDate(t)} ${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`; }
function rel(t) {
  if (!t) return "-";
  const s = Date.now() / 1000 - t, day = 86400;
  if (s < day) return "오늘"; if (s < 2 * day) return "어제"; if (s < 30 * day) return Math.floor(s / day) + "일 전";
  if (s < 365 * day) return Math.floor(s / (30 * day)) + "개월 전";
  const y = Math.floor(s / (365 * day)), m = Math.floor((s - y * 365 * day) / (30 * day));
  return y + "년" + (m ? " " + m + "개월" : "") + " 전";
}
const pill = lv => lv == null || lv < 0 ? "" : `<span class="pill" style="color:${LV[lv].c};background:${LV[lv].b}">${LV[lv].name}</span>`;
const barc = lv => lv == null || lv < 0 ? "var(--muted)" : LV[lv].c;
function toast(msg, ms = 2800) { const t = $("#toast"); t.textContent = msg; t.classList.add("show"); clearTimeout(t._h); t._h = setTimeout(() => t.classList.remove("show"), ms); }

async function api(path, body) {
  const opt = {headers: {"X-Token": TOKEN}};
  if (body !== undefined) { opt.method = "POST"; opt.headers["Content-Type"] = "application/json"; opt.body = JSON.stringify(body); }
  const r = await fetch("/api/" + path, opt);
  const t = await r.text();
  let d; try { d = JSON.parse(t); } catch { d = {error: t}; }
  if (!r.ok) { const e = new Error(d.error || ("오류 " + r.status)); e.status = r.status; throw e; }
  return d;
}

// ============================================================================
// 시작
// ============================================================================
async function init() {
  $("#legend").innerHTML = LV.map(l => `<span><i class="dot" style="background:${l.c}"></i>${l.name}</span>`).join("");
  try { INFO = await api("info"); } catch { $("#detail").textContent = "앱 서버에 연결할 수 없습니다. 앱을 다시 실행해 주세요."; return; }
  SET = INFO.settings;
  applyTheme(SET.theme);
  $("#path").value = INFO.defaultRoot;
  INFO.quick.forEach(l => {
    const b = el("button", "chip", esc(l.label)); b.title = l.path;
    b.onclick = () => { $("#path").value = l.path; markChip(); updateDisk(); };
    $("#quick").append(b);
  });
  markChip();
  if (INFO.canElevate) $("#elevate").classList.remove("hidden");
  buildNav();
  updateDisk();
  setView("tree");
  showWelcomeDetail();
  setInterval(() => api("ping").catch(() => {}), 3000);
  api("ping").catch(() => {});
  addEventListener("pagehide", () => navigator.sendBeacon("/api/bye?t=" + TOKEN));
  addEventListener("resize", () => { if (view === "map" && state === "done") drawMap(); });
  // 이미 분석된 결과가 있으면(트레이에서 다시 연 경우) 불러오기
  try { const p = await api("progress"); if (p.state === "running" || p.state === "aggregating") { beginProgressUI(); poll(); } else if (p.state === "done") { $("#path").value = p.root; markChip(); await onDone(); } } catch {}
}
function applyTheme(t) { document.documentElement.dataset.theme = t || "system"; }
function markChip() { const v = $("#path").value.trim(); document.querySelectorAll(".chip").forEach(c => c.classList.toggle("on", c.title === v)); }
let diskT;
function updateDisk() {
  clearTimeout(diskT);
  diskT = setTimeout(async () => {
    try {
      const d = await api("disk?path=" + encodeURIComponent($("#path").value));
      if (!d.ok) { $("#disk").innerHTML = ""; return; }
      const r = d.used / d.total;
      $("#disk").innerHTML = `<span>이 위치의 디스크</span><div class="meter"><i style="width:${(r * 100).toFixed(1)}%;background:${r > 0.9 ? "var(--l2)" : "var(--ink)"}"></i></div>
        <span><b>${size(d.used)}</b> / ${size(d.total)} 사용 · 남은 공간 <b>${size(d.free)}</b></span>`;
    } catch {}
  }, 250);
}
$("#path").addEventListener("input", () => { markChip(); updateDisk(); });
$("#path").addEventListener("keydown", e => { if (e.key === "Enter") startScan(); });
$("#browse").onclick = async () => {
  try { const d = await api("browse", {path: $("#path").value}); if (!d.cancelled && d.path) { $("#path").value = d.path; markChip(); updateDisk(); } }
  catch (e) { toast(e.message); }
};
$("#elevate").onclick = async () => {
  try { await api("elevate", {}); toast("관리자 권한으로 새 창을 엽니다. 이 창은 곧 닫힙니다."); setTimeout(() => window.close(), 1500); }
  catch (e) { toast(e.message); }
};

// ============================================================================
// 메뉴 / 화면 전환
// ============================================================================
function buildNav() {
  const side = $("#side"); side.innerHTML = "";
  NAV.forEach(g => {
    side.append(el("h4", null, g.g));
    g.items.forEach(([k, t]) => {
      const b = el("button", "nav", `<svg viewBox="0 0 24 24"><path d="${ICON[k]}"/></svg><span>${t}</span><span class="cnt" id="cnt-${k}"></span>`);
      b.dataset.v = k;
      b.onclick = () => setView(k);
      side.append(b);
    });
  });
  updateNav();
}
function updateNav() {
  document.querySelectorAll(".nav").forEach(b => {
    b.classList.toggle("on", b.dataset.v === view);
    b.classList.toggle("dim", NEEDS_SCAN.has(b.dataset.v) && state !== "done");
  });
  const c = summary ? (summary.safeN + summary.cautionN + summary.personalN) : 0;
  $("#cnt-cand").textContent = c || "";
}
function setView(v) {
  view = v;
  updateNav();
  $("#shell").classList.toggle("full", FULL.has(v));
  $("#vtitle").textContent = TITLES[v];
  $("#vhint").innerHTML = HINTS[v] || "";
  $("#vhint").classList.toggle("hidden", !HINTS[v]);
  $("#vtools").innerHTML = "";
  render();
}
async function render() {
  const body = $("#view");
  if (NEEDS_SCAN.has(view) && state !== "done") {
    $("#vhint").classList.add("hidden");
    body.innerHTML = "";
    body.append(state === "running" ? progressEl() : welcomeEl());
    return;
  }
  const fn = VIEWS[view];
  try { await fn(body); } catch (e) { body.innerHTML = `<p class="empty-msg">${esc(e.message)}</p>`; }
}
const loading = () => `<p class="empty-msg"><span class="spin"></span>불러오는 중…</p>`;

// ============================================================================
// 분석
// ============================================================================
$("#scan").onclick = startScan;
$("#stop").onclick = () => api("stop", {}).catch(() => {});
async function startScan() {
  if (state === "running") return;
  try { await api("scan", {path: $("#path").value}); } catch (e) { toast(e.message); return; }
  beginProgressUI();
  poll();
}
function beginProgressUI() {
  state = "running"; summary = null; selected = null; cache = {}; mapStack = [];
  $("#scan").classList.add("hidden"); $("#stop").classList.remove("hidden");
  ["#open", "#copy", "#sumBtn"].forEach(s => $(s).disabled = true);
  $("#detail").innerHTML = `<div class="guide"><h3 style="margin-top:0">분석 중에는</h3><p>분석은 읽기만 합니다. 어떤 파일도 바꾸거나 지우지 않습니다.</p>${levelGuide()}</div>`;
  if (!NEEDS_SCAN.has(view)) setView("tree"); else { updateNav(); render(); }
}
function progressEl() {
  return el("div", "emptyv", `<div class="progress"><h2>분석하는 중입니다…</h2><div class="pbar"><i></i></div>
    <div class="pstats"><div><b id="pf">0</b><span>파일</span></div><div><b id="pd">0</b><span>폴더</span></div>
    <div><b id="pb">0 B</b><span>확인한 용량</span></div><div><b id="pt">0초</b><span>걸린 시간</span></div></div>
    <div class="pcur" id="pc"></div>
    <p class="lbl" style="margin-top:14px">드라이브 전체는 몇 분 걸릴 수 있습니다. [중지]를 누르면 그때까지의 결과를 보여 줍니다.</p></div>`);
}
async function poll() {
  clearTimeout(pollT);
  let p;
  try { p = await api("progress"); } catch { pollT = setTimeout(poll, 800); return; }
  if ($("#pf")) {
    $("#pf").textContent = num(p.files); $("#pd").textContent = num(p.dirs);
    $("#pb").textContent = size(p.bytes); $("#pt").textContent = dur(p.elapsed);
    $("#pc").textContent = "‎" + (p.current || "");
  }
  if (p.state === "done") return onDone();
  pollT = setTimeout(poll, 250);
}
async function onDone() {
  $("#scan").classList.remove("hidden"); $("#stop").classList.add("hidden");
  try { summary = await api("summary"); } catch (e) { toast(e.message); state = "idle"; return; }
  state = "done"; cache = {};
  $("#sumBtn").disabled = false;
  updateNav();
  setView(view);
  renderSummary();
}

// ============================================================================
// 공통: 표, 일괄 정리 막대
// ============================================================================
// cols: {t, w, f(r,i)->html, sort(r)->값, right, cls, title(r)}
// opt: {check(r)->{ok,on,title}, onSel(r,tr), onOpen(r), onCheck()}
function makeTable(cols, rows, opt = {}) {
  const t = el("table");
  const hasCk = !!opt.check;
  if (hasCk) rows.forEach(r => { const c = opt.check(r); r._ok = c.ok; r._ck = c.ok && c.on; r._ckt = c.title || ""; });
  let sIdx = -1, sDir = -1;
  const colg = (hasCk ? `<col style="width:40px">` : "") + cols.map(c => `<col style="width:${c.w || "auto"}">`).join("");
  t.innerHTML = `<colgroup>${colg}</colgroup><thead><tr>${hasCk ? `<th class="ck"><input type="checkbox" title="전체 선택"></th>` : ""}${
    cols.map((c, i) => `<th data-i="${i}" class="${c.sort ? "sortable" : ""}" style="${c.right ? "text-align:right" : ""}">${c.t}<span class="arr"></span></th>`).join("")}</tr></thead>`;
  const tb = el("tbody"); t.append(tb);
  const draw = () => {
    tb.innerHTML = "";
    rows.forEach((r, i) => {
      const tr = el("tr", "r", (hasCk ? `<td class="ck"><input type="checkbox" ${r._ok ? "" : "disabled"} ${r._ck ? "checked" : ""} title="${esc(r._ckt)}"></td>` : "") +
        cols.map(c => `<td class="${c.cls || ""}" style="${c.right ? "text-align:right" : ""}" title="${esc(c.title ? c.title(r) : "")}">${c.f(r, i)}</td>`).join(""));
      tr._r = r;
      if (hasCk) {
        const ck = tr.querySelector("input");
        ck.onclick = e => e.stopPropagation();
        ck.onchange = () => { r._ck = ck.checked; opt.onCheck && opt.onCheck(); };
        tr.querySelector("td.ck").onclick = e => { e.stopPropagation(); if (!ck.disabled && e.target !== ck) { ck.checked = !ck.checked; r._ck = ck.checked; opt.onCheck && opt.onCheck(); } };
      }
      tr.onclick = () => { selectRow(tr); opt.onSel && opt.onSel(r, tr); };
      tr.ondblclick = () => opt.onOpen && opt.onOpen(r);
      tb.append(tr);
    });
  };
  t.querySelectorAll("th.sortable").forEach(th => th.onclick = () => {
    const i = +th.dataset.i;
    if (sIdx === i) sDir = -sDir; else { sIdx = i; sDir = cols[i].dir || -1; }
    const f = cols[i].sort;
    rows.sort((a, b) => { const x = f(a), y = f(b); return (x < y ? -1 : x > y ? 1 : 0) * sDir; });
    t.querySelectorAll("th .arr").forEach(a => a.textContent = "");
    th.querySelector(".arr").textContent = sDir > 0 ? "▲" : "▼";
    draw();
  });
  if (hasCk) t.querySelector("th.ck input").onchange = e => { rows.forEach(r => { if (r._ok) r._ck = e.target.checked; }); draw(); opt.onCheck && opt.onCheck(); };
  draw();
  return {el: t, rows, redraw: draw};
}
function bulkBar(tbl, toItem, opt = {}) {
  const bar = el("div", "bulkbar", `<div class="info"></div>${opt.safeBtn ? `<button class="btn sm" data-a="safe">삭제 가능만 선택</button>` : ""}
    <button class="btn sm" data-a="none">선택 해제</button><button class="btn sm delete" data-a="go">${opt.label || "선택한 항목 휴지통으로"}</button>`);
  const upd = () => {
    const sel = tbl.rows.filter(r => r._ck);
    const tot = sel.reduce((a, r) => a + r.size, 0);
    bar.querySelector(".info").innerHTML = sel.length ? `<b>${sel.length}개</b> 선택 · 약 <b>${size(tot)}</b>` : "정리할 항목을 체크하세요";
    bar.querySelector('[data-a="go"]').disabled = !sel.length;
  };
  const s = bar.querySelector('[data-a="safe"]');
  if (s) s.onclick = () => { tbl.rows.forEach(r => { if (r._ok) r._ck = r.level === 0; }); tbl.redraw(); upd(); };
  bar.querySelector('[data-a="none"]').onclick = () => { tbl.rows.forEach(r => r._ck = false); tbl.redraw(); upd(); };
  bar.querySelector('[data-a="go"]').onclick = () => { const items = tbl.rows.filter(r => r._ck).map(toItem); if (items.length) confirmDelete(items, opt.source); };
  upd();
  return {el: bar, update: upd};
}
function selectRow(row) {
  document.querySelectorAll(".trow.sel, tr.r.sel, .blk.sel, .drow.sel").forEach(x => x.classList.remove("sel"));
  row && row.classList.add("sel");
}
const nodeItem = r => ({id: r.id, name: r.name, path: r.path, size: r.size, level: r.level, kind: r.kind, mode: r.del && r.del.mode, strong: r.del && r.del.strong, note: r.del && r.del.note});
const fileItem = r => ({file: r.id, name: r.name, path: (r.dir || "") + (INFO.os === "windows" ? "\\" : "/") + r.name, size: r.size, level: r.level, kind: r.kind, mode: "file", strong: r.del && r.del.strong});
const fileCols = (extra = []) => [
  {t: "크기", w: "84px", right: true, f: r => `<b>${size(r.size)}</b>`, sort: r => r.size},
  {t: "판단", w: "104px", f: r => pill(r.level), sort: r => r.level},
  {t: "파일 이름", w: "26%", f: r => esc(r.name), title: r => r.name, sort: r => r.name.toLowerCase(), dir: 1},
  ...extra,
  {t: "위치(폴더)", w: "auto", cls: "path", f: r => esc(r.dir), title: r => r.dir, sort: r => r.dir.toLowerCase(), dir: 1},
];

// ============================================================================
// 화면들
// ============================================================================
const VIEWS = {};

// ---------- 폴더 트리 ----------
VIEWS.tree = async body => {
  const sel = el("select", "sel", [["size", "용량 큰 순"], ["name", "이름순"], ["newest", "최근 수정순"], ["oldest", "오래된 순"]]
    .map(([v, t]) => `<option value="${v}" ${SET.treeSort === v ? "selected" : ""}>${t}</option>`).join(""));
  sel.onchange = async () => { SET = (await api("settings", Object.assign({}, SET, {treeSort: sel.value}))).settings; rebuildTree(); };
  $("#vtools").append(el("span", "lbl", "정렬"), sel);
  if (!cache.tree) buildTree();
  body.innerHTML = ""; body.append(cache.tree);
};
function openIds() {
  if (!cache.tree) return new Set();
  return new Set([...cache.tree.querySelectorAll(".tnode")].filter(w => w._loaded && !w.lastChild.classList.contains("hidden")).map(w => w._r.id));
}
function rebuildTree() { const ids = openIds(); buildTree(ids); if (view === "tree") { $("#view").innerHTML = ""; $("#view").append(cache.tree); } }
let reopen = new Set();
function buildTree(ids) {
  reopen = ids || new Set();
  const p = el("div");
  p.innerHTML = `<div class="grid thead"><div>이름</div><div class="num">크기</div><div>비율</div><div class="num">파일 수</div><div>최근 수정</div><div>판단</div><div>무엇인지</div></div>`;
  const root = Object.assign({}, summary.root, {name: summary.root.path, ratio: 1});
  const node = treeNode(root, 0);
  p.append(node);
  toggle(node, true);
  cache.tree = p;
}
function treeNode(r, depth) {
  const wrap = el("div", "tnode");
  const row = el("div", "grid trow" + (r.own ? " own" : "") + (r.rest ? " rest" : ""));
  row.innerHTML = `<div class="c-name" style="padding-left:${6 + depth * 18}px">
      <span class="caret ${r.hasKids ? "has" : ""}">${r.hasKids ? "&#9656;" : ""}</span><span class="nm" title="${esc(r.name)}">${esc(r.name)}</span></div>
    <div class="num">${size(r.size)}</div>
    <div class="c-ratio"><div class="rb"><i style="width:${Math.max(r.ratio * 100, r.size ? 0.8 : 0).toFixed(1)}%;background:${barc(r.level)}"></i></div><span>${pct(r.ratio)}</span></div>
    <div class="num">${r.files != null ? num(r.files) : ""}</div>
    <div class="date" title="${r.mod ? rel(r.mod) : ""}">${r.mod ? fmtDate(r.mod) : ""}</div>
    <div>${r.rest ? "" : pill(r.level)}</div>
    <div class="kind" title="${esc(r.kind || "")}">${esc(r.kind || "")}</div>`;
  wrap.append(row);
  wrap.append(el("div", "tkids hidden"));
  wrap._r = r; wrap._depth = depth;
  if (!r.rest) {
    row.onclick = e => { selectRow(row); if (e.target.closest(".caret.has")) toggle(wrap); showNode(r.id, r.own); };
    row.ondblclick = () => { if (r.hasKids) toggle(wrap); };
  }
  return wrap;
}
async function toggle(wrap, forceOpen) {
  const r = wrap._r, kids = wrap.lastChild, caret = wrap.querySelector(".caret");
  if (!r.hasKids) return;
  const open = forceOpen || kids.classList.contains("hidden");
  if (open && !wrap._loaded) {
    wrap._loaded = true;
    try {
      const d = await api(`children?id=${r.id}&sort=${SET.treeSort}`);
      d.rows.forEach(c => { const n = treeNode(c, wrap._depth + 1); kids.append(n); if (!c.own && reopen.has(c.id)) toggle(n, true); });
      if (d.rest) kids.append(treeNode({rest: true, name: `나머지 폴더 ${num(d.rest.n)}개`, size: d.rest.size, ratio: d.rest.size / (r.size || 1), level: -1}, wrap._depth + 1));
    } catch (e) { wrap._loaded = false; toast(e.message); return; }
  }
  kids.classList.toggle("hidden", !open);
  caret.classList.toggle("open", open);
}

// ---------- 한눈에 보기 ----------
VIEWS.map = async body => {
  body.innerHTML = `<div class="crumbs" id="crumbs"></div><div id="map"></div>`;
  if (!mapStack.length) mapStack = [{id: 0, name: shortName(summary.root.path)}];
  await drawMap();
};
function shortName(p) { const s = p.replace(/[\\/]+$/, ""); const i = Math.max(s.lastIndexOf("/"), s.lastIndexOf("\\")); return i >= 0 && s.length > 3 ? s.slice(i + 1) || p : p; }
async function drawMap() {
  const box = $("#map"); if (!box) return;
  const c = $("#crumbs"); c.innerHTML = "";
  mapStack.forEach((m, i) => {
    if (i) c.append(el("span", "sep", "/"));
    const a = el("a", null, esc(m.name));
    a.onclick = () => { mapStack = mapStack.slice(0, i + 1); drawMap(); showNode(m.id); };
    c.append(a);
  });
  const top = mapStack[mapStack.length - 1];
  let d;
  try { d = await api("children?sort=size&id=" + top.id); }
  catch (e) { if (mapStack.length > 1) { mapStack = [mapStack[0]]; return drawMap(); } toast(e.message); return; }
  const items = d.rows.filter(r => r.size > 0).map(r => ({r, v: r.size}));
  if (d.rest && d.rest.size > 0) items.push({r: {rest: true, name: `나머지 ${num(d.rest.n)}개`, size: d.rest.size, level: -1}, v: d.rest.size});
  box.innerHTML = "";
  const W = box.clientWidth, H = Math.max($("#view").clientHeight - 70, 300);
  box.style.height = H + "px";
  if (!items.length) { box.innerHTML = `<p class="empty-msg">하위 항목이 없습니다.</p>`; return; }
  layout(items, 0, 0, W, H).forEach(b => {
    const r = b.r, plain = r.own || r.rest;
    const blk = el("div", "blk");
    Object.assign(blk.style, {left: b.x + "px", top: b.y + "px", width: b.w + "px", height: b.h + "px",
      background: plain ? "var(--code)" : LV[r.level].b, color: plain ? "var(--muted)" : LV[r.level].c});
    if (b.w > 54 && b.h > 34) blk.innerHTML = `<div class="bn">${esc(r.own ? "(이 폴더의 파일)" : r.name)}</div><div class="bs">${size(r.size)}</div>`;
    else if (b.w > 34 && b.h > 18) blk.innerHTML = `<div class="bs">${size(r.size)}</div>`;
    blk.title = (r.own ? "이 폴더에 바로 있는 파일" : r.name) + " · " + size(r.size) + (r.kind ? " · " + r.kind : "");
    if (!r.rest) blk.onclick = () => {
      if (r.own) { selectRow(blk); showNode(r.id, true); return; }
      showNode(r.id);
      if (r.hasKids) { mapStack.push({id: r.id, name: r.name}); drawMap(); } else selectRow(blk);
    };
    box.append(blk);
  });
}
function layout(items, x, y, w, h) {
  const sum = items.reduce((s, i) => s + i.v, 0); if (!sum) return [];
  const sc = w * h / sum;
  const nodes = items.map(i => Object.assign({}, i, {a: i.v * sc}));
  const out = []; let rect = {x, y, w, h}, row = [], i = 0;
  const worst = (row, side) => {
    const s = row.reduce((a, r) => a + r.a, 0); let mx = 0, mn = Infinity;
    row.forEach(r => { mx = Math.max(mx, r.a); mn = Math.min(mn, r.a); });
    return Math.max(side * side * mx / (s * s), (s * s) / (side * side * mn));
  };
  const place = () => {
    const s = row.reduce((a, r) => a + r.a, 0);
    if (rect.w >= rect.h) { const cw = s / rect.h; let yy = rect.y; row.forEach(r => { const hh = r.a / cw; out.push(Object.assign(r, {x: rect.x, y: yy, w: cw, h: hh})); yy += hh; }); rect = {x: rect.x + cw, y: rect.y, w: rect.w - cw, h: rect.h}; }
    else { const rh = s / rect.w; let xx = rect.x; row.forEach(r => { const ww = r.a / rh; out.push(Object.assign(r, {x: xx, y: rect.y, w: ww, h: rh})); xx += ww; }); rect = {x: rect.x, y: rect.y + rh, w: rect.w, h: rect.h - rh}; }
    row = [];
  };
  while (i < nodes.length) {
    const side = Math.min(rect.w, rect.h), n = nodes[i];
    if (!row.length || worst(row.concat([n]), side) <= worst(row, side)) { row.push(n); i++; } else place();
  }
  if (row.length) place();
  return out;
}

// ---------- 큰 폴더 순위 ----------
VIEWS.hot = async body => {
  body.innerHTML = loading();
  const rows = cache.hot || (cache.hot = await api("hotspots"));
  if (!rows.length) { body.innerHTML = `<p class="empty-msg">큰 폴더가 없습니다.</p>`; return; }
  const t = makeTable([
    {t: "순위", w: "52px", cls: "rank", f: (r, i) => i + 1},
    {t: "크기", w: "86px", right: true, f: r => `<b>${size(r.size)}</b>`, sort: r => r.size},
    {t: "판단", w: "104px", f: r => pill(r.level), sort: r => r.level},
    {t: "무엇인지", w: "24%", f: r => esc(r.kind), title: r => r.kind, sort: r => r.kind},
    {t: "최근 수정", w: "92px", f: r => `<span class="date">${fmtDate(r.mod)}</span>`, sort: r => r.mod},
    {t: "위치", w: "auto", cls: "path", f: r => esc(r.path), title: r => r.path, sort: r => r.path.toLowerCase(), dir: 1},
  ], rows.slice(), {onSel: r => showNode(r.id), onOpen: r => openItem({id: r.id})});
  body.innerHTML = ""; body.append(t.el);
};

// ---------- 지난 분석과 비교 ----------
VIEWS.change = async body => {
  body.innerHTML = loading();
  const snaps = cache.snaps || (cache.snaps = await api("snapshots"));
  if (!snaps.length) {
    body.innerHTML = `<div class="emptyv"><div class="welcome"><h2>비교할 이전 분석이 아직 없습니다</h2><p>같은 위치를 나중에 다시 분석하면, 그사이 어디가 늘고 줄었는지 여기서 보여 드립니다. 분석 결과는 자동으로 기록됩니다.</p></div></div>`;
    return;
  }
  const sel = el("select", "sel", snaps.map(s => `<option value="${s.time}">${fmtDateTime(s.time)} (${size(s.size)})</option>`).join(""));
  if (cache.snapSel) sel.value = cache.snapSel;
  sel.onchange = () => { cache.snapSel = sel.value; cache.cmp = null; render(); };
  $("#vtools").innerHTML = ""; $("#vtools").append(el("span", "lbl", "비교할 분석"), sel);
  const snap = sel.value;
  const d = (cache.cmp && cache.cmp.snap == snap) ? cache.cmp : (cache.cmp = await api("compare?snap=" + snap));
  body.innerHTML = "";
  const cls = d.delta > 0 ? "plus" : d.delta < 0 ? "minus" : "";
  body.append(el("div", "totals", `
    <div class="tot plain"><b>${size(d.oldSize)}</b><span>${fmtDateTime(d.snap)} (${rel(d.snap)})</span></div>
    <div class="tot plain"><b>${size(d.curSize)}</b><span>지금</span></div>
    <div class="tot plain"><b class="${cls}">${signed(d.delta)}</b><span>그사이 변화 · 파일 ${d.curFiles - d.oldFiles >= 0 ? "+" : ""}${num(d.curFiles - d.oldFiles)}개</span></div>`));
  const mk = (items, title) => {
    body.append(el("div", "sec-title", title));
    if (!items.length) { body.append(el("p", "empty-msg", "눈에 띄는 변화가 없습니다.")); return; }
    const t = makeTable([
      {t: "변화", w: "96px", right: true, f: r => `<span class="${r.delta > 0 ? "plus" : "minus"}">${signed(r.delta)}</span>`, sort: r => Math.abs(r.delta)},
      {t: "이전 → 지금", w: "160px", f: r => `${size(r.old)} → ${r.status === "gone" ? "없음" : size(r.cur)}`},
      {t: "판단", w: "180px", f: r => r.status === "gone" ? `<span class="tag">사라짐</span>` : (r.status === "new" ? `<span class="tag">새로 생김</span> ` : "") + pill(r.level)},
      {t: "위치", w: "auto", cls: "path", f: r => esc(r.path), title: r => r.path},
    ], items, {onSel: r => { if (r.id >= 0) showNode(r.id); }, onOpen: r => { if (r.id >= 0) openItem({id: r.id}); }});
    body.append(t.el);
  };
  mk(d.grow, `늘어난 곳 (${d.grow.length})`);
  mk(d.shrink, `줄어든 곳 (${d.shrink.length})`);
  body.append(el("p", "notice", `${size(d.threshold)} 이상 바뀐 곳 중 가장 구체적인 폴더를 보여 줍니다.`));
};

// ---------- 정리 후보 ----------
VIEWS.cand = async body => {
  body.innerHTML = loading();
  const rows = cache.cand || (cache.cand = await api("candidates"));
  const s = summary;
  body.innerHTML = "";
  body.append(el("div", "totals", `
    <div class="tot" style="background:var(--l0b);color:var(--l0)"><b>${size(s.safe)}</b><span>바로 지워도 되는 곳 ${s.safeN}개</span></div>
    <div class="tot" style="background:var(--l1b);color:var(--l1)"><b>${size(s.caution)}</b><span>확인 후 정리할 곳 ${s.cautionN}개</span></div>
    <div class="tot" style="background:var(--l3b);color:var(--l3)"><b>${size(s.personal)}</b><span>내 파일 중 정리하기 좋은 곳 ${s.personalN}개</span></div>`));
  if (!rows.length) { body.append(el("p", "empty-msg", "해당하는 항목이 없습니다.")); return; }
  let bar;
  const t = makeTable([
    {t: "판단", w: "104px", f: r => pill(r.level), sort: r => r.level},
    {t: "무엇인지", w: "28%", f: r => esc(r.kind) + (r.del && r.del.allowed && r.del.mode === "contents" ? ' <span class="lbl">(내용만 비움)</span>' : ""), title: r => r.kind},
    {t: "크기", w: "86px", right: true, f: r => `<b>${size(r.size)}</b>`, sort: r => r.size},
    {t: "위치", w: "auto", cls: "path", f: r => esc(r.path), title: r => r.path},
  ], rows.map(r => Object.assign({}, r)), {
    check: r => ({ok: r.del && r.del.allowed, on: r.level === 0, title: r.del ? (r.del.allowed ? (r.del.mode === "contents" ? "안의 내용만 비웁니다" : "폴더째 휴지통으로") : r.del.reason) : ""}),
    onCheck: () => bar.update(), onSel: r => showNode(r.id), onOpen: r => openItem({id: r.id}),
  });
  bar = bulkBar(t, nodeItem, {safeBtn: true});
  body.append(t.el, bar.el);
};

// ---------- 큰 파일 ----------
VIEWS.big = async body => {
  body.innerHTML = loading();
  const rows = cache.big || (cache.big = await api("files"));
  if (!rows.length) { body.innerHTML = `<p class="empty-msg">1MB 이상인 파일이 없습니다.</p>`; return; }
  let bar;
  const t = makeTable(fileCols([
    {t: "무엇인지", w: "18%", f: r => esc(r.kind), title: r => r.kind},
    {t: "수정일", w: "92px", f: r => `<span class="date">${fmtDate(r.mod)}</span>`, sort: r => r.mod},
  ]), rows.map(r => Object.assign({}, r)), {
    check: r => ({ok: r.del.allowed, on: false, title: r.del.allowed ? "" : r.del.reason}),
    onCheck: () => bar.update(), onSel: r => showFile(r.id), onOpen: r => openItem({file: r.id}),
  });
  bar = bulkBar(t, fileItem, {source: "큰 파일"});
  body.innerHTML = ""; body.append(t.el, bar.el);
};

// ---------- 오래 안 쓴 파일 ----------
VIEWS.old = async body => {
  const days = el("select", "sel", [[180, "6개월"], [365, "1년"], [730, "2년"], [1095, "3년"], [1825, "5년"]].map(([v, t]) => `<option value="${v}" ${SET.oldDays == v ? "selected" : ""}>${t} 이상</option>`).join(""));
  const mins = el("select", "sel", [[10, "10MB"], [50, "50MB"], [100, "100MB"], [500, "500MB"], [1024, "1GB"]].map(([v, t]) => `<option value="${v}" ${SET.oldMinMB == v ? "selected" : ""}>${t} 이상</option>`).join(""));
  const go = () => { SET.oldDays = +days.value; SET.oldMinMB = +mins.value; cache.old = null; render(); };
  days.onchange = go; mins.onchange = go;
  $("#vtools").innerHTML = ""; $("#vtools").append(el("span", "lbl", "안 쓴 기간"), days, el("span", "lbl", "크기"), mins);
  body.innerHTML = loading();
  const d = cache.old || (cache.old = await api(`old?days=${days.value}&minMB=${mins.value}`));
  body.innerHTML = "";
  body.append(el("div", "totals", `<div class="tot plain"><b>${num(d.count)}개</b><span>${days.selectedOptions[0].text} 쓰지 않은 ${mins.selectedOptions[0].text} 파일</span></div>
    <div class="tot plain"><b>${size(d.total)}</b><span>합계${d.count > d.rows.length ? ` (큰 순서로 ${num(d.rows.length)}개만 표시)` : ""}</span></div>`));
  if (d.os === "windows") body.append(el("p", "notice", "Windows는 설정에 따라 '열어 본 날짜'를 기록하지 않을 수 있습니다. 그런 경우 수정한 날짜를 기준으로 합니다. 지우기 전에 파일을 한 번 확인하세요."));
  if (!d.rows.length) { body.append(el("p", "empty-msg", "조건에 맞는 파일이 없습니다.")); return; }
  let bar;
  const t = makeTable(fileCols([
    {t: "마지막 사용", w: "110px", f: r => `<span class="date" title="${fmtDate(r.used)}">${rel(r.used)}</span>`, sort: r => r.used, dir: 1},
    {t: "수정일", w: "92px", f: r => `<span class="date">${fmtDate(r.mod)}</span>`, sort: r => r.mod},
  ]), d.rows.map(r => Object.assign({}, r)), {
    check: r => ({ok: r.del.allowed, on: false, title: r.del.allowed ? "" : r.del.reason}),
    onCheck: () => bar.update(), onSel: r => showFile(r.id), onOpen: r => openItem({file: r.id}),
  });
  bar = bulkBar(t, fileItem, {source: "오래 안 쓴 파일"});
  body.append(t.el, bar.el);
};

// ---------- 중복 파일 ----------
let dupT = null;
VIEWS.dup = async body => {
  clearTimeout(dupT);
  const d = await api("dups");
  const mins = el("select", "sel", [[1, "1MB"], [10, "10MB"], [100, "100MB"]].map(([v, t]) => `<option value="${v}" ${(d.minMB || SET.dupMinMB) == v ? "selected" : ""}>${t} 이상</option>`).join(""));
  const start = el("button", "btn sm primary", d.state === "idle" ? "중복 찾기 시작" : "다시 찾기");
  start.onclick = async () => { try { await api("dups/start", {minMB: +mins.value}); render(); } catch (e) { toast(e.message); } };
  $("#vtools").innerHTML = ""; $("#vtools").append(el("span", "lbl", "파일 크기"), mins, start);
  if (d.state === "idle") {
    body.innerHTML = `<div class="emptyv"><div class="welcome"><h2>중복 파일 찾기</h2><p>크기가 같은 파일끼리 먼저 묶고, 앞뒤 부분과 전체 내용을 차례로 비교해 <b>완전히 같은 파일</b>만 찾습니다. 파일이 많으면 몇 분 걸릴 수 있습니다.</p>
      <p class="lbl">Windows·프로그램 폴더처럼 지우면 안 되는 곳의 파일은 처음부터 제외합니다.</p></div></div>`;
    return;
  }
  if (d.state === "빠른 비교" || d.state === "내용 비교") {
    const ratio = d.state === "빠른 비교" ? (d.total ? d.done / d.total : 0) : (d.bytesTotal ? d.bytesDone / d.bytesTotal : 0);
    body.innerHTML = `<div class="emptyv"><div class="progress"><h2>중복 파일을 찾는 중… (${d.state})</h2>
      <div class="pbar det"><i style="width:${(ratio * 100).toFixed(1)}%"></i></div>
      <div class="pstats" style="grid-template-columns:repeat(3,1fr)"><div><b>${num(d.total)}</b><span>비교 대상 파일</span></div>
      <div><b>${d.state === "빠른 비교" ? num(d.done) + "개" : size(d.bytesDone) + " / " + size(d.bytesTotal)}</b><span>진행</span></div><div><b>${dur(d.elapsed)}</b><span>걸린 시간</span></div></div>
      <button class="btn sm" id="dupCancel">취소</button></div></div>`;
    $("#dupCancel").onclick = async () => { await api("dups/cancel", {}); render(); };
    dupT = setTimeout(() => { if (view === "dup") render(); }, 600);
    return;
  }
  if (d.state === "취소됨") { body.innerHTML = `<p class="empty-msg">찾기를 취소했습니다. [다시 찾기]를 누르세요.</p>`; return; }
  const groups = d.groups || [];
  body.innerHTML = "";
  body.append(el("div", "totals", `<div class="tot plain"><b>${num(groups.length)}묶음</b><span>같은 내용의 파일 모음</span></div>
    <div class="tot" style="background:var(--l0b);color:var(--l0)"><b>${size(d.wasted || 0)}</b><span>하나씩만 남기면 확보되는 공간</span></div>`));
  if (!groups.length) { body.append(el("p", "empty-msg", "중복 파일이 없습니다.")); return; }
  body.append(el("p", "notice", "묶음마다 <b>하나는 반드시 남겨야</b> 합니다. '남김' 표시는 다운로드·임시 폴더가 아닌 곳의 가장 오래된 파일을 추천한 것입니다."));
  const all = [];
  groups.forEach(g => {
    const box = el("div", "dgroup", `<header><b>${size(g.size)}</b><span class="lbl">× ${g.files.length}개</span><span class="w">정리하면 ${size(g.wasted)} 확보</span></header>`);
    g.files.forEach(f => {
      f._ck = !f.keep && f.del.allowed; f._g = g; all.push(f);
      const row = el("div", "drow", `<input type="checkbox" ${f._ck ? "checked" : ""} ${f.del.allowed ? "" : "disabled"} title="${esc(f.del.allowed ? "지울 파일로 선택" : f.del.reason)}">
        <div style="min-width:0"><div class="dn">${esc(f.name)}${f.keep ? '<span class="tag keep">남김 추천</span>' : ""}</div><div class="dp" title="${esc(f.dir)}">${esc(f.dir)}</div></div>
        <span class="date">${fmtDate(f.mod)}</span><span>${pill(f.level)}</span>`);
      const ck = row.querySelector("input");
      ck.onclick = e => e.stopPropagation();
      ck.onchange = () => {
        f._ck = ck.checked;
        if (g.files.every(x => x._ck)) { f._ck = false; ck.checked = false; toast("묶음마다 하나는 남겨야 합니다."); }
        upd();
      };
      row.onclick = () => { selectRow(row); showFile(f.id); };
      row.ondblclick = () => openItem({file: f.id});
      box.append(row);
    });
    body.append(box);
  });
  const bar = el("div", "bulkbar", `<div class="info"></div><button class="btn sm" data-a="rec">추천대로 선택</button><button class="btn sm" data-a="none">선택 해제</button><button class="btn sm delete" data-a="go">선택한 파일 휴지통으로</button>`);
  const upd = () => {
    const sel = all.filter(f => f._ck);
    bar.querySelector(".info").innerHTML = sel.length ? `<b>${sel.length}개</b> 선택 · 약 <b>${size(sel.reduce((a, f) => a + f.size, 0))}</b>` : "지울 파일을 체크하세요";
    bar.querySelector('[data-a="go"]').disabled = !sel.length;
  };
  const sync = () => body.querySelectorAll(".drow input").forEach((c, i) => c.checked = all[i]._ck);
  bar.querySelector('[data-a="rec"]').onclick = () => { all.forEach(f => f._ck = !f.keep && f.del.allowed); sync(); upd(); };
  bar.querySelector('[data-a="none"]').onclick = () => { all.forEach(f => f._ck = false); sync(); upd(); };
  bar.querySelector('[data-a="go"]').onclick = () => {
    const sel = all.filter(f => f._ck);
    if (groups.some(g => g.files.every(f => f._ck))) { toast("묶음마다 하나는 남겨야 합니다."); return; }
    confirmDelete(sel.map(fileItem), "중복 파일");
  };
  upd();
  body.append(bar);
};

// ---------- 남은 찌꺼기 ----------
VIEWS.left = async body => {
  body.innerHTML = loading();
  let d;
  try { d = cache.left || (cache.left = await api("leftovers")); } catch (e) { body.innerHTML = `<p class="empty-msg">${esc(e.message)}</p>`; return; }
  if (d.unsupported) { body.innerHTML = `<p class="empty-msg">이 운영체제에서는 지원하지 않습니다.</p>`; return; }
  body.innerHTML = "";
  body.append(el("div", "totals", `<div class="tot plain"><b>${num(d.rows.length)}곳</b><span>설치 프로그램 ${num(d.programs)}개와 대조</span></div>
    <div class="tot" style="background:var(--l1b);color:var(--l1)"><b>${size(d.total)}</b><span>찌꺼기로 추정되는 용량</span></div>`));
  if (d.missing && d.missing.length) body.append(el("p", "notice", `다음 위치는 이번 분석 범위 밖이라 확인하지 못했습니다. 드라이브 전체를 분석하면 함께 확인합니다.<br>${d.missing.map(esc).join("<br>")}`));
  body.append(el("p", "notice", "이름으로 추정한 결과라 틀릴 수 있습니다. 폴더를 열어 확인한 뒤 지우세요. 지운 뒤에도 '정리 기록'에서 되돌릴 수 있습니다."));
  if (!d.rows.length) { body.append(el("p", "empty-msg", "찌꺼기로 보이는 폴더가 없습니다.")); return; }
  let bar;
  const t = makeTable([
    {t: "크기", w: "86px", right: true, f: r => `<b>${size(r.size)}</b>`, sort: r => r.size},
    {t: "폴더 이름", w: "22%", f: r => esc(r.name), title: r => r.name, sort: r => r.name.toLowerCase(), dir: 1},
    {t: "위치 구분", w: "150px", f: r => esc(r.area), sort: r => r.area},
    {t: "최근 수정", w: "100px", f: r => `<span class="date" title="${fmtDate(r.mod)}">${rel(r.mod)}</span>`, sort: r => r.mod, dir: 1},
    {t: "위치", w: "auto", cls: "path", f: r => esc(r.path), title: r => r.path},
  ], d.rows.map(r => Object.assign({}, r)), {
    check: r => ({ok: r.del && r.del.allowed, on: false, title: r.del && !r.del.allowed ? r.del.reason : ""}),
    onCheck: () => bar.update(), onSel: r => showNode(r.id), onOpen: r => openItem({id: r.id}),
  });
  bar = bulkBar(t, nodeItem, {source: "남은 찌꺼기"});
  body.append(t.el, bar.el);
};

// ---------- 설치된 프로그램 ----------
VIEWS.prog = async body => {
  const q = el("input", "search"); q.placeholder = "이름·게시자 검색"; q.value = cache.progQ || "";
  const refresh = el("button", "btn sm", "새로 고침");
  refresh.onclick = () => { cache.prog = null; loadProg(true); };
  $("#vtools").innerHTML = ""; $("#vtools").append(q, refresh);
  const loadProg = async force => {
    body.innerHTML = loading();
    let d;
    try { d = (!force && cache.prog) || (cache.prog = await api("programs" + (force ? "?refresh=1" : ""))); }
    catch (e) { body.innerHTML = `<p class="empty-msg">${esc(e.message)}</p>`; return; }
    if (d.unsupported) { body.innerHTML = `<p class="empty-msg">${esc(d.note)}</p>`; return; }
    const draw = () => {
      const k = q.value.trim().toLowerCase();
      const list = d.programs.filter(p => !k || (p.name + " " + (p.publisher || "")).toLowerCase().includes(k));
      body.innerHTML = "";
      body.append(el("div", "totals", `<div class="tot plain"><b>${num(d.programs.length)}개</b><span>설치된 프로그램</span></div>
        <div class="tot plain"><b>${size(d.total)}</b><span>합계${d.scanned ? "" : " (분석 전: 설치 정보 기준)"}</span></div>`));
      if (d.note) body.append(el("p", "notice", esc(d.note)));
      const t = makeTable([
        {t: "이름", w: "30%", f: p => `<b>${esc(p.name)}</b>${p.version ? ` <span class="lbl">${esc(p.version)}</span>` : ""}`, title: p => p.name, sort: p => p.name.toLowerCase(), dir: 1},
        {t: "크기", w: "90px", right: true, f: p => p.size ? size(p.size) : "-", sort: p => p.size, title: p => p.sizeFrom || ""},
        {t: "최근 사용", w: "110px", f: p => p.lastUsed ? `<span class="date" title="${fmtDate(p.lastUsed)} (${p.usedKind === "실행" ? "마지막 실행" : "폴더 최근 변경"})">${rel(p.lastUsed)}${p.usedKind === "변경" ? "*" : ""}</span>` : "-", sort: p => p.lastUsed || 0, dir: 1},
        {t: "설치일", w: "100px", f: p => `<span class="date">${p.installDate ? p.installDate.replace(/-/g, ".") : "-"}</span>`, sort: p => p.installDate || ""},
        {t: "게시자", w: "auto", f: p => esc(p.publisher || ""), title: p => p.publisher || "", sort: p => (p.publisher || "").toLowerCase(), dir: 1},
      ], list, {onSel: p => showProgram(p), onOpen: p => p.location && openItem({path: p.location})});
      body.append(t.el);
      if (list.some(p => p.usedKind === "변경")) body.append(el("p", "notice", "* 표시는 마지막 실행일 대신 설치 폴더가 마지막으로 바뀐 날짜입니다."));
    };
    q.oninput = () => { cache.progQ = q.value; draw(); };
    draw();
  };
  await loadProg(false);
};

// ---------- 시스템 정리 도구 ----------
VIEWS.tools = async body => {
  body.innerHTML = loading();
  const d = await api("tools");
  body.innerHTML = "";
  const box = el("div", "cards");
  d.tools.forEach(t => {
    const c = el("div", "tcard", `<div class="tx"><h3>${esc(t.title)}${t.admin ? '<span class="badge">관리자 권한</span>' : ""}</h3><p>${esc(t.desc)}</p>
      ${t.status ? `<div class="st">${esc(t.status)}</div>` : ""}${t.hint ? `<code>${esc(t.hint)}</code>` : ""}</div>`);
    if (t.button) {
      const b = el("button", "btn sm " + (t.danger ? "delete" : ""), esc(t.button));
      b.disabled = !!t.disabled;
      b.onclick = () => runTool(t);
      c.append(b);
    } else if (t.hint) {
      const b = el("button", "btn sm", "명령 복사");
      b.onclick = () => copyText(t.hint);
      c.append(b);
    }
    box.append(c);
  });
  body.append(box);
};
async function runTool(t) {
  const go = async () => {
    try { const r = await api("tool", {id: t.id}); toast(r.message, 4000); }
    catch (e) { toast(e.message, 4000); }
    setTimeout(() => { if (view === "tools") render(); if (view === "history") render(); }, 1500);
    if (t.id === "hibernate_off" || t.id === "hibernate_on") setTimeout(() => { if (view === "tools") render(); }, 6000);
  };
  if (!t.confirm) return go();
  modal(`<header><h2>${esc(t.title)}</h2><p class="msub">${esc(t.confirm)}</p></header>
    <footer><button class="btn" id="mCancel">취소</button><button class="btn ${t.danger ? "delete" : "primary"}" id="mGo">${esc(t.button)}</button></footer>`);
  $("#mCancel").onclick = closeModal;
  $("#mGo").onclick = () => { closeModal(); go(); };
}

// ---------- 정리 기록 ----------
VIEWS.history = async body => {
  body.innerHTML = loading();
  const acts = await api("history");
  body.innerHTML = "";
  if (!acts.length) { body.innerHTML = `<div class="emptyv"><div class="welcome"><h2>아직 정리한 기록이 없습니다</h2><p>이 앱에서 휴지통으로 보낸 항목이 여기에 남습니다. 휴지통을 비우기 전까지는 원래 자리로 되돌릴 수 있습니다.</p></div></div>`; return; }
  const box = el("div", "cards");
  acts.forEach(a => {
    const restorable = a.items.some(i => i.inTrash > 0);
    const c = el("div", "hact", `<header><span class="when">${fmtDateTime(a.time)}</span><span class="src">${esc(a.source)} · ${a.items.length}개</span><span class="fr">${size(a.freed)}</span></header>`);
    if (restorable) {
      const b = el("button", "btn xs", "모두 되돌리기");
      b.onclick = () => restore(a, null);
      c.querySelector("header").append(b);
    }
    a.items.forEach(it => {
      let st;
      if (it.inTrash > 0) st = `<span class="st-ok">휴지통에 있음${it.total > 1 ? ` (${num(it.inTrash)}/${num(it.total)})` : ""}</span>`;
      else if (it.restoredAt) st = `<span class="st-back">되돌림 · ${fmtDate(it.restoredAt)}</span>`;
      else st = `<span class="st-gone">휴지통에서 비워짐</span>`;
      const mode = it.mode === "contents" ? `안의 항목 ${num(it.total)}개` : it.mode === "file" ? "파일" : it.mode === "app" ? "앱" : "폴더";
      const row = el("div", "hitem", `<div class="hn"><div>${esc(it.name)} <span class="lbl">${mode}</span></div><div class="hp" title="${esc(it.path)}">${esc(it.path)}</div></div>
        <div class="num">${size(it.freed)}</div><div class="hs">${st}</div><div></div>`);
      if (it.inTrash > 0) {
        const b = el("button", "btn xs", "되돌리기");
        b.onclick = () => restore(a, it);
        row.lastChild.append(b);
      }
      c.append(row);
    });
    box.append(c);
  });
  body.append(box);
};
function restore(a, it) {
  const items = it ? [it] : a.items.filter(i => i.inTrash > 0);
  modal(`<header><h2>원래 자리로 되돌릴까요?</h2><p class="msub">${items.length === 1 ? esc(items[0].name) : items.length + "개 항목"}을(를) 휴지통에서 원래 위치로 옮깁니다.</p></header>
    <div class="body"><div class="mlist">${items.map(i => `<div><div class="t"><span class="n">${esc(i.name)}</span><span class="z">${size(i.freed)}</span></div><div class="pp">${esc(i.path)}</div></div>`).join("")}</div>
    <ul class="mnote"><li>원래 위치에 같은 이름의 파일이 새로 생겼다면 그 항목은 건너뜁니다.</li></ul></div>
    <footer><button class="btn" id="mCancel">취소</button><button class="btn primary" id="mGo">되돌리기</button></footer>`);
  $("#mCancel").onclick = closeModal;
  $("#mGo").onclick = async () => {
    $("#mGo").disabled = true;
    try {
      const r = await api("restore", {action: a.id, items: it ? [it.index] : []});
      closeModal();
      if (r.failed) {
        modal(`<header><h2>일부를 되돌리지 못했습니다</h2><p class="msub">${num(r.restored)}개 되돌림 · ${num(r.failed)}개 실패</p></header>
          <div class="body"><ul class="mnote">${(r.errors || []).map(e => `<li>${esc(e)}</li>`).join("")}</ul></div><footer><button class="btn primary" id="mOk">확인</button></footer>`);
        $("#mOk").onclick = closeModal;
      } else toast(`${num(r.restored)}개 항목을 원래 자리로 되돌렸습니다.`);
      if (r.refreshed) await refreshAfterChange();
      render();
    } catch (e) { closeModal(); toast(e.message); }
  };
}

// ---------- 설정 ----------
VIEWS.settings = async body => {
  SET = await api("settings");
  const tray = INFO.trayAvailable;
  body.innerHTML = "";
  const box = el("div", "cards");
  const sec1 = el("div", "setsec", `<h3>화면</h3><div class="setrow"><div class="tx"><b>테마</b><span>'시스템'은 Windows·macOS의 밝은/어두운 모드 설정을 그대로 따릅니다.</span></div>
    <div class="seg" id="theme">${[["system", "시스템"], ["light", "밝게"], ["dark", "어둡게"]].map(([v, t]) => `<button data-v="${v}" class="${SET.theme === v ? "on" : ""}">${t}</button>`).join("")}</div></div>`);
  const sw = (id, on, dis) => `<label class="switch"><input type="checkbox" id="${id}" ${on ? "checked" : ""} ${dis ? "disabled" : ""}><span></span></label>`;
  const sec2 = el("div", "setsec", `<h3>트레이 상주${tray ? "" : " <span class=\"lbl\">(Windows 전용)</span>"}</h3>
    <div class="setrow ${tray ? "" : "off"}"><div class="tx"><b>창을 닫아도 트레이에 남기</b><span>작업 표시줄 오른쪽 알림 영역에 아이콘으로 남아, 다시 열면 분석 결과가 그대로 있습니다. 아이콘을 오른쪽 클릭해 완전히 종료할 수 있습니다.</span></div>${sw("sTray", SET.tray, !tray)}</div>
    <div class="setrow ${tray && SET.tray ? "" : "off"}"><div class="tx"><b>컴퓨터를 켜면 트레이로 시작</b><span>로그인할 때 창 없이 트레이 아이콘으로 실행됩니다.</span></div>${sw("sAuto", SET.autostart, !(tray && SET.tray))}</div>
    <div class="setrow ${tray && SET.tray ? "" : "off"}"><div class="tx"><b>디스크가 차면 알림</b><span>트레이에 있는 동안 30분마다 확인해, 드라이브가 정한 비율 이상 차면 하루 한 번 알려 줍니다.</span></div>
      <select class="sel" id="sPct" ${tray && SET.tray ? "" : "disabled"}>${[80, 85, 90, 95].map(v => `<option value="${v}" ${SET.alertPercent == v ? "selected" : ""}>${v}% 이상</option>`).join("")}</select>${sw("sAlert", SET.alert, !(tray && SET.tray))}</div>`);
  const sec3 = el("div", "setsec", `<h3>정보</h3><div class="setrow"><div class="tx"><b>디스크 정리 도우미 ${esc(INFO.version)}</b><span>파일은 휴지통으로만 옮기며, 정리 기록에서 되돌릴 수 있습니다. 분석 결과와 기록은 이 컴퓨터에만 저장됩니다.</span></div></div>`);
  box.append(sec1, sec2, sec3);
  body.append(box);
  const save = async patch => {
    try {
      const r = await api("settings", Object.assign({}, SET, patch));
      SET = r.settings; applyTheme(SET.theme);
      if (r.warn) toast(r.warn, 4000);
      render();
    } catch (e) { toast(e.message); }
  };
  sec1.querySelectorAll("#theme button").forEach(b => b.onclick = () => { applyTheme(b.dataset.v); save({theme: b.dataset.v}); });
  if (tray) {
    $("#sTray").onchange = e => save({tray: e.target.checked, autostart: e.target.checked ? SET.autostart : false});
    $("#sAuto").onchange = e => save({autostart: e.target.checked});
    $("#sAlert").onchange = e => save({alert: e.target.checked});
    $("#sPct").onchange = e => save({alertPercent: +e.target.value});
  }
};

// ============================================================================
// 오른쪽 상세
// ============================================================================
function setSelected(sel) {
  selected = sel;
  $("#open").disabled = $("#copy").disabled = !sel || !sel.path;
  $("#open").textContent = sel && sel.file != null ? "파일 위치 열기" : "폴더 열기";
}
async function openItem(sel) { try { await api("open", sel); } catch (e) { toast(e.message); } }
$("#open").onclick = () => {
  if (!selected) return;
  if (selected.file != null) openItem({file: selected.file});
  else if (selected.id != null) openItem({id: selected.id});
  else if (selected.path) openItem({path: selected.path});
};
async function copyText(s) {
  try { await navigator.clipboard.writeText(s); }
  catch { const t = el("textarea"); t.value = s; document.body.append(t); t.select(); document.execCommand("copy"); t.remove(); }
  toast("복사했습니다");
}
$("#copy").onclick = () => selected && copyText(selected.path);
$("#sumBtn").onclick = () => renderSummary();

function verdictHTML(j) {
  const l = LV[j.level];
  let basis = "";
  if (j.source === "rule") basis = "알려진 폴더 목록과 일치합니다.";
  else if (j.source === "guess") basis = "알려진 폴더 목록에 없어서, 안에 든 파일 종류로 추정했습니다.";
  else if (j.source === "file") basis = "파일 이름·종류로 판단했습니다.";
  else if (j.source === "inherit") basis = j.originPath ? `상위 폴더 <b>${esc(j.originName)}</b>의 판단을 따릅니다.<br><code>${esc(j.originPath)}</code>` : "들어 있는 폴더 기준으로 판단했습니다.";
  return `<div class="verdict" style="background:${l.b}"><div class="vl"><span class="big" style="color:${l.c}">${l.name}</span><span class="vk">${esc(j.kind)}</span></div><div class="basis">${basis}</div></div>
    <div class="sec"><h3>무엇인가요?</h3><p>${esc(j.desc)}</p></div>
    <div class="sec"><h3>지워도 되나요? 어떻게 하나요?</h3><p class="advice" style="border-color:${l.c}">${esc(j.advice)}</p></div>`;
}
const MODE_TXT = {contents: "안의 내용만 비움", folder: "폴더째 휴지통으로", file: "파일을 휴지통으로"};
function delSection(del) {
  if (!del) return "";
  if (!del.allowed) return `<div class="sec"><h3>이 앱에서 지우기</h3><div class="blocked">${esc(del.reason)}</div></div>`;
  const label = del.mode === "contents" ? "안의 내용을 휴지통으로 비우기" : del.mode === "file" ? "파일을 휴지통으로 보내기" : "폴더를 휴지통으로 보내기";
  const sub = del.mode === "contents" ? "폴더는 그대로 두고 안의 내용만 휴지통으로 옮깁니다. '정리 기록'에서 되돌릴 수 있습니다." : "휴지통으로 옮기며 '정리 기록'에서 되돌릴 수 있습니다.";
  return `<div class="sec delsec"><h3>이 앱에서 지우기</h3>${del.note ? `<div class="warnbox" style="margin:0 0 10px"><b>함께 지워짐</b> ${esc(del.note.replace(/^안에 함께 들어 있는 항목: /, ""))}</div>` : ""}<button class="btn delete" id="delBtn">${label}</button><p class="note">${sub}</p></div>`;
}
async function showNode(id, own) {
  let d;
  try { d = await api(`node?id=${id}${own ? "&own=1" : ""}`); } catch (e) { toast(e.message); return; }
  setSelected({id, path: d.path});
  let h = `<h2>${esc((d.isRoot ? d.path : d.name) + (own ? " (바로 있는 파일)" : ""))}</h2><div class="path">${esc(d.path)}</div>
    <div class="stats"><div class="stat"><b>${size(d.size)}</b><span>크기 · 전체의 ${pct(d.pct)}</span></div>
    <div class="stat"><b>${num(d.files)}</b><span>파일${own ? "" : " · 폴더 " + num(d.dirs)}</span></div>
    <div class="stat"><b>${d.mod ? fmtDate(d.mod) : "-"}</b><span>최근 수정 ${d.mod ? "· " + rel(d.mod) : ""}</span></div></div>`;
  h += verdictHTML(d.judg);
  if (d.comp && d.comp.length && !own) {
    h += `<div class="sec"><h3>파일 구성</h3><div class="comp">` + d.comp.map(c =>
      `<span>${esc(c.name)}</span><div class="rb"><i style="width:${(c.ratio * 100).toFixed(1)}%;background:var(--ink2)"></i></div><span class="v">${pct(c.ratio)}</span><span class="v">${size(c.size)}</span>`).join("") + `</div></div>`;
  }
  if (d.kids && d.kids.length) h += `<div class="sec"><h3>가장 큰 하위 폴더</h3><div class="kids">` + d.kids.map(k => `<div data-id="${k.id}"><span class="ks">${size(k.size)}</span><span class="kn">${esc(k.name)}</span>${pill(k.level)}</div>`).join("") + `</div></div>`;
  h += delSection(d.del);
  if (d.errs) h += `<p class="note">접근하지 못한 항목 ${num(d.errs)}개가 있어 실제 크기는 더 클 수 있습니다.${INFO.canElevate ? " 위쪽의 [관리자 권한으로 다시 실행]을 쓰면 더 정확해집니다." : ""}</p>`;
  const det = $("#detail"); det.innerHTML = h; det.scrollTop = 0;
  det.querySelectorAll(".kids div").forEach(k => k.onclick = () => showNode(+k.dataset.id));
  const b = $("#delBtn");
  if (b) b.onclick = () => confirmDelete([{id, name: d.name, path: d.path, size: d.size, level: d.judg.level, kind: d.judg.kind, advice: d.judg.advice, mode: d.del.mode, strong: d.del.strong, note: d.del.note}]);
}
async function showFile(id) {
  let d;
  try { d = await api("file?id=" + id); } catch (e) { toast(e.message); return; }
  setSelected({file: id, path: d.path});
  const det = $("#detail");
  det.innerHTML = `<h2>${esc(d.name)}</h2><div class="path">${esc(d.path)}</div>
    <div class="stats"><div class="stat"><b>${size(d.size)}</b><span>크기 · 전체의 ${pct(d.pct)}</span></div>
    <div class="stat"><b>${fmtDate(d.used)}</b><span>마지막 사용 · ${rel(d.used)}</span></div>
    <div class="stat"><b>${esc(d.cat)}</b><span>.${esc(d.ext || "확장자 없음")} · 수정 ${fmtDate(d.mod)}</span></div></div>` + verdictHTML(d.judg) + delSection(d.del);
  det.scrollTop = 0;
  const b = $("#delBtn");
  if (b) b.onclick = () => confirmDelete([{file: id, name: d.name, path: d.path, size: d.size, level: d.judg.level, kind: d.judg.kind, advice: d.judg.advice, mode: "file", strong: d.del.strong}]);
}
function showProgram(p) {
  setSelected(p.location ? {path: p.location} : null);
  const det = $("#detail");
  const used = p.lastUsed ? `${fmtDate(p.lastUsed)}` : "-";
  det.innerHTML = `<h2>${esc(p.name)}</h2>${p.location ? `<div class="path">${esc(p.location)}</div>` : `<p class="note">설치 위치 정보가 없습니다.</p>`}
    <div class="stats"><div class="stat"><b>${p.size ? size(p.size) : "-"}</b><span>크기${p.sizeFrom ? " · " + esc(p.sizeFrom) : ""}</span></div>
    <div class="stat"><b>${used}</b><span>${p.usedKind === "실행" ? "마지막 실행" : p.usedKind === "변경" ? "폴더 최근 변경" : "최근 사용"}${p.lastUsed ? " · " + rel(p.lastUsed) : ""}</span></div>
    <div class="stat"><b>${p.installDate ? p.installDate.replace(/-/g, ".") : "-"}</b><span>설치일</span></div></div>
    <div class="sec"><h3>정보</h3><p>${p.publisher ? "게시자: " + esc(p.publisher) + "<br>" : ""}${p.version ? "버전: " + esc(p.version) : ""}</p></div>
    <div class="sec delsec"><h3>제거</h3>${p.canRemove ? `<button class="btn delete" id="unBtn">${p.kind === "app" ? "앱을 휴지통으로 보내기" : "이 프로그램 제거"}</button>
      <p class="note">${p.kind === "app" ? "앱을 휴지통으로 옮깁니다. '정리 기록'에서 되돌릴 수 있습니다." : "프로그램이 제공하는 제거 도구를 실행합니다. 제거 창의 안내를 따라 주세요."}</p>` : `<div class="blocked">${esc(p.removeNote || "제거할 수 없습니다.")}</div>`}</div>`;
  det.scrollTop = 0;
  const b = $("#unBtn");
  if (b) b.onclick = () => uninstall(p);
}
function uninstall(p) {
  modal(`<header><h2>${esc(p.name)}을(를) 제거할까요?</h2><p class="msub">${p.kind === "app" ? "앱을 휴지통으로 옮깁니다. 앱이 만든 설정 파일은 남을 수 있으며, 나중에 '남은 찌꺼기'에서 확인할 수 있습니다." : "이 프로그램의 제거 도구를 엽니다. 관리자 권한 확인 창이 뜰 수 있습니다."}</p></header>
    <footer><button class="btn" id="mCancel">취소</button><button class="btn delete" id="mGo">제거</button></footer>`);
  $("#mCancel").onclick = closeModal;
  $("#mGo").onclick = async () => {
    $("#mGo").disabled = true;
    try {
      const r = await api("uninstall", {id: p.id});
      closeModal(); toast(r.message, 5000);
      cache.prog = null;
      if (r.removed) { await refreshAfterChange(); }
      if (view === "prog") render();
    } catch (e) { closeModal(); toast(e.message, 4000); }
  };
}
function levelGuide() { return `<h3>판단 표시</h3>` + LV.map(l => `<div class="lv"><span class="pill" style="color:${l.c};background:${l.b}">${l.name}</span><span>${l.help}</span></div>`).join(""); }
function welcomeEl() {
  return el("div", "emptyv", `<div class="welcome"><h2>내 디스크, 어디가 꽉 찼을까요?</h2>
    <p>폴더별 용량을 재고, 각 폴더가 무엇인지와 지워도 되는지를 알려 드립니다.</p>
    <div class="steps">
      <div class="step"><b>1</b><div><strong>분석할 위치 고르기</strong><br>드라이브 전체(C: 등)나 내 사용자 폴더를 고르세요.</div></div>
      <div class="step"><b>2</b><div><strong>[분석 시작] 누르기</strong><br>드라이브 전체는 몇 분 걸릴 수 있습니다.</div></div>
      <div class="step"><b>3</b><div><strong>왼쪽 메뉴에서 보고 싶은 화면 고르기</strong><br>항목을 누르면 오른쪽에 무엇인지, 지우는 방법이 나옵니다.</div></div>
    </div><p class="lbl" style="margin-top:14px">'설치된 프로그램', '시스템 정리 도구', '정리 기록', '설정'은 분석하지 않아도 쓸 수 있습니다.</p></div>`);
}
function showWelcomeDetail() {
  $("#detail").innerHTML = `<div class="guide"><h3 style="margin-top:0">지운 파일은 되돌릴 수 있습니다</h3>
    <p>이 앱은 파일을 휴지통으로만 옮기고, 무엇을 옮겼는지 '정리 기록'에 남깁니다. 휴지통을 비우기 전까지는 원래 자리로 되돌릴 수 있습니다.</p>${levelGuide()}</div>`;
}
function renderSummary() {
  const s = summary; if (!s) return;
  setSelected(null);
  document.querySelectorAll(".sel").forEach(x => x.classList.remove("sel"));
  const det = $("#detail");
  const prev = s.prev ? (() => { const dlt = s.root.size - s.prev.size; return `<div class="change-box">지난 분석(${fmtDate(s.prev.time)}, ${rel(s.prev.time)})보다 <b class="${dlt > 0 ? "plus" : dlt < 0 ? "minus" : ""}">${signed(dlt)}</b> <a href="#" id="toChange">자세히 보기</a></div>`; })() : "";
  det.innerHTML = `<h2>분석 결과 요약${s.stopped ? " (중지됨, 일부만 분석)" : ""}</h2><div class="path">${esc(s.root.path)}</div>
    <div class="stats"><div class="stat"><b>${size(s.root.size)}</b><span>전체 용량</span></div>
    <div class="stat"><b>${num(s.files)}</b><span>파일</span></div><div class="stat"><b>${dur(s.elapsed)}</b><span>걸린 시간</span></div></div>${prev}
    <div class="sec"><h3>정리하면 확보할 수 있는 공간</h3><div class="sumtot">
      <div style="background:var(--l0b)"><b style="color:var(--l0)">${size(s.safe)}</b><span>바로 지워도 되는 곳 (캐시, 임시 파일 등)</span></div>
      <div style="background:var(--l1b)"><b style="color:var(--l1)">${size(s.caution)}</b><span>확인 후 정리할 곳 (게임, 백업, 개발 도구 등)</span></div>
      <div style="background:var(--l3b)"><b style="color:var(--l3)">${size(s.personal)}</b><span>내 파일 중 정리하기 좋은 곳 (다운로드 등)</span></div>
    </div></div>
    <div class="sec"><h3>용량이 몰려 있는 곳 TOP 5</h3><div class="hotl">${s.hot.map(r =>
      `<div data-id="${r.id}"><div class="hr"><span class="hs">${size(r.size)}</span>${pill(r.level)}<span>${esc(r.kind)}</span></div><div class="hp">${esc(r.path)}</div></div>`).join("")}</div></div>
    <div class="sec"><h3>바로 아래 단계에서 큰 폴더</h3><div class="kids">${s.top.map(k =>
      `<div data-id="${k.id}"><span class="ks">${size(k.size)}</span><span class="kn">${esc(k.name)}</span>${pill(k.level)}</div>`).join("")}</div></div>
    ${s.errors ? `<p class="note">접근하지 못한 항목 ${num(s.errors)}개 (권한이 필요한 시스템 폴더 등).${INFO.canElevate ? " [관리자 권한으로 다시 실행]을 쓰면 더 정확해집니다." : ""}</p>` : ""}`;
  det.scrollTop = 0;
  det.querySelectorAll("[data-id]").forEach(k => k.onclick = () => showNode(+k.dataset.id));
  const tc = $("#toChange"); if (tc) tc.onclick = e => { e.preventDefault(); setView("change"); };
}

// ============================================================================
// 휴지통으로 보내기
// ============================================================================
function modal(html) { $("#modalBox").innerHTML = html; $("#modal").classList.remove("hidden"); }
function closeModal() { $("#modal").classList.add("hidden"); $("#modalBox").innerHTML = ""; }
$("#modal").addEventListener("click", e => { if (e.target.id === "modal" && !$("#modal")._busy) closeModal(); });
addEventListener("keydown", e => { if (e.key === "Escape" && !$("#modal")._busy && !$("#modal").classList.contains("hidden")) closeModal(); });

function confirmDelete(items, source) {
  const tot = items.reduce((a, i) => a + (i.size || 0), 0);
  const strong = items.some(i => i.strong);
  const hasContents = items.some(i => i.mode === "contents");
  const one = items.length === 1 ? items[0] : null;
  const list = items.map(i => `<div><div class="t">${pill(i.level)}<span class="n" title="${esc(i.name)}">${esc(i.name)}</span><span class="z">${size(i.size)}</span></div>
      <div class="md">${esc(i.kind || "")} · ${MODE_TXT[i.mode] || ""}</div><div class="pp">${esc(i.path)}</div>${i.note ? `<div class="er">${esc(i.note)}</div>` : ""}</div>`).join("");
  const notes = [
    `<li>휴지통으로 옮기며, <b>'정리 기록'에서 언제든 되돌릴 수 있습니다</b> (휴지통을 비우기 전까지).</li>`,
    `<li>실제 디스크 공간은 <b>휴지통을 비워야</b> 확보됩니다. '시스템 정리 도구'에서 비울 수 있습니다.</li>`,
    hasContents ? `<li>임시·캐시 폴더는 폴더는 남기고 안의 내용만 비웁니다. 관련 프로그램을 먼저 종료하면 더 많이 지워집니다.</li>` : "",
    INFO.os === "windows" ? `<li>휴지통보다 큰 항목은 Windows가 영구 삭제할지 한 번 더 묻습니다.</li>` : "",
  ].join("");
  modal(`<header><h2>${one ? "휴지통으로 보낼까요?" : `${items.length}개 항목을 휴지통으로 보낼까요?`}</h2><p class="msub">약 <b>${size(tot)}</b>를 정리합니다.</p></header>
    <div class="body"><div class="mlist">${list}</div>
      ${one && one.advice && one.strong ? `<div class="warnbox"><b>안내</b> ${esc(one.advice)}</div>` : ""}
      ${strong && !one ? `<div class="warnbox"><b>확인 필요</b> '삭제 가능'이 아닌 항목이 포함되어 있습니다. 각 항목을 확인했는지 다시 한 번 살펴보세요.</div>` : ""}
      <ul class="mnote">${notes}</ul>
      ${strong ? `<label class="ack"><input type="checkbox" id="ack"> 내용을 직접 확인했고, 지워도 된다는 것을 이해했습니다.</label>` : ""}</div>
    <footer><button class="btn" id="mCancel">취소</button><button class="btn delete" id="mGo" ${strong ? "disabled" : ""}>휴지통으로 보내기</button></footer>`);
  $("#mCancel").onclick = closeModal;
  if (strong) $("#ack").onchange = e => $("#mGo").disabled = !e.target.checked;
  $("#mGo").onclick = () => runDelete(items, source);
}
async function runDelete(items, source) {
  const m = $("#modal"); m._busy = true;
  $("#modalBox").innerHTML = `<header><h2>정리하는 중…</h2><p class="msub">항목이 많으면 시간이 조금 걸립니다. 창을 닫지 마세요.</p></header><div class="body"><div class="pbar" style="margin:10px 0 18px"><i></i></div></div>`;
  let res;
  try {
    res = await api("delete", {ids: items.filter(i => i.id != null).map(i => i.id), files: items.filter(i => i.file != null).map(i => i.file), source: source || "정리"});
  } catch (e) {
    m._busy = false;
    $("#modalBox").innerHTML = `<header><h2>정리하지 못했습니다</h2><p class="msub">${esc(e.message)}</p></header><footer><button class="btn" id="mOk">확인</button></footer>`;
    $("#mOk").onclick = closeModal; return;
  }
  m._busy = false;
  const bad = res.results.filter(r => !r.ok);
  const list = res.results.map(r => `<div><div class="t"><span class="n">${esc(r.name)}</span><span class="z">${size(r.freed)}</span></div>
      ${r.ok ? `<div class="okk">휴지통으로 옮김</div>` : `<div class="er">${r.partial ? "일부만 정리됨 · " : ""}${esc(r.error || "지우지 못했습니다")}</div>`}</div>`).join("");
  $("#modalBox").innerHTML = `<header><h2>${bad.length ? (res.freed > 0 ? "일부를 정리했습니다" : "정리하지 못했습니다") : "정리했습니다"}</h2>
      <div class="bigfree">${size(res.freed)}</div><p class="msub">를 휴지통으로 옮겼습니다. <b>휴지통을 비우면</b> 이만큼 디스크 공간이 생깁니다. 마음이 바뀌면 '정리 기록'에서 되돌릴 수 있습니다.</p></header>
    <div class="body"><div class="mlist">${list}</div></div>
    <footer><button class="btn" id="mHist">정리 기록 보기</button><button class="btn primary" id="mOk">확인</button></footer>`;
  $("#mOk").onclick = closeModal;
  $("#mHist").onclick = () => { closeModal(); setView("history"); };
  await refreshAfterChange();
}
async function refreshAfterChange() {
  try { summary = await api("summary"); } catch { return; }
  const keep = {snaps: cache.snaps, progQ: cache.progQ};
  const ids = openIds();
  cache = keep;
  buildTree(ids);
  updateNav();
  updateDisk();
  if (view !== "tree") render(); else { $("#view").innerHTML = ""; $("#view").append(cache.tree); }
  const sel = selected;
  if (sel && sel.id != null) { try { await api("node?id=" + sel.id); showNode(sel.id); return; } catch {} }
  renderSummary();
}

init();
