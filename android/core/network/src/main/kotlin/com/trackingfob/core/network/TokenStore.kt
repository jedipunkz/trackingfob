package com.trackingfob.core.network

import kotlinx.coroutines.flow.Flow

/**
 * Holds the session tokens (design 5.4).
 *
 * The access token lives in memory only. The refresh token is persisted encrypted
 * (DataStore + Android Keystore AES-GCM, see [KeystoreTokenStore]).
 */
interface TokenStore {
    /** Current access token, or null (e.g. right after process start). Memory only. */
    val accessToken: String?

    /** Emits whether a refresh token is stored, i.e. whether the user is logged in. */
    val hasSession: Flow<Boolean>

    suspend fun refreshToken(): String?

    suspend fun saveTokens(accessToken: String, refreshToken: String)

    /** Forgets both tokens. [hasSession] emits false afterwards (logged-out state). */
    suspend fun clear()
}
