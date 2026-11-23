package app.diskcleanuphelper.engine

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import java.io.File
import java.nio.file.Files
import java.nio.file.StandardCopyOption

// ---------------------------------------------------------------------------
// 설정
// ---------------------------------------------------------------------------

class Settings(
    var theme: String = "system",   // system | light | dark
    var treeSort: String = "size",  // size | name | newest | oldest
    var oldDays: Int = 365,
    var oldMinMB: Int = 50,
    var dupMinMB: Int = 1,
    var trashDays: Int = 30,        // 앱 휴지통 자동 비우기 (0 = 안 함)
) : J {
    override fun toJson() = obj("theme" to theme, "treeSort" to treeSort, "oldDays" to oldDays, "oldMinMB" to oldMinMB,
        "dupMinMB" to dupMinMB, "trashDays" to trashDays)

    fun apply(o: JsonObject) {
        o.str("theme").takeIf { it in setOf("system", "light", "dark") }?.let { theme = it }
        o.str("treeSort").takeIf { it in setOf("size", "name", "newest", "oldest") }?.let { treeSort = it }
        o.int("oldDays").takeIf { it > 0 }?.let { oldDays = it }
        o.int("oldMinMB").takeIf { it > 0 }?.let { oldMinMB = it }
        o.int("dupMinMB").takeIf { it > 0 }?.let { dupMinMB = it }
        o.int("trashDays", -1).takeIf { it in setOf(0, 7, 30) }?.let { trashDays = it }
    }
}

class SettingsStore(private val file: File) {
    val s = Settings()

    init {
        (readJsonFile(file) as? JsonObject)?.let { s.apply(it) }
    }

    @Synchronized
    fun update(o: JsonObject): Settings {
        s.apply(o)
        writeJsonFile(file, s.toJson())
        return s
    }
}

// ---------------------------------------------------------------------------
// 앱 휴지통: 같은 저장공간 안의 숨김 폴더로 옮겨 두었다가 되돌리거나 비움
// ---------------------------------------------------------------------------

class AppTrash(storageRoot: String) {
    val base = File(storageRoot, ".DiskCleanupHelper")
    val dir = File(base, "trash")

    private fun ensure() {
        dir.mkdirs()
        // 갤러리에 휴지통 사진이 보이지 않게
        File(base, ".nomedia").let { if (!it.exists()) runCatching { it.createNewFile() } }
    }

    /** 휴지통으로 옮기고 휴지통 안 위치를 돌려줌 */
    fun move(path: String): String {
        ensure()
        val src = File(path)
        val bucket = File(dir, "${System.currentTimeMillis()}-${(Math.random() * 1e6).toInt()}")
        bucket.mkdirs()
        val dst = File(bucket, src.name)
        try {
            Files.move(src.toPath(), dst.toPath(), StandardCopyOption.ATOMIC_MOVE)
        } catch (e: Exception) {
            bucket.delete()
            throw ApiError(500, "휴지통으로 옮기지 못했습니다: ${e.message ?: e.javaClass.simpleName}")
        }
        return dst.path
    }

    fun exists(ref: String) = ref.isNotEmpty() && File(ref).exists()

    fun restore(ref: String, orig: String) {
        val o = File(orig)
        if (o.exists()) throw ApiError(409, "원래 위치에 같은 이름이 이미 있습니다: ${o.name}")
        o.parentFile?.mkdirs()
        try {
            Files.move(File(ref).toPath(), o.toPath(), StandardCopyOption.ATOMIC_MOVE)
        } catch (e: Exception) {
            throw ApiError(500, "되돌리지 못했습니다: ${e.message ?: e.javaClass.simpleName}")
        }
        File(ref).parentFile?.let { if (it.list()?.isEmpty() == true) it.delete() }
    }

    fun size(): Long {
        if (!dir.exists()) return 0
        return dir.walkTopDown().filter { it.isFile }.sumOf { it.length() }
    }

    fun count(): Int = dir.listFiles()?.size ?: 0

    fun empty(olderThanMs: Long = 0) {
        val now = System.currentTimeMillis()
        dir.listFiles()?.forEach { b ->
            val t = b.name.substringBefore('-').toLongOrNull() ?: 0
            if (olderThanMs == 0L || now - t > olderThanMs) b.deleteRecursively()
        }
    }
}

// ---------------------------------------------------------------------------
// 정리 기록
// ---------------------------------------------------------------------------

class HistEntry(val path: String, val ref: String)

