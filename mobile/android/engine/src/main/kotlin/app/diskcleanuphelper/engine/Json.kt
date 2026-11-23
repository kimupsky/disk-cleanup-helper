package app.diskcleanuphelper.engine

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull
import java.io.File

/** 화면과 주고받는 JSON 을 간단히 만들기 위한 도우미 */
internal val JSON = Json { ignoreUnknownKeys = true; prettyPrint = false }

internal fun toJ(v: Any?): JsonElement = when (v) {
    null -> JsonNull
    is JsonElement -> v
    is String -> JsonPrimitive(v)
    is Number -> JsonPrimitive(v)
    is Boolean -> JsonPrimitive(v)
    is Map<*, *> -> JsonObject(v.entries.associate { it.key.toString() to toJ(it.value) })
    is Iterable<*> -> JsonArray(v.map { toJ(it) })
    is Array<*> -> JsonArray(v.map { toJ(it) })
    is J -> v.toJson()
    else -> JsonPrimitive(v.toString())
}

/** JSON 으로 바뀌는 객체 */
internal interface J {
    fun toJson(): JsonElement
}

internal fun obj(vararg p: Pair<String, Any?>): JsonObject = JsonObject(p.filter { it.second !== Skip }.associate { it.first to toJ(it.second) })

/** obj() 에서 이 값이면 키를 빼고 만듦 */
internal object Skip

internal fun JsonObject.str(k: String, def: String = ""): String = (this[k] as? JsonPrimitive)?.contentOrNull ?: def
internal fun JsonObject.int(k: String, def: Int = -1): Int = (this[k] as? JsonPrimitive)?.intOrNull ?: def
internal fun JsonObject.long(k: String, def: Long = 0): Long = (this[k] as? JsonPrimitive)?.longOrNull ?: def
internal fun JsonObject.bool(k: String, def: Boolean = false): Boolean = (this[k] as? JsonPrimitive)?.booleanOrNull ?: def
internal fun JsonObject.ints(k: String): List<Int> =
    (this[k] as? JsonArray)?.mapNotNull { (it as? JsonPrimitive)?.intOrNull } ?: emptyList()

internal fun readJsonFile(f: File): JsonElement? = try {
    if (f.exists()) JSON.parseToJsonElement(f.readText()) else null
} catch (e: Exception) {
    null
}

/** 임시 파일에 쓴 뒤 바꿔치기 (쓰다가 꺼져도 망가지지 않게) */
internal fun writeJsonFile(f: File, v: JsonElement) {
    f.parentFile?.mkdirs()
    val tmp = File(f.path + ".tmp")
    tmp.writeText(JSON.encodeToString(JsonElement.serializer(), v))
    if (!tmp.renameTo(f)) {
        f.delete()
        tmp.renameTo(f)
    }
}

internal fun JsonElement?.arr(): JsonArray = (this as? JsonArray) ?: JsonArray(emptyList())
internal fun JsonElement.s(): String = jsonPrimitive.contentOrNull ?: ""

/** 화면에 보여 줄 오류 */
class ApiError(val code: Int, message: String) : Exception(message)

internal fun humanSize(n: Long): String {
    var f = n.toDouble()
    val units = arrayOf("B", "KB", "MB", "GB", "TB")
    var i = 0
    while (f >= 1024 && i < units.size - 1) {
        f /= 1024; i++
    }
    return if (i < 2 || f >= 100) "%.0f %s".format(f, units[i]) else "%.1f %s".format(f, units[i])
}

internal fun JsonElement?.arrayOrEmpty() = (this as? JsonArray)?.jsonArray ?: JsonArray(emptyList())
