package app.diskcleanuphelper

import android.app.Activity
import android.app.AppOpsManager
import android.app.usage.StorageStatsManager
import android.app.usage.UsageStatsManager
import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.content.pm.ApplicationInfo
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.Canvas
import android.media.MediaScannerConnection
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.os.Process
import android.os.StatFs
import android.os.storage.StorageManager
import android.provider.Settings
import android.util.Base64
import android.webkit.MimeTypeMap
import androidx.core.content.FileProvider
import app.diskcleanuphelper.engine.AppInfo
import app.diskcleanuphelper.engine.Platform
import java.io.ByteArrayOutputStream
import java.io.File

/** 실제 Android 기기에서 쓰는 기능 모음 */
class AndroidPlatform(private val act: Activity) : Platform {
    private val ctx: Context = act.applicationContext
    private val pm: PackageManager = ctx.packageManager

    override val storageRoot: String = Environment.getExternalStorageDirectory().absolutePath
    override val dataDir: File = ctx.filesDir
    override val versionName: String = try {
        pm.getPackageInfo(ctx.packageName, 0).versionName ?: ""
    } catch (_: Exception) { "" }

    override fun storageStats(): Pair<Long, Long> {
        // 시스템 영역을 포함한 실제 기기 용량 (설정 앱과 같은 값)
        try {
            val ssm = ctx.getSystemService(StorageStatsManager::class.java)
            return ssm.getTotalBytes(StorageManager.UUID_DEFAULT) to ssm.getFreeBytes(StorageManager.UUID_DEFAULT)
        } catch (_: Exception) {}
        val st = StatFs(storageRoot)
        return st.totalBytes to st.availableBytes
    }

    override fun hasFileAccess(): Boolean =
        if (Build.VERSION.SDK_INT >= 30) Environment.isExternalStorageManager()
        else ctx.checkSelfPermission(android.Manifest.permission.WRITE_EXTERNAL_STORAGE) == PackageManager.PERMISSION_GRANTED

    override fun requestFileAccess() = ui {
        if (Build.VERSION.SDK_INT >= 30) {
            val i = Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION, Uri.parse("package:" + ctx.packageName))
            if (!start(i)) start(Intent(Settings.ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION))
        } else {
            act.requestPermissions(arrayOf(android.Manifest.permission.READ_EXTERNAL_STORAGE, android.Manifest.permission.WRITE_EXTERNAL_STORAGE), 1)
        }
    }

    override fun hasUsageAccess(): Boolean {
        val ops = ctx.getSystemService(AppOpsManager::class.java)
        @Suppress("DEPRECATION")
        val mode = if (Build.VERSION.SDK_INT >= 29) ops.unsafeCheckOpNoThrow(AppOpsManager.OPSTR_GET_USAGE_STATS, Process.myUid(), ctx.packageName)
        else ops.checkOpNoThrow(AppOpsManager.OPSTR_GET_USAGE_STATS, Process.myUid(), ctx.packageName)
        return mode == AppOpsManager.MODE_ALLOWED
    }

    override fun requestUsageAccess() = ui {
        if (!start(Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS, Uri.parse("package:" + ctx.packageName))))
            start(Intent(Settings.ACTION_USAGE_ACCESS_SETTINGS))
    }

    override fun installedApps(withIcons: Boolean): List<AppInfo> {
        val usage = hasUsageAccess()
        val ssm = ctx.getSystemService(StorageStatsManager::class.java)
        val lastUsed = HashMap<String, Long>()
        if (usage) try {
            val usm = ctx.getSystemService(UsageStatsManager::class.java)
            val now = System.currentTimeMillis()
            usm.queryAndAggregateUsageStats(now - 2L * 365 * 86400_000, now).forEach { (k, v) ->
                if (v.lastTimeUsed > 0) lastUsed[k] = v.lastTimeUsed / 1000
            }
        } catch (_: Exception) {}
        val me = Process.myUserHandle()
        val out = ArrayList<AppInfo>()
        @Suppress("DEPRECATION")
        val pkgs = pm.getInstalledPackages(0)
        for (p in pkgs) {
            val ai = p.applicationInfo ?: continue
            if (p.packageName == ctx.packageName) continue
            val launchable = pm.getLaunchIntentForPackage(p.packageName) != null
            val system = (ai.flags and ApplicationInfo.FLAG_SYSTEM) != 0 && (ai.flags and ApplicationInfo.FLAG_UPDATED_SYSTEM_APP) == 0
            if (system && !launchable) continue   // 보이지 않는 시스템 구성요소는 제외
            var a = 0L; var d = 0L; var c = 0L
            if (usage) try {
                val s = ssm.queryStatsForPackage(ai.storageUuid, p.packageName, me)
                a = s.appBytes; d = s.dataBytes - s.cacheBytes; c = s.cacheBytes
                if (d < 0) d = 0
            } catch (_: Exception) {}
            val label = try { pm.getApplicationLabel(ai).toString() } catch (_: Exception) { p.packageName }
            out.add(AppInfo(p.packageName, label, p.versionName ?: "", system, p.firstInstallTime / 1000, p.lastUpdateTime / 1000,
                a, d, c, lastUsed[p.packageName] ?: 0, if (withIcons) icon(ai) else ""))
        }
        return out
    }

    private fun icon(ai: ApplicationInfo): String = try {
        val dr = pm.getApplicationIcon(ai)
        val size = 96
        val bmp = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        dr.setBounds(0, 0, size, size); dr.draw(Canvas(bmp))
        val bo = ByteArrayOutputStream()
        bmp.compress(Bitmap.CompressFormat.PNG, 100, bo)
        "data:image/png;base64," + Base64.encodeToString(bo.toByteArray(), Base64.NO_WRAP)
    } catch (_: Exception) { "" }

    override fun installedPackages(): Set<String> {
        @Suppress("DEPRECATION")
        return pm.getInstalledPackages(PackageManager.MATCH_UNINSTALLED_PACKAGES).map { it.packageName }.toSet()
    }

    override fun uninstall(pkg: String) = ui {
        @Suppress("DEPRECATION")
        start(Intent(Intent.ACTION_DELETE, Uri.parse("package:$pkg")))
    }

    override fun openAppDetails(pkg: String) = ui {
        start(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:$pkg")))
    }

    override fun openStorageSettings() = ui {
        if (!start(Intent(StorageManager.ACTION_MANAGE_STORAGE))) start(Intent(Settings.ACTION_INTERNAL_STORAGE_SETTINGS))
    }

    override fun openFile(path: String) = ui {
        val f = File(path)
        val uri = FileProvider.getUriForFile(ctx, ctx.packageName + ".files", f)
        val type = MimeTypeMap.getSingleton().getMimeTypeFromExtension(f.extension.lowercase()) ?: "*/*"
        val i = Intent(Intent.ACTION_VIEW).setDataAndType(uri, type).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        start(Intent.createChooser(i, f.name))
    }

    override fun mediaChanged(paths: List<String>) {
        if (paths.isEmpty()) return
        // 갤러리 등의 미디어 목록을 새로 고침 (지운 경로와 되돌린 경로 모두)
        MediaScannerConnection.scanFile(ctx, paths.take(2000).toTypedArray(), null, null)
    }

    override fun isSystemDark(): Boolean =
        (act.resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES

    override fun sdk(): Int = Build.VERSION.SDK_INT

    private fun ui(block: () -> Unit) = act.runOnUiThread(block)
    private fun start(i: Intent): Boolean = try { act.startActivity(i); true } catch (_: ActivityNotFoundException) { false } catch (_: SecurityException) { false }
}
