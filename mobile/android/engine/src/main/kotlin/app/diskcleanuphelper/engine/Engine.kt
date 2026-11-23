package app.diskcleanuphelper.engine

import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import java.io.File
import java.util.concurrent.locks.ReentrantReadWriteLock
import kotlin.concurrent.read
import kotlin.concurrent.thread
import kotlin.concurrent.write

/**
 * 화면(웹 UI)에서 부르는 기능 모음.
 * callJson("메서드", "{인자 JSON}") → "{"ok":true,"data":...}" 또는 {"ok":false,"error":...}
 */
class Engine(val platform: Platform) {
    private val settings = SettingsStore(File(platform.dataDir, "settings.json"))
    val trash = AppTrash(platform.storageRoot)
    private val history = History(File(platform.dataDir, "history.json"), trash)
    private val snapshots = Snapshots(File(platform.dataDir, "snapshots"))

    private val lock = Any()
    @Volatile private var scanner: Scanner? = null
    @Volatile private var clf: Classifier? = null
    @Volatile private var cands: List<Cand>? = null
    @Volatile private var prev: JsonObject? = null
    @Volatile private var dups: DupJob? = null
    private val tree = ReentrantReadWriteLock()
    private var appsCache: List<AppInfo>? = null
    private var appsAt = 0L

    init {
        // 오래된 휴지통 항목 자동 비우기
        val d = settings.s.trashDays
        if (d > 0) runCatching { trash.empty(d * 86_400_000L) }
    }

    fun callJson(method: String, args: String): String {
        val res = try {
            val a = if (args.isBlank()) JsonObject(emptyMap()) else (JSON.parseToJsonElement(args) as? JsonObject ?: JsonObject(emptyMap()))
            obj("ok" to true, "data" to call(method, a))
        } catch (e: ApiError) {
            obj("ok" to false, "status" to e.code, "error" to (e.message ?: "오류"))
        } catch (e: Exception) {
            obj("ok" to false, "status" to 500, "error" to "오류가 발생했습니다: ${e.message ?: e.javaClass.simpleName}")
        }
        return JSON.encodeToString(JsonElement.serializer(), res)
    }

    fun call(m: String, a: JsonObject): Any? = when (m) {
        "info" -> info()
        "settings" -> settings.update(a).toJson()
        "scan" -> scan()
        "stop" -> { scanner?.stop(); obj("ok" to true) }
        "progress" -> progress()
        "summary" -> withTree { s, c -> summary(s, c) }
        "children" -> withTree { s, c -> children(s, c, a.int("id"), a.str("sort", "size")) }
        "node" -> withTree { s, c -> node(s, c, a.int("id"), a.bool("own")) }
        "file" -> withTree { s, c -> file(s, c, a.int("id")) }
        "hotspots" -> withTree { s, c -> hotspots(s.root, 100).map { row(c, it, s.root.size, true) } }
        "candidates" -> withTree { s, c -> candidatesRows(s, c) }
        "files" -> withTree { s, c -> val out = ArrayList<Any>(); s.liveFiles { out.add(fileRow(s, c, it)); out.size < 300 }; out }
        "old" -> withTree { s, c -> old(s, c, a) }
        "dupsStart" -> dupsStart(a)
        "dups" -> dupsView()
        "dupsCancel" -> { dups?.cancelled = true; obj("ok" to true) }
        "snapshots" -> withTree { s, _ -> snapshots.list(s.rootPath).filter { it.long("time") != s.finished / 1000 } }
        "compare" -> withTree { s, c -> compare(s, c, a.long("snap")) }
        "leftovers" -> withTree { s, c -> leftovers(s, c) }
        "delete" -> delete(a)
        "history" -> history.view()
        "restore" -> restore(a)
        "trashInfo" -> obj("size" to trash.size(), "count" to trash.count(), "days" to settings.s.trashDays)
        "emptyTrash" -> { trash.empty(); platform.mediaChanged(listOf(trash.dir.path)); obj("ok" to true) }
        "apps" -> apps(a.bool("refresh"))
        "appAction" -> appAction(a.str("pkg"), a.str("action"))
        "request" -> request(a.str("what"))
        "openFile" -> withTree { s, c ->
            val f = s.fileById(a.int("id")) ?: throw ApiError(404, "파일을 찾을 수 없습니다.")
            platform.openFile(c.path(f.node).trimEnd('/') + "/" + f.name); obj("ok" to true)
        }
        else -> throw ApiError(404, "알 수 없는 요청: $m")
    }

