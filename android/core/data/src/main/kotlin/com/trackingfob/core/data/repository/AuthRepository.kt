package com.trackingfob.core.data.repository

import com.trackingfob.core.data.android.AppPreferences
import com.trackingfob.core.data.android.toModel
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.model.DataResult
import com.trackingfob.core.data.model.User
import com.trackingfob.core.data.model.map
import com.trackingfob.core.data.model.toDataResult
import com.trackingfob.core.data.work.SyncScheduler
import com.trackingfob.core.database.TrackingfobDatabase
import com.trackingfob.core.network.ApiResult
import com.trackingfob.core.network.ServerConfig
import com.trackingfob.core.network.ServerUrls
import com.trackingfob.core.network.TokenStore
import com.trackingfob.core.network.TrackingfobApi
import com.trackingfob.core.network.apiCall
import com.trackingfob.core.network.dto.ChangePasswordRequest
import com.trackingfob.core.network.dto.LoginRequest
import com.trackingfob.core.network.dto.RefreshTokenRequest
import com.trackingfob.core.network.dto.RegisterRequest
import com.trackingfob.core.network.dto.TokenResponse
import com.trackingfob.core.network.dto.UpdateMeRequest
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import javax.inject.Inject
import javax.inject.Singleton

enum class SessionState { LOGGED_OUT, LOGGED_IN }

/** Password length rule of the server (docs/api.md 3.1). */
object PasswordRules {
    const val MIN_LENGTH = 12
    const val MAX_LENGTH = 128
    fun isValid(password: String) = password.length in MIN_LENGTH..MAX_LENGTH
}

@Singleton
class AuthRepository @Inject constructor(
    private val api: TrackingfobApi,
    private val tokenStore: TokenStore,
    private val serverConfig: ServerConfig,
    private val prefs: AppPreferences,
    private val db: TrackingfobDatabase,
    private val scheduler: SyncScheduler,
    private val syncRepository: SyncRepository,
) {
    /** Logged in = a refresh token is stored and a server URL is set. */
    val sessionState: Flow<SessionState> =
        combine(serverConfig.serverUrl, tokenStore.hasSession) { url, hasSession ->
            if (url != null && hasSession) SessionState.LOGGED_IN else SessionState.LOGGED_OUT
        }.distinctUntilChanged()

    val serverUrl: Flow<String?> = serverConfig.serverUrl.map { it?.toString() }

    val user: Flow<User?> = prefs.user

    suspend fun login(serverInput: String, email: String, password: String): DataResult<User> {
        val url = ServerUrls.normalize(serverInput) ?: return invalidServer()
        applyServer(url)
        return finishLogin(apiCall { api.login(LoginRequest(email.trim(), password)) })
    }

    suspend fun register(
        serverInput: String,
        email: String,
        password: String,
        inviteCode: String,
    ): DataResult<User> {
        val url = ServerUrls.normalize(serverInput) ?: return invalidServer()
        applyServer(url)
        return finishLogin(
            apiCall { api.register(RegisterRequest(email.trim(), password, inviteCode.trim())) },
        )
    }

    /** Revokes the refresh token on the server (best effort) and clears local account data. */
    suspend fun logout() {
        tokenStore.refreshToken()?.let { token -> apiCall { api.logout(RefreshTokenRequest(token)) } }
        tokenStore.clear()
        clearLocalData()
    }

    suspend fun refreshUser(): DataResult<User> {
        val result = apiCall { api.me() }
        if (result is ApiResult.Success) prefs.saveUser(result.value)
        return result.toDataResult().map { it.toModel() }
    }

    /** PATCH /me. Pass "" as [mastodonInstance] to clear it; null leaves a field unchanged. */
    suspend fun updateSettings(
        discoveryEnabled: Boolean? = null,
        externalSearchEnabled: Boolean? = null,
        mastodonInstance: String? = null,
    ): DataResult<User> {
        val result = apiCall {
            api.updateMe(UpdateMeRequest(discoveryEnabled, externalSearchEnabled, mastodonInstance))
        }
        if (result is ApiResult.Success) prefs.saveUser(result.value)
        return result.toDataResult().map { it.toModel() }
    }

    /**
     * PUT /me/password. The server revokes every refresh token afterwards (docs/api.md 3.1),
     * so on success the session ends here and the user logs in again with the new password.
     */
    suspend fun changePassword(current: String, new: String): DataResult<Unit> {
        val result = apiCall { api.changePassword(ChangePasswordRequest(current, new)) }.toDataResult()
        if (result is DataResult.Success) {
            tokenStore.clear()
            scheduler.cancelAll()
        }
        return result
    }

    private suspend fun applyServer(url: okhttp3.HttpUrl) {
        val previous = serverConfig.currentServerUrl()
        if (previous != null && previous != url) {
            // Different server: nothing cached belongs to the new one.
            tokenStore.clear()
            clearLocalData()
        }
        serverConfig.setServerUrl(url)
    }

    private suspend fun finishLogin(result: ApiResult<TokenResponse>): DataResult<User> {
        if (result is ApiResult.Success) {
            val tokens = result.value
            val previousUser = prefs.cachedUserId()
            if (previousUser != null && previousUser != tokens.user.id) clearLocalData()
            tokenStore.saveTokens(tokens.accessToken, tokens.refreshToken)
            prefs.saveUser(tokens.user)
            scheduler.schedulePeriodicSync(prefs.syncIntervalMinutes.first())
            syncRepository.syncInBackground()
        }
        return result.toDataResult().map { it.user.toModel() }
    }

    private suspend fun clearLocalData() {
        scheduler.cancelAll()
        db.clearAllTables()
        prefs.clearAccountData()
    }

    private fun invalidServer(): DataResult<User> =
        DataResult.Failure(DataError.Http(0, INVALID_SERVER_URL, null, emptyList()))

    companion object {
        /** Client-side error code for a server URL that is not https. */
        const val INVALID_SERVER_URL = "invalid_server_url"
    }
}
