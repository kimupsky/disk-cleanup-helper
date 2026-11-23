package app.diskcleanuphelper.engine

import java.nio.file.Files
import java.nio.file.LinkOption
import java.nio.file.Path
import java.nio.file.Paths
import java.nio.file.attribute.BasicFileAttributes
import java.util.concurrent.atomic.AtomicLong
import kotlin.concurrent.thread

// ---------------------------------------------------------------------------
// 파일 종류 분류
// ---------------------------------------------------------------------------

const val N_CAT = 8
val CAT_NAMES = arrayOf("영상", "이미지", "음악", "문서", "압축·설치 파일", "프로그램·앱", "개발·코드", "기타")

private val EXT_CAT: Map<String, Int> = buildMap {
    val groups = mapOf(
        0 to "mp4 mkv avi mov wmv flv webm m4v ts mts m2ts 3gp mpg mpeg",
        1 to "jpg jpeg png gif bmp tif tiff heic heif webp raw dng psd svg",
        2 to "mp3 wav flac aac m4a ogg wma opus amr mid midi",
        3 to "pdf doc docx xls xlsx ppt pptx hwp hwpx txt rtf odt ods odp csv md epub",
        4 to "zip rar 7z tar gz tgz bz2 xz alz egg iso img",
        5 to "apk apks xapk obb so dex odex exe dll",
        6 to "py js ts java kt c cpp h cs go rs json xml yml yaml html css",
    )
    for ((i, s) in groups) for (e in s.split(" ")) put(e, i)
}

fun extOf(name: String): String {
    val i = name.lastIndexOf('.')
    return if (i <= 0) "" else name.substring(i + 1).lowercase()
}

fun catOf(name: String): Int = EXT_CAT[extOf(name)] ?: 7

// ---------------------------------------------------------------------------
// 폴더 트리
// ---------------------------------------------------------------------------

class Node(val name: String, @Volatile var parent: Node?) {
    var id = 0
    var children = ArrayList<Node>(0)
    var own = 0L        // 이 폴더에 바로 있는 파일 용량
    var nOwn = 0L
    var size = 0L       // 하위 포함 전체 용량
    var nFiles = 0L
    var nDirs = 0L
    var comp = LongArray(N_CAT)
    var errs = 0L
    var newest = 0L     // 하위 포함 가장 최근에 수정된 파일의 시각(초)
    var ownNewest = 0L
    @Volatile var deleted = false
}

/** 1MB 이상 파일 (큰 파일·오래된 파일·중복 파일에 사용) */
class FileRec(var id: Int, val size: Long, val mod: Long, val name: String, @Volatile var node: Node) {
    @Volatile var deleted = false
}

fun attached(n: Node): Boolean {
    var x: Node? = n
    while (x != null) {
        if (x.deleted) return false
        x = x.parent
    }
    return true
}

const val FILE_MIN = 1L shl 20

class Scanner(val rootPath: String, private val skip: Set<String> = emptySet()) {
    val files = AtomicLong()
    val dirs = AtomicLong()
    val bytes = AtomicLong()
    val errors = AtomicLong()
    @Volatile var current: String = rootPath
    @Volatile var stopRequested = false
    @Volatile var done = false
    var stopped = false
    lateinit var root: Node
    val nodes = ArrayList<Node>()
    val fileList = ArrayList<FileRec>()
    var bySize: List<FileRec> = emptyList()
    var started = System.currentTimeMillis()
    var finished = 0L
    var elapsedMs = 0L

    fun elapsedNow(): Long = if (done) elapsedMs else System.currentTimeMillis() - started

    fun nodeById(id: Int): Node? {
        if (!done || id < 0 || id >= nodes.size) return null
        val n = nodes[id]
        return if (attached(n)) n else null
    }

    fun fileById(id: Int): FileRec? {
        if (!done || id < 0 || id >= fileList.size) return null
        val f = fileList[id]
        return if (f.deleted || !attached(f.node)) null else f
    }

    /** 남아 있는 파일을 큰 순서로 */
    inline fun liveFiles(fn: (FileRec) -> Boolean) {
        for (f in bySize) {
            if (f.deleted || !attached(f.node)) continue
            if (!fn(f)) return
        }
    }

    fun run() {
        started = System.currentTimeMillis()
        val r = Node(rootPath, null)
        root = r
        nodes.add(r)
        val queue = ArrayDeque<Pair<Node, Path>>()
        queue.add(r to Paths.get(rootPath))
        var pending = 1
        val lock = Object()
        val workers = (0 until 4).map {
            thread(name = "scan-$it") {
                val local = ArrayList<FileRec>()
                while (true) {
                    var job: Pair<Node, Path>? = null
                    synchronized(lock) {
                        while (queue.isEmpty() && pending > 0 && !stopRequested) lock.wait()
                        if (queue.isNotEmpty() && !stopRequested) job = queue.removeLast()
                        else lock.notifyAll()
                    }
                    val j = job ?: break
                    val kids = process(j.first, j.second, local)
                    synchronized(lock) {
                        for (k in kids) {
                            k.first.id = nodes.size
                            nodes.add(k.first)
                        }
                        queue.addAll(kids)
                        pending += kids.size - 1
                        if (kids.isNotEmpty() || pending == 0) lock.notifyAll()
                    }
                }
                synchronized(fileList) { fileList.addAll(local) }
            }
        }
        workers.forEach { it.join() }
        stopped = stopRequested
        aggregate(r)
        fileList.forEachIndexed { i, f -> f.id = i }
        resort()
        finished = System.currentTimeMillis()
        elapsedMs = finished - started
        done = true
    }

