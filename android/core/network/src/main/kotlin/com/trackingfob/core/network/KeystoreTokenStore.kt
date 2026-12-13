package com.trackingfob.core.network

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import dagger.hilt.android.qualifiers.ApplicationContext
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import javax.inject.Inject
import javax.inject.Singleton

private val Context.authDataStore: DataStore<Preferences> by preferencesDataStore(name = "auth")

/**
 * [TokenStore] backed by DataStore. The refresh token is stored encrypted with an Android
 * Keystore AES-GCM key; the access token is kept in memory only (design 5.1, 5.4).
 */
@Singleton
class KeystoreTokenStore @Inject constructor(
    @ApplicationContext context: Context,
) : TokenStore {

    private val dataStore = context.authDataStore
    private val cipher = KeystoreCipher(KEY_ALIAS)

    @Volatile
    override var accessToken: String? = null
        private set

    override val hasSession: Flow<Boolean> =
        dataStore.data.map { it[REFRESH_TOKEN] != null }.distinctUntilChanged()

    override suspend fun refreshToken(): String? {
        val encrypted = dataStore.data.first()[REFRESH_TOKEN] ?: return null
        return cipher.decrypt(encrypted)
    }

    override suspend fun saveTokens(accessToken: String, refreshToken: String) {
        val encrypted = cipher.encrypt(refreshToken)
        this.accessToken = accessToken
        dataStore.edit { it[REFRESH_TOKEN] = encrypted }
    }

    override suspend fun clear() {
        accessToken = null
        dataStore.edit { it.remove(REFRESH_TOKEN) }
    }

    private companion object {
        const val KEY_ALIAS = "trackingfob_refresh_token"
        val REFRESH_TOKEN = stringPreferencesKey("refresh_token_enc")
    }
}
