package app.diskcleanuphelper.dev

import app.diskcleanuphelper.engine.AppInfo
import app.diskcleanuphelper.engine.Engine
import app.diskcleanuphelper.engine.Platform
import com.sun.net.httpserver.HttpServer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import java.io.File
import java.net.InetSocketAddress
import java.util.concurrent.Executors

/**
 * 화면 개발용 서버: 휴대폰 대신 PC 폴더를 '저장공간'으로 써서 브라우저로 화면을 확인합니다.
 *   ./gradlew :devserver:run --args="<저장공간처럼 쓸 폴더> [포트] [앱 목록 JSON]"
 *   → 브라우저에서 http://127.0.0.1:47900 (휴대폰 크기로 보기 권장)
 */
class DevPlatform(root: File, data: File, private val appsFile: File?) : Platform {
    override val storageRoot: String = root.canonicalPath
    override val dataDir = data
    override val versionName = "dev"
    val opened = ArrayList<String>()
    override fun storageStats() = 128L * 1024 * 1024 * 1024 to 23L * 1024 * 1024 * 1024
    override fun hasFileAccess() = System.getenv("DCH_NO_ACCESS") == null
    override fun requestFileAccess() { opened.add("files") }
    override fun hasUsageAccess() = System.getenv("DCH_NO_USAGE") == null
    override fun requestUsageAccess() { opened.add("usage") }
    override fun installedApps(withIcons: Boolean): List<AppInfo> {
        val f = appsFile ?: return emptyList()
        return Json.parseToJsonElement(f.readText()).jsonArray.map {
            val o = it.jsonObject
            fun s(k: String) = o[k]?.jsonPrimitive?.content ?: ""
            fun l(k: String) = o[k]?.jsonPrimitive?.long ?: 0
            AppInfo(s("pkg"), s("label"), s("version"), o["system"]?.jsonPrimitive?.boolean ?: false, l("installed"), l("updated"),
                l("appBytes"), l("dataBytes"), l("cacheBytes"), l("lastUsed"))
        }
    }
    override fun installedPackages() = installedApps(false).map { it.pkg }.toSet()
    override fun uninstall(pkg: String) { opened.add("uninstall:$pkg") }
    override fun openAppDetails(pkg: String) { opened.add("details:$pkg") }
    override fun openStorageSettings() { opened.add("storage") }
    override fun openFile(path: String) { opened.add("open:$path") }
    override fun mediaChanged(paths: List<String>) {}
    override fun isSystemDark() = System.getenv("DCH_DARK") != null
    override fun sdk() = 34
}

fun main(args: Array<String>) {
    val root = File(args.getOrElse(0) { "." })
    val port = args.getOrElse(1) { "47900" }.toInt()
    val apps = args.getOrNull(2)?.let { File(it) }
    val web = File(System.getenv("DCH_WEB") ?: "app/src/main/assets/web")
    val data = File(System.getProperty("java.io.tmpdir"), "dch-dev-" + root.canonicalPath.hashCode())
    val engine = Engine(DevPlatform(root, data, apps))
    val srv = HttpServer.create(InetSocketAddress("127.0.0.1", port), 0)
    srv.createContext("/api/") { ex ->
        val method = ex.requestURI.path.removePrefix("/api/")
        val body = ex.requestBody.readBytes().toString(Charsets.UTF_8)
        val out = engine.callJson(method, body).toByteArray()
        ex.responseHeaders.add("Content-Type", "application/json; charset=utf-8")
        ex.sendResponseHeaders(200, out.size.toLong())
        ex.responseBody.use { it.write(out) }
    }
    srv.createContext("/") { ex ->
        var p = ex.requestURI.path.trimStart('/')
        if (p.isEmpty()) p = "index.html"
        val f = File(web, p)
        if (!f.canonicalPath.startsWith(web.canonicalPath) || !f.isFile) {
            ex.sendResponseHeaders(404, -1); ex.close(); return@createContext
        }
        val type = when (f.extension) { "html" -> "text/html"; "css" -> "text/css"; "js" -> "text/javascript"; else -> "application/octet-stream" }
        val b = f.readBytes()
        ex.responseHeaders.add("Content-Type", "$type; charset=utf-8")
        ex.sendResponseHeaders(200, b.size.toLong())
        ex.responseBody.use { it.write(b) }
    }
    srv.executor = Executors.newFixedThreadPool(8)
    srv.start()
    println("개발 서버: http://127.0.0.1:$port  (저장공간: ${root.canonicalPath})")
}

@Suppress("unused")
private fun JsonObject.flag(k: String) = this[k]?.jsonPrimitive?.boolean ?: false
