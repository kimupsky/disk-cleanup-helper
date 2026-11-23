package app.diskcleanuphelper.engine

// ---------------------------------------------------------------------------
// 판단 단계와 규칙 (Android 휴대폰 내장 저장공간 기준)
// ---------------------------------------------------------------------------

const val SAFE = 0
const val CAUTION = 1
const val KEEP = 2
const val PERSONAL = 3
const val UNKNOWN = 4
val LEVEL_NAME = arrayOf("삭제 가능", "확인 후 삭제", "삭제 금지", "개인 파일", "미확인")

/**
 * del: folder(폴더째) | contents(안의 내용만) | none(막음)
 * tree: 하위 항목까지 삭제를 막음
 * generic: 이름만 보고 판단 → '삭제 금지' 폴더 안에서는 적용 안 함
 */
class Rule(
    pattern: String,
    val level: Int,
    val kind: String,
    val desc: String,
    val advice: String,
    val inherit: Boolean = true,
    cand: Boolean? = null,
    val generic: Boolean = false,
    val del: String = "folder",
    val tree: Boolean = false,
    val why: String = "",
) {
    val rx = Regex(pattern)
    val cand: Boolean = cand ?: (level == SAFE)
}

private const val PERSONAL_ADV = "내 파일입니다. 필요 없는 것만 골라 지우고, 남길 사진·영상은 구글 포토나 PC에 백업해 두세요."
private const val CACHE_DESC = "앱이 속도를 높이려고 저장해 둔 임시 데이터입니다. 지워도 필요하면 다시 만들어집니다."
private const val CACHE_ADV = "지워도 괜찮습니다. 이 앱은 폴더는 남기고 안의 내용만 비웁니다."

