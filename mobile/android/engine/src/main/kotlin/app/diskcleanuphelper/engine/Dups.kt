package app.diskcleanuphelper.engine

import java.io.RandomAccessFile
import java.security.MessageDigest
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicLong

/**
 * 중복 파일 찾기: 크기가 같은 파일끼리 → 앞·뒤 64KB 비교 → 같은 것끼리 전체 내용(SHA-256) 비교
 */
class DupJob(val minMB: Int, private val groups: List<List<Pair<FileRec, String>>>) {
    @Volatile var phase = "빠른 비교"
    @Volatile var cancelled = false
    val total = AtomicLong(groups.sumOf { it.size }.toLong())
    val done = AtomicLong()
    val bytesTotal = AtomicLong()
    val bytesDone = AtomicLong()
    val started = System.currentTimeMillis()
    @Volatile var result: List<List<FileRec>> = emptyList()

    private val part = 64 * 1024

    private fun quick(f: FileRec, path: String): String? = try {
        RandomAccessFile(path, "r").use { r ->
            val md = MessageDigest.getInstance("SHA-256")
            val buf = ByteArray(part)
            md.update(buf, 0, r.read(buf).coerceAtLeast(0))
            if (f.size > 2 * part) {
                r.seek(f.size - part)
                md.update(buf, 0, r.read(buf).coerceAtLeast(0))
            }
            md.digest().joinToString("") { "%02x".format(it) }
        }
    } catch (e: Exception) {
        null
    }

    private fun full(path: String): String? = try {
        RandomAccessFile(path, "r").use { r ->
            val md = MessageDigest.getInstance("SHA-256")
            val buf = ByteArray(1 shl 20)
            while (!cancelled) {
                val n = r.read(buf)
                if (n <= 0) break
                md.update(buf, 0, n)
                bytesDone.addAndGet(n.toLong())
            }
            if (cancelled) null else md.digest().joinToString("") { "%02x".format(it) }
        }
    } catch (e: Exception) {
        null
    }

    private fun split(gs: List<List<Pair<FileRec, String>>>, hash: (Pair<FileRec, String>) -> String?, count: Boolean): List<List<Pair<FileRec, String>>> {
        val out = ArrayList<List<Pair<FileRec, String>>>()
        val pool = Executors.newFixedThreadPool(3)
        for (g in gs) pool.execute {
            val m = HashMap<String, MutableList<Pair<FileRec, String>>>()
            for (d in g) {
                if (cancelled) return@execute
                hash(d)?.let { m.getOrPut(it) { ArrayList() }.add(d) }
                if (count) done.incrementAndGet()
            }
            synchronized(out) { m.values.filter { it.size > 1 }.forEach { out.add(it) } }
        }
        pool.shutdown()
        pool.awaitTermination(7, TimeUnit.DAYS)
        return out
    }

    fun run() {
        val s1 = split(groups, { quick(it.first, it.second) }, true)
        if (cancelled) { phase = "취소됨"; return }
        val (small, big) = s1.partition { it[0].first.size <= 2 * part }
        bytesTotal.set(big.sumOf { g -> g.size * g[0].first.size })
        phase = "내용 비교"
        val s2 = split(big, { full(it.second) }, false)
        if (cancelled) { phase = "취소됨"; return }
        result = (small + s2).map { g -> g.map { it.first } }
        phase = "완료"
    }
}

/** 남길 파일 추천: 다운로드·메신저·임시 폴더나 '복사본'이 아닌 것 중 가장 오래된 것 */
fun keepScore(path: String): Int {
    val p = path.lowercase()
    return listOf("/download", "kakaotalk", "telegram", "/whatsapp", "/cache", "/temp", "/tmp", "복사본", " copy", "(1)", "(2)", "-1.")
        .count { p.contains(it) } * 10
}
