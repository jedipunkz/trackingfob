package com.trackingfob.feature.reader

import android.webkit.WebResourceRequest
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.viewinterop.AndroidView

/**
 * Shows the server-sanitized entry HTML (design 5.1: WebView with JavaScript disabled).
 * Links are not followed inside the WebView; they are handed to [onOpenLink] (Custom Tabs).
 */
@Composable
fun EntryWebView(
    html: String,
    baseUrl: String,
    onOpenLink: (String) -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = MaterialTheme.colorScheme
    val document = wrapHtml(html, colors.onSurface, colors.surface, colors.primary)
    val openLink = rememberUpdatedState(onOpenLink)
    AndroidView(
        modifier = modifier,
        factory = { context ->
            WebView(context).apply {
                settings.javaScriptEnabled = false
                settings.allowFileAccess = false
                settings.allowContentAccess = false
                settings.domStorageEnabled = false
                settings.setGeolocationEnabled(false)
                settings.mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
                settings.setSupportMultipleWindows(false)
                setBackgroundColor(android.graphics.Color.TRANSPARENT)
                webViewClient = object : WebViewClient() {
                    override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                        val url = request.url
                        if (url.scheme == "http" || url.scheme == "https") openLink.value(url.toString())
                        return true
                    }
                }
            }
        },
        update = { webView ->
            // Avoid reloading (and losing the scroll position) when nothing changed.
            if (webView.tag != document) {
                webView.tag = document
                webView.loadDataWithBaseURL(baseUrl, document, "text/html", "utf-8", null)
            }
        },
        onRelease = { it.destroy() },
    )
}

private fun wrapHtml(body: String, text: Color, background: Color, link: Color): String = """
    <!DOCTYPE html>
    <html><head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <style>
      body { color: ${text.css()}; background: ${background.css()}; font-family: sans-serif;
             line-height: 1.7; margin: 0; padding: 0 16px 32px; overflow-wrap: anywhere; }
      a { color: ${link.css()}; }
      img, video, iframe { max-width: 100%; height: auto; }
      pre { overflow-x: auto; white-space: pre-wrap; }
      table { display: block; overflow-x: auto; }
      blockquote { margin-left: 0; padding-left: 12px; border-left: 3px solid ${link.css()}; }
    </style>
    </head><body>$body</body></html>
""".trimIndent()

private fun Color.css(): String = String.format("#%06X", toArgb() and 0xFFFFFF)