    fun stop() {
        stopRequested = true
    }

    fun resort() {
        bySize = fileList.sortedByDescending { it.size }
    }

    private fun process(n: Node, path: Path, local: ArrayList<FileRec>): List<Pair<Node, Path>> {
        current = path.toString()
        val kids = ArrayList<Pair<Node, Path>>()
        var nf = 0L
        var nb = 0L
        try {
            Files.newDirectoryStream(path).use { ds ->
                for (p in ds) {
                    try {
                        val a = Files.readAttributes(p, BasicFileAttributes::class.java, LinkOption.NOFOLLOW_LINKS)
                        if (a.isSymbolicLink) continue
                        val name = p.fileName.toString()
                        if (a.isDirectory) {
                            if (skip.contains(p.toString())) continue
                            val c = Node(name, n)
                            n.children.add(c)
                            kids.add(c to p)
                        } else if (a.isRegularFile) {
                            val sz = a.size()
                            val mod = a.lastModifiedTime().toMillis() / 1000
                            n.own += sz
                            n.nOwn++
                            n.comp[catOf(name)] += sz
                            if (mod > n.ownNewest) n.ownNewest = mod
                            nf++
                            nb += sz
                            if (sz >= FILE_MIN) local.add(FileRec(0, sz, mod, name, n))
                        }
                    } catch (e: Exception) {
                        n.errs++
                        errors.incrementAndGet()
                    }
                }
            }
        } catch (e: Exception) {
            n.errs++
            errors.incrementAndGet()
        }
        files.addAndGet(nf)
        bytes.addAndGet(nb)
        dirs.addAndGet(kids.size.toLong())
        return kids
    }

    /** 경로로 노드 찾기 (분석한 범위 밖이면 null) */
    fun findNode(path: String): Node? {
        val rp = rootPath.trimEnd('/')
        if (path != rp && !path.startsWith("$rp/")) return null
        var n = root
        val rel = path.removePrefix(rp).trim('/')
        if (rel.isEmpty()) return n
        for (part in rel.split('/')) {
            n = n.children.firstOrNull { it.name == part } ?: return null
        }
        return n
    }

    // ---------------------------------------------------------------------
    // 삭제·복원 후 트리 갱신
    // ---------------------------------------------------------------------

    fun detachNode(n: Node) {
        val p = n.parent ?: return
        p.children.remove(n)
        n.deleted = true
        adjust(p, -n.size, -n.nFiles, -(n.nDirs + 1), n.comp.map { -it }.toLongArray())
    }

    fun removeFile(f: FileRec) {
        val n = f.node
        n.own -= f.size
        n.nOwn--
        val dc = LongArray(N_CAT)
        dc[catOf(f.name)] = -f.size
        adjust(n, -f.size, -1, 0, dc)
        f.deleted = true
    }

    /** 일부만 지워졌거나 내용만 비웠거나 되돌렸을 때 그 폴더를 다시 재서 반영 */
    fun rescan(n: Node, path: String) {
        val sub = Scanner(path, skip)
        sub.run()
        val nr = sub.root
        val dSize = nr.size - n.size
        val dFiles = nr.nFiles - n.nFiles
        val dDirs = nr.nDirs - n.nDirs
        val dc = LongArray(N_CAT) { nr.comp[it] - n.comp[it] }
        for (c in n.children) c.deleted = true
        n.children = nr.children
        for (c in n.children) c.parent = n
        fun assign(x: Node) {
            for (c in x.children) {
                c.id = nodes.size
                nodes.add(c)
                assign(c)
            }
        }
        assign(n)
        n.own = nr.own; n.nOwn = nr.nOwn; n.size = nr.size; n.nFiles = nr.nFiles; n.nDirs = nr.nDirs
        n.comp = nr.comp; n.errs = nr.errs; n.newest = nr.newest; n.ownNewest = nr.ownNewest
        n.parent?.let { p ->
            adjust(p, dSize, dFiles, dDirs, dc)
            var x: Node? = p
            while (x != null) {
                if (n.newest > x.newest) x.newest = n.newest
                x = x.parent
            }
        }
        for (f in fileList) if (f.node === n) f.deleted = true
        for (f in sub.fileList) {
            if (f.node === nr) f.node = n
            f.id = fileList.size
            fileList.add(f)
        }
        resort()
    }
}

fun aggregate(n: Node) {
    n.newest = n.ownNewest
    for (c in n.children) {
        aggregate(c)
        n.size += c.size
        n.nFiles += c.nFiles
        n.nDirs += c.nDirs + 1
        n.errs += c.errs
        if (c.newest > n.newest) n.newest = c.newest
        for (i in 0 until N_CAT) n.comp[i] += c.comp[i]
    }
    n.size += n.own
    n.nFiles += n.nOwn
}

fun adjust(n: Node, dSize: Long, dFiles: Long, dDirs: Long, dComp: LongArray) {
    var x: Node? = n
    while (x != null) {
        x.size += dSize
        x.nFiles += dFiles
        x.nDirs += dDirs
        for (i in 0 until N_CAT) x.comp[i] += dComp[i]
        x = x.parent
    }
}

fun isAncestor(a: Node, n: Node): Boolean {
    var x = n.parent
    while (x != null) {
        if (x === a) return true
        x = x.parent
    }
    return false
}
