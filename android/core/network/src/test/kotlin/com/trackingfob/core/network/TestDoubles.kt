package com.trackingfob.core.network

import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import okhttp3.HttpUrl

class InMemoryTokenStore(
    access: String? = null,
    refresh: String? = null,
) : TokenStore {
    @Volatile
    override var accessToken: String? = access
        private set

    @Volatile
    var storedRefreshToken: String? = refresh
        private set

    private val session = MutableStateFlow(refresh != null)
    override val hasSession: Flow<Boolean> = session

    val isLoggedIn: Boolean get() = session.value

    override suspend fun refreshToken(): String? = storedRefreshToken

    override suspend fun saveTokens(accessToken: String, refreshToken: String) {
        this.accessToken = accessToken
        storedRefreshToken = refreshToken
        session.value = true
    }

    override suspend fun clear() {
        accessToken = null
        storedRefreshToken = null
        session.value = false
    }
}

class FixedServerConfig(var url: HttpUrl?) : ServerConfig {
    override val serverUrl: Flow<HttpUrl?> get() = MutableStateFlow(url)
    override fun currentServerUrl(): HttpUrl? = url
    override suspend fun setServerUrl(url: HttpUrl) {
        this.url = url
    }
}

fun tokenJson(access: String, refresh: String): String = """
    {"access_token":"$access","access_token_expires_at":"2026-12-13T05:30:00Z",
     "refresh_token":"$refresh","refresh_token_expires_at":"2027-01-12T05:15:00Z",
     "user":{"id":"0193b3a0-0000-7000-8000-000000000001","email":"a@example.com","is_admin":true,
             "discovery_enabled":true,"external_search_enabled":false,"mastodon_instance":null,
             "created_at":"2026-12-01T00:00:00Z"}}
""".trimIndent()