val RULES: List<Rule> = listOf(
    Rule("^$", PERSONAL, "내장 저장공간", "휴대폰의 사진, 다운로드, 메신저 파일이 모두 들어 있는 곳입니다.",
        "하위 폴더를 눌러 무엇이 큰지 살펴보세요.", inherit = false, cand = false, del = "none"),
    Rule("^/\\.diskcleanuphelper$", CAUTION, "이 앱의 휴지통", "이 앱으로 지운 파일이 잠시 보관되는 곳입니다.",
        "[더보기 → 정리 기록]에서 되돌리거나, [더보기 → 휴지통 비우기]로 완전히 지우세요.", cand = false, del = "none", tree = true,
        why = "이 앱의 휴지통은 [더보기 → 휴지통 비우기]로 비우세요."),

    // ---- Android 폴더 ----
    Rule("^/android/(data|obb)$", KEEP, "앱 전용 데이터 (열 수 없음)",
        "앱이 자기만 쓰는 데이터 폴더입니다. Android 11부터는 다른 앱이 이 안을 볼 수 없어 크기가 0으로 보일 수 있습니다.",
        "직접 지우지 말고 [설정 → 애플리케이션 → 해당 앱 → 저장공간]에서 '캐시 삭제'를 누르세요. '앱' 탭에서 앱별 캐시 크기를 볼 수 있습니다."),
    Rule("^/android/media/com\\.whatsapp/whatsapp/media$", PERSONAL, "WhatsApp 받은 미디어",
        "WhatsApp으로 주고받은 사진·영상·음성입니다.", "필요한 것만 남기고 정리하세요. WhatsApp 설정 → 저장공간 관리에서도 정리할 수 있습니다.", cand = true, del = "none"),
    Rule("^/android/media/org\\.telegram\\.messenger$", PERSONAL, "텔레그램 받은 파일",
        "텔레그램에서 받은 사진·영상·파일입니다.", "필요한 것만 남기세요. 텔레그램 설정 → 데이터 및 저장공간 → 저장공간 사용량에서도 정리할 수 있습니다.", cand = true, del = "contents"),
    Rule("^/android/media$", CAUTION, "앱이 저장한 미디어",
        "메신저 등 앱이 저장한 사진·영상이 앱별 폴더로 들어 있습니다.", "폴더 이름(앱 패키지 이름)을 보고 필요 없는 앱의 것만 정리하세요.", cand = false, del = "none"),
    Rule("^/android$", CAUTION, "Android 시스템 폴더", "앱들의 데이터가 들어 있는 시스템 폴더입니다.",
        "통째로 지우면 안 됩니다. 하위의 'media' 폴더만 골라 정리하세요.", cand = false, del = "none", tree = true),

    // ---- 사진·영상 ----
    Rule("^/dcim/\\.thumbnails$|/\\.thumbnails$", SAFE, "사진 미리보기 캐시",
        "갤러리가 사진 목록을 빨리 보여 주려고 만든 작은 미리보기 이미지입니다.", CACHE_ADV, del = "contents"),
    Rule("^/(dcim|pictures)/screenshots$", PERSONAL, "스크린샷", "화면을 캡처한 이미지입니다. 오래된 것이 많이 쌓이기 쉽습니다.",
        "필요한 것만 남기고 정리하세요.", cand = true, del = "contents"),
    Rule("^/(dcim|movies)/(screen ?recordings?|screenrecorder)$", PERSONAL, "화면 녹화", "화면을 녹화한 영상입니다. 용량이 크기 쉽습니다.",
        "필요한 것만 남기고 정리하세요.", cand = true, del = "contents"),
    Rule("^/dcim/camera$", PERSONAL, "카메라 사진·동영상", "카메라로 찍은 사진과 영상입니다.",
        "지우기 전에 구글 포토, 삼성 클라우드, PC 등에 백업했는지 확인하세요. 영상이 용량을 가장 많이 차지합니다.", del = "none"),
    Rule("^/dcim$", PERSONAL, "카메라 폴더", "카메라와 캡처 앱이 저장하는 폴더입니다.", PERSONAL_ADV, del = "none"),
    Rule("^/(pictures|movies|music|documents|recordings|podcasts|audiobooks|ringtones|alarms|notifications)$", PERSONAL, "내 미디어 폴더",
        "사진·영상·음악·문서가 저장되는 기본 폴더입니다.", PERSONAL_ADV, del = "none"),

    // ---- 메신저 ----
    Rule("^/kakaotalkdownload$|^/(download|pictures|dcim|movies|documents)/kakaotalk$", PERSONAL, "카카오톡에서 저장한 파일",
        "카카오톡에서 '저장'을 누른 사진·영상·파일이 모이는 곳입니다.", "필요한 파일만 남기고 정리하세요.", cand = true, del = "contents"),
    Rule("^/telegram$|^/(download|pictures|movies|documents|music)/telegram$", PERSONAL, "텔레그램 받은 파일",
        "텔레그램에서 받은 사진·영상·파일입니다.", "필요한 파일만 남기고 정리하세요.", cand = true, del = "contents"),
    Rule("^/download$", PERSONAL, "다운로드", "인터넷과 앱에서 받은 파일이 저장되는 곳입니다. 설치 파일(.apk)과 PDF가 쌓이기 쉽습니다.",
        "설치를 마친 .apk 파일과 다 읽은 문서는 지워도 됩니다. '정리 → 큰 파일'과 함께 보면 편합니다.", cand = true, del = "none",
        why = "다운로드 폴더 자체는 지울 수 없습니다. 눌러서 안의 파일을 골라 지우세요."),

    // ---- 기타 앱 휴지통 ----
    Rule("/(\\.trash|\\.trashes|\\.recycle|\\.recyclebin|\\.trash-\\d+)$", SAFE, "다른 앱의 휴지통",
        "파일 관리자나 갤러리 앱이 지운 파일을 잠시 보관하는 폴더입니다.", "그 앱의 휴지통에서 비우는 것이 가장 안전합니다. 여기서 비워도 됩니다.",
        del = "contents", generic = true),

    // ---- 이름으로 판단 ----
    Rule("/(cache|\\.cache|caches|temp|tmp|\\.temp|\\.tmp)$", SAFE, "캐시·임시 파일", CACHE_DESC, CACHE_ADV,
        generic = true, del = "contents"),
    Rule("/(logs?|\\.logs?|crash|crashes|\\.crash)$", CAUTION, "로그 폴더", "앱 동작 기록(로그)을 담는 폴더로 보입니다.",
        "크다면 지워도 대부분 문제없습니다.", cand = true, generic = true, del = "contents"),
)