    // ---------------------------------------------------------------------
    // 기본
    // ---------------------------------------------------------------------

    private fun info(): JsonObject {
        val (total, free) = platform.storageStats()
        return obj("version" to platform.versionName, "sdk" to platform.sdk(), "fileAccess" to platform.hasFileAccess(),
            "usageAccess" to platform.hasUsageAccess(), "total" to total, "free" to free, "root" to platform.storageRoot,
            "dark" to platform.isSystemDark(), "settings" to settings.s.toJson(),
            "trash" to obj("size" to trash.size(), "count" to trash.count()))
    }

    private fun request(what: String): Any {
        when (what) {
            "files" -> platform.requestFileAccess()
            "usage" -> platform.requestUsageAccess()
            "storage" -> platform.openStorageSettings()
            else -> throw ApiError(400, "잘못된 요청")
        }
        return obj("ok" to true)
    }

    private fun <T> withTree(fn: (Scanner, Classifier) -> T): T = tree.read {
        val s = scanner
        val c = clf
        if (s == null || c == null || !s.done || cands == null) throw ApiError(409, "분석이 아직 끝나지 않았습니다.")
        fn(s, c)
    }

    private fun scan(): Any {
        if (!platform.hasFileAccess()) throw ApiError(403, "파일 접근 권한이 필요합니다.")
        synchronized(lock) {
            scanner?.let { if (!it.done) throw ApiError(409, "이미 분석 중입니다.") }
            dups?.cancelled = true
            dups = null
            val s = Scanner(platform.storageRoot)
            val c = Classifier(platform.storageRoot)
            scanner = s; clf = c; cands = null; prev = null
            thread(name = "scan") {
                s.run()
                val cs = c.candidates(s.root)
                val pv = snapshots.list(s.rootPath).firstOrNull()
                runCatching { snapshots.save(s) }
                synchronized(lock) {
                    if (scanner === s) {
                        prev = pv; cands = cs
                    }
                }
            }
        }
        return obj("ok" to true)
    }

    private fun progress(): Any {
        val s = scanner ?: return obj("state" to "idle")
        val state = if (!s.done) "running" else if (cands == null) "aggregating" else "done"
        return obj("state" to state, "files" to s.files.get(), "dirs" to s.dirs.get(), "bytes" to s.bytes.get(),
            "errors" to s.errors.get(), "current" to s.current.removePrefix(platform.storageRoot), "elapsed" to s.elapsedNow() / 1000.0,
            "stopped" to s.stopped)
    }

    private fun recompute(s: Scanner) {
        val nc = Classifier(platform.storageRoot)
        val cs = nc.candidates(s.root)
        synchronized(lock) { clf = nc; cands = cs }
    }

    // ---------------------------------------------------------------------
    // 행 데이터
    // ---------------------------------------------------------------------

    private fun row(c: Classifier, n: Node, parentSize: Long, withPath: Boolean, del: Policy? = null): JsonObject {
        val r = c.classify(n)
        return obj("id" to n.id, "name" to n.name, "path" to if (withPath || n.parent == null) c.path(n) else Skip,
            "size" to n.size, "ratio" to if (parentSize > 0) n.size.toDouble() / parentSize else 0.0, "files" to n.nFiles,
            "mod" to n.newest, "level" to r.level, "kind" to r.kind, "hasKids" to n.children.isNotEmpty(), "del" to (del ?: Skip))
    }

