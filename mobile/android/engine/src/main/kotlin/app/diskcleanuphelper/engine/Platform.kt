package app.diskcleanuphelper.engine

import java.io.File

/** 설치된 앱 정보 */
class AppInfo(
    val pkg: String,
    val label: String,
    val version: String,
    val system: Boolean,
    val installed: Long,      // 설치 시각(초)
    val updated: Long,
    val appBytes: Long,       // 앱 크기 (사용 정보 권한이 있을 때만)
    val dataBytes: Long,
    val cacheBytes: Long,
    val lastUsed: Long,       // 마지막 사용 시각(초), 모르면 0
    val icon: String = "",    // data:image/png;base64,...
) : J {
    override fun toJson() = obj("pkg" to pkg, "label" to label, "version" to version, "system" to system, "installed" to installed,
        "updated" to updated, "appBytes" to appBytes, "dataBytes" to dataBytes, "cacheBytes" to cacheBytes,
        "size" to appBytes + dataBytes + cacheBytes, "lastUsed" to lastUsed, "icon" to icon)
}

/** Android 기능 (실제 앱과 시험용 서버가 각각 구현) */
interface Platform {
    val storageRoot: String
    val dataDir: File
    val versionName: String
    fun storageStats(): Pair<Long, Long>          // 전체, 남은 공간
    fun hasFileAccess(): Boolean
    fun requestFileAccess()
    fun hasUsageAccess(): Boolean
    fun requestUsageAccess()
    fun installedApps(withIcons: Boolean): List<AppInfo>
    fun installedPackages(): Set<String>
    fun uninstall(pkg: String)
    fun openAppDetails(pkg: String)
    fun openStorageSettings()
    fun openFile(path: String)
    fun mediaChanged(paths: List<String>)
    fun isSystemDark(): Boolean
    fun sdk(): Int
}