// ---------------------------------------------------------------------------
// 판단기
// ---------------------------------------------------------------------------

class Result(
    val level: Int,
    val kind: String,
    val desc: String,
    val advice: String,
    val source: String,  // rule | inherit | guess | file
    val cand: Boolean = false,
    val inherit: Boolean = false,
    val origin: Node? = null,
    val rule: Rule? = null,
    val noDel: Boolean = false,
    val why: String = "",
)

class Policy(
    val allowed: Boolean,
    val mode: String = "",
    val strong: Boolean = false,
    val reason: String = "",
    val note: String = "",
) : J {
    override fun toJson() = obj("allowed" to allowed, "mode" to mode, "strong" to strong, "reason" to reason, "note" to note)
}

class Cand(val n: Node, val r: Result)

private const val KEEP_REASON = "시스템이나 앱이 쓰는 곳이라 이 앱에서는 지울 수 없게 막아 두었습니다. 위의 안내 방법을 사용하세요."
private const val NODEL_WHY = "이 폴더는 통째로 지우면 곤란해서 막아 두었습니다. 눌러서 안의 항목을 골라 지우세요."
private const val TREE_WHY = "이 폴더와 그 안의 항목은 직접 지우면 문제가 생길 수 있어 막아 두었습니다. 위의 안내대로 정리하세요."

class Classifier(private val root: String) {
    private val cache = HashMap<Node, Result>()
    private val paths = HashMap<Node, String>()

    @Synchronized
    fun path(n: Node): String = pathL(n)

    private fun pathL(n: Node): String = paths.getOrPut(n) {
        val p = n.parent
        if (p == null) n.name else pathL(p).trimEnd('/') + "/" + n.name
    }

    /** 규칙 비교용: 저장공간 기준 상대 경로, 소문자, 루트는 "" */
    fun rel(path: String): String {
        val r = root.trimEnd('/')
        val p = if (path == r) "" else if (path.startsWith("$r/")) path.substring(r.length) else path
        return p.lowercase().trimEnd('/')
    }

    @Synchronized
    fun classify(n: Node): Result = classifyL(n)

    private fun classifyL(n: Node): Result {
        cache[n]?.let { return it }
        val parent = n.parent?.let { classifyL(it) }
        val underKeep = parent != null && parent.level == KEEP
        val p = rel(pathL(n))
        var res: Result? = null
        for (r in RULES) {
            if (r.generic && underKeep) continue
            if (r.rx.containsMatchIn(p)) {
                res = Result(r.level, r.kind, r.desc, r.advice, "rule", r.cand, r.inherit, n, r)
                break
            }
        }
        if (res == null) {
            res = if (parent != null && parent.inherit)
                Result(parent.level, parent.kind, parent.desc, parent.advice, "inherit", false, true, parent.origin, parent.rule)
            else guess(n)
        }
        cache[n] = res
        return res
    }

