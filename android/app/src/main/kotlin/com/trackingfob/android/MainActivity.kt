package com.trackingfob.android

import android.content.ActivityNotFoundException
import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.os.PersistableBundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.browser.customtabs.CustomTabsIntent
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import com.trackingfob.core.ui.LocalPlatformActions
import com.trackingfob.core.ui.PlatformActions
import com.trackingfob.core.ui.TrackingfobTheme
import dagger.hilt.android.AndroidEntryPoint

@AndroidEntryPoint
class MainActivity : ComponentActivity(), PlatformActions {

    /** URL received through the share sheet (design 5.3: add subscription). */
    private var sharedUrl by mutableStateOf<String?>(null)

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        if (savedInstanceState == null) sharedUrl = intent.sharedUrl()
        setContent {
            TrackingfobTheme {
                CompositionLocalProvider(LocalPlatformActions provides this) {
                    TrackingfobApp(sharedUrl = sharedUrl, onSharedUrlConsumed = { sharedUrl = null })
                }
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        intent.sharedUrl()?.let { sharedUrl = it }
    }

    override fun openUrl(url: String) {
        val uri = Uri.parse(url)
        if (uri.scheme != "https" && uri.scheme != "http") return
        try {
            CustomTabsIntent.Builder().setShowTitle(true).build().launchUrl(this, uri)
        } catch (_: ActivityNotFoundException) {
            try {
                startActivity(Intent(Intent.ACTION_VIEW, uri))
            } catch (_: ActivityNotFoundException) {
                // No browser installed: nothing sensible to do.
            }
        }
    }

    override fun copySensitive(label: String, text: String) {
        val clip = ClipData.newPlainText(label, text)
        // Hides the value from the clipboard preview (invite codes are secrets).
        clip.description.extras = PersistableBundle().apply {
            putBoolean(ClipDescription.EXTRA_IS_SENSITIVE, true)
        }
        getSystemService(ClipboardManager::class.java).setPrimaryClip(clip)
    }

    private fun Intent.sharedUrl(): String? {
        if (action != Intent.ACTION_SEND || type?.startsWith("text/") != true) return null
        val text = getStringExtra(Intent.EXTRA_TEXT) ?: return null
        return SharedText.extractUrl(text)
    }
}

/** Pulls the first http(s) URL out of shared text ("Title https://example.com/..."). */
internal object SharedText {
    private val urlPattern = Regex("""https?://[^\s<>"]+""")

    fun extractUrl(text: String): String? = urlPattern.find(text)?.value?.trimEnd('.', ',', ')', '」', '』')
}
