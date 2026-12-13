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
import kotlinx.coroutines.runBlocking
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import java.util.concurrent.atomic.AtomicReference
import javax.inject.Inject
import javax.inject.Singleton

private val Context.serverDataStore: DataStore<Preferences> by preferencesDataStore(name = "server")

/** Server URL persisted in DataStore (not secret: the domain is only kept on the device). */
@Singleton
class DataStoreServerConfig @Inject constructor(
    @ApplicationContext context: Context,
) : ServerConfig {

    private val dataStore = context.serverDataStore
    private val cached = AtomicReference<Cached?>(null)

    override val serverUrl: Flow<HttpUrl?> = dataStore.data
        .map { prefs -> prefs[SERVER_URL]?.toHttpUrlOrNull() }
        .distinctUntilChanged()

    override fun currentServerUrl(): HttpUrl? {
        cached.get()?.let { return it.url }
        // First use on an OkHttp thread: read once, then serve from memory.
        val url = runBlocking { serverUrl.first() }
        cached.compareAndSet(null, Cached(url))
        return cached.get()?.url
    }

    override suspend fun setServerUrl(url: HttpUrl) {
        dataStore.edit { it[SERVER_URL] = url.toString() }
        cached.set(Cached(url))
    }

    private class Cached(val url: HttpUrl?)

    private companion object {
        val SERVER_URL = stringPreferencesKey("server_url")
    }
}
