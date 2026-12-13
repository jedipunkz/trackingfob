package com.trackingfob.core.ui

import androidx.compose.runtime.staticCompositionLocalOf

/** Platform actions provided by the activity, so feature UI code stays plain Compose. */
interface PlatformActions {
    /** Opens [url] in a Custom Tab (design 5.3: original article link). */
    fun openUrl(url: String)

    /** Copies [text] to the clipboard marked as sensitive (one-time invite codes). */
    fun copySensitive(label: String, text: String)
}

val LocalPlatformActions = staticCompositionLocalOf<PlatformActions> {
    error("PlatformActions not provided")
}
