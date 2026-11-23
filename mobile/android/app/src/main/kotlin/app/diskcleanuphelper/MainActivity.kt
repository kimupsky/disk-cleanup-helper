package app.diskcleanuphelper

import android.annotation.SuppressLint
import android.content.res.Configuration
import android.graphics.Color
import android.os.Bundle
import android.view.ViewGroup
import android.webkit.JavascriptInterface
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.ComponentActivity
import androidx.activity.OnBackPressedCallback
import androidx.activity.SystemBarStyle
import androidx.activity.enableEdgeToEdge
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.webkit.WebSettingsCompat
import androidx.webkit.WebViewFeature
import app.diskcleanuphelper.engine.Engine
import org.json.JSONObject
import java.util.concurrent.Executors

class MainActivity : ComponentActivity() {
    private lateinit var web: WebView
    private lateinit var engine: Engine
    private val pool = Executors.newFixedThreadPool(4)
    private var lastDark: Boolean? = null

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        engine = Engine(AndroidPlatform(this))

        web = WebView(this).apply {
            layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
            setBackgroundColor(if (isDark()) Color.parseColor("#121417") else Color.parseColor("#F4F3EF"))
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.allowFileAccess = false   // android_asset 은 예외로 열림
            settings.allowContentAccess = false
            settings.textZoom = 100
            if (WebViewFeature.isFeatureSupported(WebViewFeature.ALGORITHMIC_DARKENING))
                WebSettingsCompat.setAlgorithmicDarkeningAllowed(settings, false)   // 다크 모드는 화면이 직접 처리
            webViewClient = object : WebViewClient() {
                // 앱 안의 화면 파일 말고 다른 주소로는 이동하지 않음 (인터넷 권한 없음)
                override fun shouldOverrideUrlLoading(view: WebView, req: WebResourceRequest) =
                    !req.url.toString().startsWith("file:///android_asset/")
            }
            addJavascriptInterface(Bridge(), "Native")
        }
        setContentView(web)

        // 상태 표시줄 · 내비게이션 바 영역만큼 여백
        ViewCompat.setOnApplyWindowInsetsListener(web) { v, insets ->
            val b = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
            v.setPadding(b.left, b.top, b.right, b.bottom)
            insets
        }

        onBackPressedDispatcher.addCallback(this, object : OnBackPressedCallback(true) {
            override fun handleOnBackPressed() {
                web.evaluateJavascript("window.onNativeBack ? onNativeBack() : false") { r ->
                    if (r != "true") { isEnabled = false; onBackPressedDispatcher.onBackPressed(); isEnabled = true }
                }
            }
        })

        lastDark = isDark()
        web.loadUrl("file:///android_asset/web/index.html")
    }

    override fun onResume() {
        super.onResume()
        if (::web.isInitialized) web.evaluateJavascript("window.onNativeResume && onNativeResume()", null)
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        val d = isDark()
        if (d != lastDark) { lastDark = d; web.evaluateJavascript("window.onNativeTheme && onNativeTheme($d)", null) }
    }

    override fun onDestroy() {
        pool.shutdownNow()
        web.destroy()
        super.onDestroy()
    }

    private fun isDark() = (resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES

    /** 화면(JS)에서 부르는 통로: Native.call(id, method, argsJson) → window.__nativeCb(id, json) */
    inner class Bridge {
        @JavascriptInterface
        fun call(id: String, method: String, args: String) {
            pool.execute {
                val out = engine.callJson(method, args)
                val js = "window.__nativeCb(${JSONObject.quote(id)}, ${JSONObject.quote(out)})"
                runOnUiThread { if (!isDestroyed) web.evaluateJavascript(js, null) }
            }
        }

        @JavascriptInterface
        fun setBars(dark: Boolean, color: String) {
            runOnUiThread {
                // 상태 표시줄 아이콘 색을 화면 테마에 맞춤
                val style = if (dark) SystemBarStyle.dark(Color.TRANSPARENT) else SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT)
                enableEdgeToEdge(style, style)
                window.decorView.setBackgroundColor(if (dark) Color.parseColor("#121417") else Color.parseColor("#F4F3EF"))
                web.setBackgroundColor(if (dark) Color.parseColor("#121417") else Color.parseColor("#F4F3EF"))
            }
        }
    }
}