    private fun fileRow(s: Scanner, c: Classifier, f: FileRec): JsonObject {
        val r = c.classifyFile(f.name, f.node)
        return obj("id" to f.id, "name" to f.name, "dir" to c.path(f.node), "size" to f.size,
            "ratio" to if (s.root.size > 0) f.size.toDouble() / s.root.size else 0.0, "mod" to f.mod,
            "level" to r.level, "kind" to r.kind, "del" to c.filePolicy(f.name, f.node))
    }

    private fun judg(c: Classifier, r: Result, self: Node?): JsonObject {
        val o = r.origin
        val inherited = o != null && o !== self && r.source == "inherit"
        return obj("level" to r.level, "levelName" to LEVEL_NAME[r.level], "kind" to r.kind, "desc" to r.desc, "advice" to r.advice,
            "source" to r.source, "originName" to if (inherited) o!!.name else "", "originPath" to if (inherited) c.path(o!!) else "")
    }

    private fun composition(n: Node): List<JsonObject> {
        val total = n.comp.sum()
        if (total == 0L) return emptyList()
        return n.comp.withIndex().filter { it.value > 0 }.sortedByDescending { it.value }.take(5)
            .map { obj("name" to CAT_NAMES[it.index], "size" to it.value, "ratio" to it.value.toDouble() / total) }
    }

    private fun summary(s: Scanner, c: Classifier): Any {
        val root = s.root
        val totals = LongArray(5)
        val counts = IntArray(5)
        cands?.forEach { if (attached(it.n)) { totals[it.r.level] += it.n.size; counts[it.r.level]++ } }
        val (dt, df) = platform.storageStats()
        return obj("root" to row(c, root, root.size, true), "dirs" to root.nDirs, "files" to root.nFiles,
            "elapsed" to s.elapsedMs / 1000.0, "errors" to s.errors.get(), "stopped" to s.stopped, "finished" to s.finished / 1000,
            "top" to root.children.sortedByDescending { it.size }.take(8).map { row(c, it, root.size, false) },
            "hot" to hotspots(root, 5).map { row(c, it, root.size, true) }, "prev" to prev,
            "safe" to totals[SAFE], "caution" to totals[CAUTION], "personal" to totals[PERSONAL],
            "safeN" to counts[SAFE], "cautionN" to counts[CAUTION], "personalN" to counts[PERSONAL],
            "diskTotal" to dt, "diskFree" to df, "trash" to trash.size())
    }

    private fun children(s: Scanner, c: Classifier, id: Int, sort: String): Any {
        val n = s.nodeById(id) ?: throw ApiError(404, "항목을 찾을 수 없습니다.")
        val kids = when (sort) {
            "name" -> n.children.sortedWith(compareBy(String.CASE_INSENSITIVE_ORDER) { it.name })
            "newest" -> n.children.sortedByDescending { it.newest }
            "oldest" -> n.children.sortedWith(compareBy<Node> { if (it.newest == 0L) Long.MAX_VALUE else it.newest })
            else -> n.children.sortedByDescending { it.size }
        }
        val rows = ArrayList<Any>()
        val ownRow = obj("id" to n.id, "name" to "이 폴더에 바로 있는 파일 ${n.nOwn}개", "size" to n.own,
            "ratio" to if (n.size > 0) n.own.toDouble() / n.size else 0.0, "files" to n.nOwn, "mod" to n.ownNewest, "level" to -1, "own" to true)
        var ownPlaced = n.own <= 0
        var restN = 0
        var restSize = 0L
        kids.forEachIndexed { i, k ->
            if (sort == "size" && !ownPlaced && n.own >= k.size) { rows.add(ownRow); ownPlaced = true }
            if (i >= 300) { restN++; restSize += k.size } else rows.add(row(c, k, n.size, false))
        }
        if (!ownPlaced) rows.add(ownRow)
        return obj("rows" to rows, "rest" to if (restN > 0) obj("n" to restN, "size" to restSize) else Skip,
            "path" to c.path(n), "name" to n.name, "parent" to (n.parent?.id ?: -1))
    }