    private fun guess(n: Node): Result {
        val total = n.comp.sum()
        fun g(lv: Int, kind: String, desc: String, adv: String) = Result(lv, kind, desc, adv, "guess", origin = n)
        if (total == 0L) {
            return if (n.nFiles == 0L) g(UNKNOWN, "빈 폴더", "파일이 없는 폴더입니다.", "용량을 거의 차지하지 않으니 그대로 둬도 됩니다.")
            else g(UNKNOWN, "작은 파일 모음", "용량이 거의 없는 파일만 있습니다.", "정리해도 공간 이득이 거의 없습니다.")
        }
        val t = total.toDouble()
        val media = (n.comp[0] + n.comp[1] + n.comp[2] + n.comp[3]) / t
        return when {
            media >= 0.6 -> g(PERSONAL, "개인 파일로 보임 (사진·영상·문서 위주)", "알려진 폴더가 아니고, 내용 대부분이 사진·영상·음악·문서입니다.",
                "직접 찍거나 받은 파일일 가능성이 큽니다. 필요한지 직접 확인하고, 지우기 전에 백업을 권장합니다.")
            n.comp[5] / t >= 0.5 -> g(CAUTION, "앱 설치 파일·앱 데이터로 보임", ".apk 같은 앱 설치 파일이나 앱 데이터가 대부분입니다.",
                "이미 설치를 마친 .apk 파일이라면 지워도 됩니다.")
            n.comp[4] / t >= 0.5 -> g(CAUTION, "압축 파일 위주", "압축 파일이 대부분입니다.", "이미 압축을 풀었다면 지워도 되는 경우가 많습니다.")
            else -> g(UNKNOWN, "알 수 없음", "알려진 폴더가 아니고, 파일 구성으로도 판단하기 어렵습니다.",
                "'파일 구성'과 폴더 이름을 보고 판단하세요. 무엇인지 모르는 폴더는 지우지 않는 것이 안전합니다.")
        }
    }

    @Synchronized
    fun classifyFile(name: String, n: Node): Result = classifyFileL(name, n)

    private fun classifyFileL(name: String, n: Node): Result {
        val low = name.lowercase()
        val ext = extOf(name)
        fun f(lv: Int, kind: String, desc: String, adv: String, cand: Boolean, noDel: Boolean = false, why: String = "") =
            Result(lv, kind, desc, adv, "file", cand, noDel = noDel, why = why)
        if (low.startsWith(".trashed-")) return f(SAFE, "갤러리 휴지통 파일",
            "갤러리 앱에서 지운 사진·영상으로, 보통 30일 뒤 자동으로 지워집니다.", "갤러리 앱의 휴지통에서 비우면 바로 공간이 생깁니다.", true)
        if (low.startsWith(".pending-")) return f(SAFE, "저장하다 만 임시 파일", "저장 도중 멈춰 남은 임시 파일입니다.", "지워도 됩니다.", true)
        val parent = classifyL(n)
        if (ext == "apk" || ext == "apks" || ext == "xapk") return f(CAUTION, "앱 설치 파일 (.apk)",
            "앱을 설치할 때 쓰는 파일입니다.", "이미 설치한 앱이라면 지워도 됩니다(앱은 그대로 남습니다).", true)
        if (parent.level == PERSONAL && ext in setOf("zip", "rar", "7z", "alz", "egg")) return f(CAUTION, "압축 파일",
            "여러 파일을 묶은 압축 파일입니다.", "이미 압축을 풀어서 쓰고 있다면 지워도 됩니다.", true)
        if (ext == "tmp" || ext == "temp") return f(SAFE, "임시 파일", "앱이 잠깐 쓰려고 만든 파일입니다.", "지워도 됩니다.", true)
        return Result(parent.level, parent.kind, parent.desc, parent.advice, "inherit", origin = parent.origin, rule = parent.rule)
    }

    // ---------------------------------------------------------------------
    // 삭제(휴지통) 정책
    // ---------------------------------------------------------------------

    @Synchronized
    fun policy(n: Node): Policy {
        if (n.parent == null) return Policy(false, reason = "분석을 시작한 위치 자체는 지울 수 없습니다. 안의 항목을 골라 지우세요.")
        val r = classifyL(n)
        if (r.level == KEEP) return Policy(false, reason = KEEP_REASON)
        r.rule?.let { rule ->
            if (r.source == "rule" && rule.del == "none") return Policy(false, reason = rule.why.ifEmpty { if (rule.tree) TREE_WHY else NODEL_WHY })
            if (r.source == "inherit" && rule.tree) return Policy(false, reason = rule.why.ifEmpty { TREE_WHY })
        }
        val mode = if (r.source == "rule" && r.rule?.del == "contents") "contents" else "folder"
        val (block, blockN, warn) = inside(n)
        if (block != null && blockN != null) return Policy(false,
            reason = "안에 '${block.kind}'(${blockN.name})이(가) 들어 있어 통째로 지울 수 없게 막아 두었습니다. 눌러서 다른 항목을 골라 지우세요.")
        return Policy(true, mode, strong = r.level != SAFE || warn.isNotEmpty(),
            note = if (warn.isEmpty()) "" else "안에 함께 들어 있는 항목: " + warn.joinToString(", "))
    }

