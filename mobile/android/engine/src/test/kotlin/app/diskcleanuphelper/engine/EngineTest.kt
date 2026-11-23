package app.diskcleanuphelper.engine

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import java.io.File
import java.nio.file.Files
import kotlin.random.Random
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class FakePlatform(root: File, data: File) : Platform {
    override val storageRoot = root.path
    override val dataDir = data
    override val versionName = "test"
    override fun storageStats() = 128L * 1024 * 1024 * 1024 to 20L * 1024 * 1024 * 1024
    override fun hasFileAccess() = true
    override fun requestFileAccess() {}
    override fun hasUsageAccess() = false
    override fun requestUsageAccess() {}
    override fun installedApps(withIcons: Boolean) = emptyList<AppInfo>()
    override fun installedPackages() = setOf("com.kakao.talk")
    override fun uninstall(pkg: String) {}
    override fun openAppDetails(pkg: String) {}
    override fun openStorageSettings() {}
    override fun openFile(path: String) {}
    override fun mediaChanged(paths: List<String>) {}
    override fun isSystemDark() = false
    override fun sdk() = 34
}

class EngineTest {
    private fun mk(root: File, rel: String, size: Int, random: Boolean = true): File {
        val f = File(root, rel)
        f.parentFile.mkdirs()
        f.writeBytes(if (random) Random.nextBytes(size) else ByteArray(size))
        return f
    }

    private fun setup(): Pair<Engine, File> {
        val tmp = Files.createTempDirectory("dch").toFile()
        val root = File(tmp, "sdcard").apply { mkdirs() }
        mk(root, "DCIM/Camera/IMG_1.jpg", 3_000_000)
        mk(root, "DCIM/.thumbnails/t1.jpg", 1_500_000)
        mk(root, "DCIM/.thumbnails/t2.jpg", 600_000)
        mk(root, "Pictures/Screenshots/s1.png", 1_200_000)
        val photo = mk(root, "Pictures/KakaoTalk/photo.jpg", 2_000_000)
        photo.copyTo(File(root, "Download/photo (1).jpg"))
        mk(root, "Download/app-release.apk", 4_000_000)
        mk(root, "Android/media/com.kakao.talk/x.dat", 1_100_000)
        mk(root, "Android/media/com.oldgame.app/cache.bin", 2_500_000)
        mk(root, "Android/data/com.app/files/a", 2_000_000)
        mk(root, "Music/song.mp3", 1_300_000)
        return Engine(FakePlatform(root, File(tmp, "data"))) to root
    }

    private fun call(e: Engine, m: String, args: String = "{}"): JsonObject {
        val r = JSON.parseToJsonElement(e.callJson(m, args)).jsonObject
        assertTrue(r["ok"]!!.jsonPrimitive.boolean, "call $m failed: ${r["error"]}")
        return r
    }

    private fun data(e: Engine, m: String, args: String = "{}") = call(e, m, args)["data"]!!

    private fun scan(e: Engine) {
        data(e, "scan")
        repeat(200) {
            if (data(e, "progress").jsonObject["state"]!!.jsonPrimitive.content == "done") return
            Thread.sleep(50)
        }
        error("scan timeout")
    }

    private fun findId(e: Engine, path: List<String>): Int {
        var id = 0
        for (name in path) {
            val rows = data(e, "children", """{"id":$id}""").jsonObject["rows"]!!.jsonArray
            id = rows.first { it.jsonObject["name"]!!.jsonPrimitive.content == name }.jsonObject["id"]!!.jsonPrimitive.int
        }
        return id
    }

    private fun policyOf(e: Engine, path: List<String>): JsonObject =
        data(e, "node", """{"id":${findId(e, path)}}""").jsonObject["del"]!!.jsonObject

    @Test
    fun rulesAndPolicies() {
        val (e, _) = setup()
        scan(e)
        assertFalse(policyOf(e, listOf("DCIM", "Camera"))["allowed"]!!.jsonPrimitive.boolean, "camera folder itself is blocked")
        assertEquals("contents", policyOf(e, listOf("DCIM", ".thumbnails"))["mode"]!!.jsonPrimitive.content)
        assertFalse(policyOf(e, listOf("Download"))["allowed"]!!.jsonPrimitive.boolean, "download folder itself is blocked")
        assertFalse(policyOf(e, listOf("Android"))["allowed"]!!.jsonPrimitive.boolean)
        val kakao = data(e, "node", """{"id":${findId(e, listOf("Pictures", "KakaoTalk"))}}""").jsonObject
        assertEquals("카카오톡에서 저장한 파일", kakao["judg"]!!.jsonObject["kind"]!!.jsonPrimitive.content)
        val left = data(e, "leftovers").jsonObject["rows"]!!.jsonArray
        assertEquals(listOf("com.oldgame.app"), left.map { it.jsonObject["name"]!!.jsonPrimitive.content })
    }

    @Test
    fun deleteRestoreRoundTrip() {
        val (e, root) = setup()
        scan(e)
        val thumbs = findId(e, listOf("DCIM", ".thumbnails"))
        val before = data(e, "summary").jsonObject["root"]!!.jsonObject["size"]!!.jsonPrimitive.long
        val r = data(e, "delete", """{"ids":[$thumbs],"source":"test"}""").jsonObject
        assertEquals(2_100_000, r["freed"]!!.jsonPrimitive.long)
        assertTrue(File(root, "DCIM/.thumbnails").isDirectory, "folder kept in contents mode")
        assertEquals(0, File(root, "DCIM/.thumbnails").list()!!.size)
        val after = data(e, "summary").jsonObject["root"]!!.jsonObject["size"]!!.jsonPrimitive.long
        assertTrue(after >= before - 2_100_000 && after < before, "tree updated (trash counted inside root)")
        val hist = data(e, "history").jsonArray
        val act = hist[0].jsonObject
        assertEquals(2, act["items"]!!.jsonArray[0].jsonObject["inTrash"]!!.jsonPrimitive.int)
        val rr = data(e, "restore", """{"action":"${act["id"]!!.jsonPrimitive.content}"}""").jsonObject
        assertEquals(2, rr["restored"]!!.jsonPrimitive.int)
        assertTrue(File(root, "DCIM/.thumbnails/t1.jpg").exists())
        // 파일 삭제 → 휴지통 비우기
        val apk = data(e, "files").jsonArray.first { it.jsonObject["name"]!!.jsonPrimitive.content == "app-release.apk" }.jsonObject
        data(e, "delete", """{"files":[${apk["id"]!!.jsonPrimitive.int}]}""")
        assertFalse(File(root, "Download/app-release.apk").exists())
        assertTrue(data(e, "trashInfo").jsonObject["size"]!!.jsonPrimitive.long >= 4_000_000)
        data(e, "emptyTrash")
        assertEquals(0, data(e, "trashInfo").jsonObject["size"]!!.jsonPrimitive.long)
    }

    @Test
    fun duplicates() {
        val (e, _) = setup()
        scan(e)
        data(e, "dupsStart", """{"minMB":1}""")
        var d: JsonObject = JsonObject(emptyMap())
        repeat(200) {
            d = data(e, "dups").jsonObject
            if (d["state"]!!.jsonPrimitive.content == "완료") return@repeat
            Thread.sleep(50)
        }
        val groups = d["groups"] as JsonArray
        assertEquals(1, groups.size)
        val files = groups[0].jsonObject["files"]!!.jsonArray.map { it.jsonObject }
        val keep = files.first { (it["keep"] as JsonPrimitive).boolean }
        assertEquals("photo.jpg", keep["name"]!!.jsonPrimitive.content, "keeps the original, not the downloaded copy")
    }
}