    private fun node(s: Scanner, c: Classifier, id: Int, own: Boolean): Any {
        val n = s.nodeById(id) ?: throw ApiError(404, "항목을 찾을 수 없습니다.")
        val size = if (own) n.own else n.size
        val pol = if (own) Policy(false, reason = "폴더에 바로 있는 파일은 '정리 → 큰 파일·오래된 파일'에서 골라 지우세요.") else c.policy(n)
        return obj("id" to n.id, "name" to n.name, "path" to c.path(n), "size" to size,
            "pct" to if (s.root.size > 0) size.toDouble() / s.root.size else 0.0, "own" to own,
            "mod" to if (own) n.ownNewest else n.newest, "files" to if (own) n.nOwn else n.nFiles, "dirs" to n.nDirs, "errs" to n.errs,
            "judg" to judg(c, c.classify(n), n), "comp" to if (own) emptyList() else composition(n),
            "kids" to if (own) emptyList() else n.children.sortedByDescending { it.size }.take(6).map { row(c, it, n.size, false) },
            "isRoot" to (n.parent == null), "del" to pol)
    }

    private fun file(s: Scanner, c: Classifier, id: Int): Any {
        val f = s.fileById(id) ?: throw ApiError(404, "항목을 찾을 수 없습니다.")
        return obj("id" to f.id, "name" to f.name, "path" to c.path(f.node).trimEnd('/') + "/" + f.name, "dir" to c.path(f.node),
            "size" to f.size, "pct" to if (s.root.size > 0) f.size.toDouble() / s.root.size else 0.0, "mod" to f.mod,
            "ext" to extOf(f.name), "cat" to CAT_NAMES[catOf(f.name)], "judg" to judg(c, c.classifyFile(f.name, f.node), null),
            "del" to c.filePolicy(f.name, f.node))
    }

    private fun candidatesRows(s: Scanner, c: Classifier): Any = (cands ?: emptyList()).filter { attached(it.n) }.map {
        val rw = row(c, it.n, s.root.size, true, c.policy(it.n))
        JsonObject(rw + ("level" to toJ(it.r.level)) + ("kind" to toJ(it.r.kind)))
    }

    private fun old(s: Scanner, c: Classifier, a: JsonObject): Any {
        val days = a.int("days", settings.s.oldDays).coerceAtLeast(1)
        val minMB = a.int("minMB", settings.s.oldMinMB).coerceAtLeast(1)
        if (days != settings.s.oldDays || minMB != settings.s.oldMinMB) settings.update(obj("oldDays" to days, "oldMinMB" to minMB))
        val cut = System.currentTimeMillis() / 1000 - days * 86400L
        val min = minMB * FILE_MIN
        val rows = ArrayList<Any>()
        var total = 0L
        var count = 0
        s.liveFiles { f ->
            if (f.size < min) return@liveFiles false
            if (f.mod in 1 until cut) {
                count++; total += f.size
                if (rows.size < 500) rows.add(fileRow(s, c, f))
            }
            true
        }
        return obj("rows" to rows, "count" to count, "total" to total, "days" to days, "minMB" to minMB)
    }

    // ---------------------------------------------------------------------
    // 중복 파일
    // ---------------------------------------------------------------------

