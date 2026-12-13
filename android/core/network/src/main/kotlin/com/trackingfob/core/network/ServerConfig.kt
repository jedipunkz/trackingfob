package com.trackingfob.core.network

import kotlinx.coroutines.flow.Flow
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull

/** The server URL entered on the login / settings screen. */
interface ServerConfig {
    val serverUrl: Flow<HttpUrl?>

    /** Current value for use on OkHttp threads. */
    fun currentServerUrl(): HttpUrl?

    suspend fun setServerUrl(url: HttpUrl)
}

object ServerUrls {
    /**
     * Normalizes user input to the server root URL, e.g. "example.com" ->
     * "https://example.com/". A trailing "/api/v1" is removed because the API paths already
     * contain it. Returns null for anything that is not an https URL (cleartext is disabled,
     * design 7.2).
     */
    fun normalize(input: String): HttpUrl? {
        var text = input.trim()
        if (text.isEmpty()) return null
        if (!text.contains("://")) text = "https://$text"
        val url = text.toHttpUrlOrNull() ?: return null
        if (url.scheme != "https") return null
        if (url.username.isNotEmpty() || url.password.isNotEmpty()) return null
        var path = url.encodedPath.trimEnd('/')
        if (path.endsWith("/api/v1")) path = path.removeSuffix("/api/v1")
        return url.newBuilder()
            .encodedPath("$path/")
            .query(null)
            .fragment(null)
            .build()
    }
}
