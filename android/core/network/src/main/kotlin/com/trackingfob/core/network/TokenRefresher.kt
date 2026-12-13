package com.trackingfob.core.network

import com.trackingfob.core.network.dto.RefreshTokenRequest
import com.trackingfob.core.network.dto.TokenResponse
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/**
 * Refreshes the access token at most once for a burst of concurrent 401 responses.
 *
 * Every caller passes the access token its failed request carried. Callers are serialized by a
 * [Mutex]; when a caller gets the lock and the stored token already differs from the one that
 * failed, another caller has refreshed in the meantime and the new token is returned without a
 * second network call.
 */
class TokenRefresher(
    private val tokenStore: TokenStore,
    private val refreshCall: suspend (String) -> ApiResult<TokenResponse>,
) {
    private val mutex = Mutex()

    /** Returns a usable access token, or null if the request should fail with its 401. */
    suspend fun refresh(failedAccessToken: String?): String? = mutex.withLock {
        val current = tokenStore.accessToken
        if (current != null && current != failedAccessToken) return@withLock current

        val refreshToken = tokenStore.refreshToken()
        if (refreshToken == null) {
            tokenStore.clear()
            return@withLock null
        }
        when (val result = refreshCall(refreshToken)) {
            is ApiResult.Success -> {
                tokenStore.saveTokens(result.value.accessToken, result.value.refreshToken)
                result.value.accessToken
            }
            is ApiResult.HttpError -> {
                // 400/401/403: the refresh token is invalid, expired or revoked (rotation reuse
                // detection, password change). Go to the logged-out state. Other statuses
                // (429, 5xx) are transient: keep the session and let this request fail.
                if (result.code == 400 || result.code == 401 || result.code == 403) {
                    tokenStore.clear()
                }
                null
            }
            is ApiResult.NetworkError -> null
        }
    }

    companion object {
        fun create(tokenStore: TokenStore, api: AuthRefreshApi): TokenRefresher =
            TokenRefresher(tokenStore) { token ->
                apiCall { api.refresh(RefreshTokenRequest(token)) }
            }
    }
}