class HistItem(
    val name: String, val path: String, val kind: String, val level: Int, val mode: String, var freed: Long,
    val entries: MutableList<HistEntry>, var restoredAt: Long = 0,
) {
    fun toJson() = obj("name" to name, "path" to path, "kind" to kind, "level" to level, "mode" to mode, "freed" to freed,
        "restoredAt" to restoredAt, "entries" to entries.map { obj("path" to it.path, "ref" to it.ref) })

    companion object {
        fun from(o: JsonObject) = HistItem(o.str("name"), o.str("path"), o.str("kind"), o.int("level", 4), o.str("mode"),
            o.long("freed"), o["entries"].arr().map { val e = it as JsonObject; HistEntry(e.str("path"), e.str("ref")) }.toMutableList(),
            o.long("restoredAt"))
    }
}

class HistAction(val id: String, val time: Long, val source: String, var freed: Long, val items: MutableList<HistItem>) {
    fun toJson() = obj("id" to id, "time" to time, "source" to source, "freed" to freed, "items" to items.map { it.toJson() })

    companion object {
        fun from(o: JsonObject) = HistAction(o.str("id"), o.long("time"), o.str("source"), o.long("freed"),
            o["items"].arr().map { HistItem.from(it as JsonObject) }.toMutableList())
    }
}

class History(private val file: File, private val trash: AppTrash) {
    val actions = ArrayList<HistAction>()

    init {
        readJsonFile(file).arr().forEach { runCatching { actions.add(HistAction.from(it as JsonObject)) } }
    }

    private fun save() = writeJsonFile(file, JsonArray(actions.map { it.toJson() }))

    @Synchronized
    fun add(a: HistAction) {
        if (a.items.isEmpty()) return
        actions.add(a)
        while (actions.size > 300) actions.removeAt(0)
        save()
    }

    @Synchronized
    fun view() = actions.reversed().map { a ->
        obj("id" to a.id, "time" to a.time, "source" to a.source, "freed" to a.freed, "items" to a.items.mapIndexed { i, it ->
            obj("index" to i, "name" to it.name, "path" to it.path, "kind" to it.kind, "level" to it.level, "mode" to it.mode,
                "freed" to it.freed, "total" to it.entries.size, "inTrash" to it.entries.count { e -> trash.exists(e.ref) },
                "restoredAt" to it.restoredAt)
        })
    }

    class RestoreResult(var restored: Int = 0, var failed: Int = 0, var missing: Int = 0, val errors: MutableList<String> = ArrayList(), val paths: MutableList<String> = ArrayList())

    @Synchronized
    fun restore(actionId: String, idx: List<Int>): RestoreResult {
        val a = actions.firstOrNull { it.id == actionId } ?: throw ApiError(404, "기록을 찾을 수 없습니다.")
        val res = RestoreResult()
        val targets = if (idx.isEmpty()) a.items.indices.toList() else idx
        for (i in targets) {
            val it = a.items.getOrNull(i) ?: continue
            var ok = 0
            for (e in it.entries) {
                if (!trash.exists(e.ref)) {
                    res.missing++; continue
                }
                try {
                    trash.restore(e.ref, e.path)
                    ok++; res.restored++; res.paths.add(e.path)
                } catch (ex: ApiError) {
                    res.failed++
                    if (res.errors.size < 5 && ex.message !in res.errors) res.errors.add(ex.message ?: "")
                }
            }
            if (ok > 0) it.restoredAt = System.currentTimeMillis() / 1000
        }
        save()
        return res
    }
}

// ---------------------------------------------------------------------------
// 분석 기록 (지난 분석과 비교)
// ---------------------------------------------------------------------------

class Snapshots(private val base: File) {
    private fun dirFor(root: String) = File(base, "%08x".format(root.lowercase().hashCode())).also { it.mkdirs() }

    fun list(root: String): List<JsonObject> = (dirFor(root).listFiles() ?: emptyArray())
        .filter { it.name.endsWith(".meta") }
        .mapNotNull { readJsonFile(it) as? JsonObject }
        .sortedByDescending { it.long("time") }

    fun load(root: String, time: Long): JsonObject? = readJsonFile(File(dirFor(root), "$time.json")) as? JsonObject

    fun save(s: Scanner) {
        if (s.stopped) return
        val entries = LinkedHashMap<String, Long>()
        fun walk(n: Node, rel: String) {
            for (c in n.children) {
                if (c.size < FILE_MIN) continue
                val r = if (rel.isEmpty()) c.name else "$rel/${c.name}"
                entries[r] = c.size
                walk(c, r)
            }
        }
        walk(s.root, "")
        val t = s.finished / 1000
        val d = dirFor(s.rootPath)
        writeJsonFile(File(d, "$t.json"), obj("time" to t, "size" to s.root.size, "files" to s.root.nFiles, "entries" to entries))
        writeJsonFile(File(d, "$t.meta"), obj("time" to t, "size" to s.root.size, "files" to s.root.nFiles))
        list(s.rootPath).drop(12).forEach {
            File(d, "${it.long("time")}.json").delete(); File(d, "${it.long("time")}.meta").delete()
        }
    }
}