    /** 하위 폴더 중 보호 대상(막힘)과 주의 항목 찾기 (1MB 이상만) */
    private fun inside(n: Node): Triple<Result?, Node?, List<String>> {
        val warn = ArrayList<String>()
        val seen = HashSet<String>()
        val st = ArrayList(n.children)
        while (st.isNotEmpty()) {
            val x = st.removeAt(st.size - 1)
            if (x.size < FILE_MIN) continue
            val r = classifyL(x)
            val rule = r.rule
            if (r.source == "rule" && rule != null) {
                if ((r.level == KEEP && !rule.generic) || rule.tree) return Triple(r, x, warn)
                if (r.level != SAFE && seen.add(r.kind) && warn.size < 4) warn.add("${r.kind} ${humanSize(x.size)}")
            }
            st.addAll(x.children)
        }
        return Triple(null, null, warn)
    }

    @Synchronized
    fun filePolicy(name: String, n: Node): Policy {
        val r = classifyFileL(name, n)
        if (r.level == KEEP) return Policy(false, reason = KEEP_REASON)
        if (r.noDel) return Policy(false, reason = r.why)
        val rule = r.rule
        if (r.source == "inherit" && rule != null && rule.tree) return Policy(false, reason = rule.why.ifEmpty { TREE_WHY })
        return Policy(true, "file", strong = r.level != SAFE)
    }

    /** 알려진 정리 대상 (가장 바깥쪽 하나만). 안쪽에 판단이 다른 폴더가 있으면 나눠서 보여 줌 */
    @Synchronized
    fun candidates(root: Node, minSize: Long = FILE_MIN): List<Cand> {
        fun hasOverride(n: Node): Boolean {
            val lv = classifyL(n).level
            val st = ArrayList(n.children)
            while (st.isNotEmpty()) {
                val x = st.removeAt(st.size - 1)
                if (x.size < minSize) continue
                val xr = classifyL(x)
                if (xr.source == "rule" && xr.level != lv) return true
                st.addAll(x.children)
            }
            return false
        }
        val out = ArrayList<Cand>()
        val stack = ArrayList<Pair<Node, Boolean>>()
        stack.add(root to false)
        while (stack.isNotEmpty()) {
            val (n, forced) = stack.removeAt(stack.size - 1)
            if (n.size < minSize) continue
            val r = classifyL(n)
            if (n !== root && ((r.source == "rule" && r.cand) || forced)) {
                if (forced && (r.level == KEEP || r.level == UNKNOWN)) continue
                if (!hasOverride(n)) {
                    out.add(Cand(n, r)); continue
                }
                n.children.forEach { stack.add(it to true) }
                continue
            }
            n.children.forEach { stack.add(it to false) }
        }
        return out.sortedByDescending { it.n.size }
    }
}

/** 용량이 실제로 몰려 있는 폴더 (큰 하위 폴더 하나가 절반 이상인 상위 폴더는 제외) */
fun hotspots(root: Node, limit: Int): List<Node> {
    val thr = maxOf(20 * FILE_MIN, root.size / 500)
    val out = ArrayList<Node>()
    val stack = arrayListOf(root)
    while (stack.isNotEmpty()) {
        val n = stack.removeAt(stack.size - 1)
        var dominant = false
        for (c in n.children) if (c.size >= thr) {
            stack.add(c)
            if (c.size * 2 >= n.size) dominant = true
        }
        if (n !== root && n.size >= thr && !dominant) out.add(n)
    }
    return out.sortedByDescending { it.size }.take(limit)
}