    private fun dupsStart(a: JsonObject): Any {
        val minMB = a.int("minMB", settings.s.dupMinMB).coerceAtLeast(1)
        if (minMB != settings.s.dupMinMB) settings.update(obj("dupMinMB" to minMB))
        val groups = withTree { s, c ->
            val by = HashMap<Long, MutableList<Pair<FileRec, String>>>()
            s.liveFiles { f ->
                if (f.size < minMB * FILE_MIN) return@liveFiles false
                if (c.filePolicy(f.name, f.node).allowed && !c.path(f.node).startsWith(trash.base.path))
                    by.getOrPut(f.size) { ArrayList() }.add(f to c.path(f.node).trimEnd('/') + "/" + f.name)
                true
            }
            by.values.filter { it.size > 1 }
        }
        val job = DupJob(minMB, groups)
        synchronized(lock) { dups?.cancelled = true; dups = job }
        thread(name = "dups") { job.run() }
        return obj("ok" to true, "candidates" to job.total.get())
    }

    private fun dupsView(): Any {
        val j = dups ?: return obj("state" to "idle", "minMB" to settings.s.dupMinMB)
        val base = mapOf("state" to j.phase, "total" to j.total.get(), "done" to j.done.get(), "bytesTotal" to j.bytesTotal.get(),
            "bytesDone" to j.bytesDone.get(), "elapsed" to (System.currentTimeMillis() - j.started) / 1000.0, "minMB" to j.minMB)
        if (j.phase != "완료") return base
        return withTree { s, c ->
            var wasted = 0L
            val groups = j.result.mapNotNull { g ->
                val live = g.filter { !it.deleted && attached(it.node) }
                if (live.size < 2) return@mapNotNull null
                val w = live[0].size * (live.size - 1)
                wasted += w
                val keep = live.minWith(compareBy<FileRec> { keepScore(c.path(it.node) + "/" + it.name) }.thenBy { it.mod })
                obj("size" to live[0].size, "wasted" to w, "files" to live.map { f ->
                    JsonObject(fileRow(s, c, f) + ("keep" to toJ(f === keep)))
                })
            }.sortedByDescending { (it["wasted"] as kotlinx.serialization.json.JsonPrimitive).content.toLong() }.take(300)
            base + mapOf("groups" to groups, "wasted" to wasted)
        }
    }

    // ---------------------------------------------------------------------
    // 지난 분석과 비교
    // ---------------------------------------------------------------------

    private class CmpN(val name: String) {
        var old = 0L; var cur = 0L; var id = -1; var hasCur = false
        val kids = HashMap<String, CmpN>()
    }

    private fun compare(s: Scanner, c: Classifier, snapArg: Long): Any {
        val t = if (snapArg > 0) snapArg else snapshots.list(s.rootPath).map { it.long("time") }.firstOrNull { it != s.finished / 1000 } ?: 0
        if (t == 0L) return obj("none" to true)
        val snap = snapshots.load(s.rootPath, t) ?: throw ApiError(404, "이전 분석 기록을 읽을 수 없습니다.")
        val root = CmpN("").apply { old = snap.long("size"); cur = s.root.size; hasCur = true; id = 0 }
        (snap["entries"] as? JsonObject)?.forEach { (rel, v) ->
            var n = root
            for (part in rel.split('/')) n = n.kids.getOrPut(part) { CmpN(part) }
            n.old = v.s().toLongOrNull() ?: 0
        }
        fun addCur(n: Node, cn: CmpN) {
            for (ch in n.children) {
                var k = cn.kids[ch.name]
                if (k == null) {
                    if (ch.size < FILE_MIN) continue
                    k = CmpN(ch.name); cn.kids[ch.name] = k
                }
                k.cur = ch.size; k.id = ch.id; k.hasCur = true
                addCur(ch, k)
            }
        }
        addCur(s.root, root)
        val thr = maxOf(10 * FILE_MIN, s.root.size / 5000)
        val grow = ArrayList<JsonObject>()
        val shrink = ArrayList<JsonObject>()
        fun rec(cn: CmpN, path: String, onlySign: Int) {
            val d = cn.cur - cn.old
            val big = cn.kids.values.filter { Math.abs(it.cur - it.old) >= thr }
            val dominant = big.any { val kd = it.cur - it.old; (kd > 0) == (d > 0) && Math.abs(kd) * 2 >= Math.abs(d) }
            var reported = false
            if (cn !== root && Math.abs(d) >= thr && !dominant && (onlySign == 0 || (d > 0) == (onlySign > 0))) {
                val n = if (cn.hasCur) s.nodeById(cn.id) else null
                val r = n?.let { c.classify(it) }
                val it = obj("id" to if (cn.hasCur) cn.id else -1, "name" to cn.name, "path" to path, "old" to cn.old, "cur" to cn.cur,
                    "delta" to d, "status" to if (!cn.hasCur) "gone" else if (cn.old == 0L) "new" else "changed",
                    "level" to (r?.level ?: -1), "kind" to (r?.kind ?: ""))
                if (d > 0) grow.add(it) else shrink.add(it)
                reported = true
            }
            for (k in big) rec(k, "$path/${k.name}", if (reported) (if (d > 0) -1 else 1) else 0)
        }
        rec(root, s.rootPath.trimEnd('/'), 0)
        return obj("snap" to t, "oldSize" to snap.long("size"), "curSize" to s.root.size, "delta" to s.root.size - snap.long("size"),
            "oldFiles" to snap.long("files"), "curFiles" to s.root.nFiles, "threshold" to thr,
            "grow" to grow.sortedByDescending { it.long("delta") }.take(100), "shrink" to shrink.sortedBy { it.long("delta") }.take(100))
    }

    // ---------------------------------------------------------------------
    // 지운 앱의 찌꺼기: Android/media 안에서 설치되지 않은 앱 이름의 폴더
    // ---------------------------------------------------------------------

    private fun leftovers(s: Scanner, c: Classifier): Any {
        val media = s.findNode(platform.storageRoot.trimEnd('/') + "/Android/media")
            ?: return obj("rows" to emptyList<Any>(), "total" to 0, "missing" to true)
        val pkgs = platform.installedPackages()
        val rows = media.children.filter { it.size >= 64 * 1024 && it.name.contains('.') && it.name !in pkgs }.sortedByDescending { it.size }.map {
            JsonObject(row(c, it, s.root.size, true, c.policy(it)) + ("kind" to toJ("설치되어 있지 않은 앱의 미디어 폴더")))
        }
        return obj("rows" to rows, "total" to rows.sumOf { it.long("size") }, "programs" to pkgs.size)
    }

    // ---------------------------------------------------------------------
    // 휴지통으로 보내기 / 되돌리기
    // ---------------------------------------------------------------------

    private fun delete(a: JsonObject): Any = tree.write {
        val s = scanner
        val c = clf
        if (s == null || c == null || !s.done || cands == null) throw ApiError(409, "분석이 아직 끝나지 않았습니다.")
        val now = System.currentTimeMillis()
        val action = HistAction(now.toString(), now / 1000, a.str("source", "정리"), 0, ArrayList())
        val nodes = a.ints("ids").mapNotNull { id -> s.nodeById(id)?.let { it to c.path(it) } }
        val files = a.ints("files").mapNotNull { id -> s.fileById(id)?.let { it to c.path(it.node).trimEnd('/') + "/" + it.name } }
        val results = ArrayList<JsonObject>()
        val changed = ArrayList<String>()
        var total = 0L
        for ((n, path) in nodes) {
            if (!attached(n)) continue
            val pol = c.policy(n)
            if (!pol.allowed) {
                results.add(obj("name" to n.name, "path" to path, "ok" to false, "error" to pol.reason)); continue
            }
            val cr = c.classify(n)
            val entries = ArrayList<HistEntry>()
            val before = n.size
            var ok = true
            var err = ""
            if (pol.mode == "contents") {
                var failed = 0
                File(path).listFiles()?.forEach { f ->
                    try {
                        entries.add(HistEntry(f.path, trash.move(f.path)))
                    } catch (e: ApiError) {
                        failed++; if (err.isEmpty()) err = e.message ?: ""
                    }
                }
                s.rescan(n, path)
                ok = failed == 0
                if (!ok) err = "${failed}개 항목은 지우지 못했습니다 ($err)"
            } else {
                try {
                    entries.add(HistEntry(path, trash.move(path)))
                    s.detachNode(n)
                } catch (e: ApiError) {
                    ok = false; err = e.message ?: ""
                    if (File(path).exists()) s.rescan(n, path)
                }
            }
            val freed = before - (if (attached(n)) n.size else 0)
            total += freed
            changed.add(path)
            results.add(obj("name" to n.name, "path" to path, "ok" to ok, "partial" to (!ok && freed > 0), "freed" to freed, "error" to err))
            if (entries.isNotEmpty()) action.items.add(HistItem(n.name, path, cr.kind, cr.level, pol.mode, freed, entries))
        }
        for ((f, path) in files) {
            if (f.deleted || !attached(f.node)) continue
            val pol = c.filePolicy(f.name, f.node)
            if (!pol.allowed) {
                results.add(obj("name" to f.name, "path" to path, "ok" to false, "error" to pol.reason)); continue
            }
            val cr = c.classifyFile(f.name, f.node)
            try {
                val ref = trash.move(path)
                s.removeFile(f)
                total += f.size
                changed.add(path)
                results.add(obj("name" to f.name, "path" to path, "ok" to true, "freed" to f.size))
                action.items.add(HistItem(f.name, path, cr.kind, cr.level, "file", f.size, mutableListOf(HistEntry(path, ref))))
            } catch (e: ApiError) {
                results.add(obj("name" to f.name, "path" to path, "ok" to false, "freed" to 0, "error" to e.message))
            }
        }
        action.freed = action.items.sumOf { it.freed }
        history.add(action)
        recompute(s)
        platform.mediaChanged(changed)
        obj("results" to results, "freed" to total)
    }

    private fun restore(a: JsonObject): Any {
        val res = history.restore(a.str("action"), a.ints("items"))
        var refreshed = false
        if (res.paths.isNotEmpty()) tree.write {
            val s = scanner
            if (s != null && s.done && cands != null) {
                val targets = LinkedHashMap<Node, String>()
                for (p in res.paths) {
                    var dir = File(p).parent
                    while (dir != null) {
                        val n = s.findNode(dir)
                        if (n != null && attached(n)) { targets[n] = dir; break }
                        dir = File(dir).parent
                    }
                }
                for ((n, p) in targets) {
                    if (targets.keys.any { it !== n && isAncestor(it, n) } || !attached(n)) continue
                    s.rescan(n, p); refreshed = true
                }
                if (refreshed) recompute(s)
            }
            platform.mediaChanged(res.paths)
        }
        return obj("restored" to res.restored, "failed" to res.failed, "missing" to res.missing, "errors" to res.errors, "refreshed" to refreshed)
    }

    // ---------------------------------------------------------------------
    // 앱
    // ---------------------------------------------------------------------

    private fun apps(refresh: Boolean): Any {
        val now = System.currentTimeMillis()
        val list = synchronized(this) {
            if (refresh || appsCache == null || now - appsAt > 5 * 60_000) {
                appsCache = platform.installedApps(true); appsAt = now
            }
            appsCache!!
        }
        val user = list.filter { !it.system }
        return obj("apps" to list, "usageAccess" to platform.hasUsageAccess(), "userCount" to user.size,
            "total" to user.sumOf { it.appBytes + it.dataBytes + it.cacheBytes }, "cache" to user.sumOf { it.cacheBytes })
    }

    private fun appAction(pkg: String, action: String): Any {
        when (action) {
            "uninstall" -> { platform.uninstall(pkg); synchronized(this) { appsAt = 0 } }
            "details" -> platform.openAppDetails(pkg)
            else -> throw ApiError(400, "잘못된 요청")
        }
        return obj("ok" to true)
    }
}

