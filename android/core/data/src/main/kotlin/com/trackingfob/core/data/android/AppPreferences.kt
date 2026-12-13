package com.trackingfob.core.data.android

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.intPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.core.stringSetPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import com.trackingfob.core.data.model.User
import com.trackingfob.core.data.sync.SyncCursorStore
import com.trackingfob.core.network.TrackingfobJson
import com.trackingfob.core.network.dto.UserDto
import dagger.hilt.android.qualifiers.ApplicationContext
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.serialization.SerializationException
import javax.inject.Inject
import javax.inject.Singleton

private val Context.appDataStore: DataStore<Preferences> by preferencesDataStore(name = "app")

/** Device-local, non-secret settings and caches. */
@Singleton
class AppPreferences @Inject constructor(
    @ApplicationContext context: Context,
) : SyncCursorStore {

    private val dataStore = context.appDataStore

    val syncIntervalMinutes: Flow<Int> =
        dataStore.data.map { it[SYNC_INTERVAL] ?: DEFAULT_SYNC_INTERVAL_MINUTES }.distinctUntilChanged()

    suspend fun setSyncIntervalMinutes(minutes: Int) {
        dataStore.edit { it[SYNC_INTERVAL] = minutes }
    }

    /** Expanded folders in the left menu; [UNFILED_KEY] stands for "unfiled" (design 5.3.1). */
    val expandedFolders: Flow<Set<String>> =
        dataStore.data.map { it[EXPANDED_FOLDERS] ?: emptySet() }.distinctUntilChanged()

    suspend fun toggleFolderExpanded(key: String) {
        dataStore.edit { prefs ->
            val current = prefs[EXPANDED_FOLDERS] ?: emptySet()
            prefs[EXPANDED_FOLDERS] = if (key in current) current - key else current + key
        }
    }

    /** Whether the permanent drawer is collapsed to the 72dp rail (unfolded layout). */
    val menuCollapsed: Flow<Boolean> =
        dataStore.data.map { it[MENU_COLLAPSED] ?: false }.distinctUntilChanged()

    suspend fun setMenuCollapsed(collapsed: Boolean) {
        dataStore.edit { it[MENU_COLLAPSED] = collapsed }
    }

    val user: Flow<User?> = dataStore.data.map { prefs ->
        prefs[USER_JSON]?.let { decodeUser(it) }?.toModel()
    }.distinctUntilChanged()

    suspend fun cachedUserId(): String? = dataStore.data.first()[USER_JSON]?.let { decodeUser(it) }?.id

    suspend fun saveUser(user: UserDto) {
        dataStore.edit { it[USER_JSON] = TrackingfobJson.encodeToString(UserDto.serializer(), user) }
    }

    override suspend fun lastServerTime(): String? = dataStore.data.first()[SYNC_SINCE]

    override suspend fun saveServerTime(serverTime: String) {
        dataStore.edit { it[SYNC_SINCE] = serverTime }
    }

    /** Forgets everything tied to the account (logout, server change). */
    suspend fun clearAccountData() {
        dataStore.edit {
            it.remove(SYNC_SINCE)
            it.remove(USER_JSON)
            it.remove(EXPANDED_FOLDERS)
        }
    }

    private fun decodeUser(json: String): UserDto? = try {
        TrackingfobJson.decodeFromString(UserDto.serializer(), json)
    } catch (_: SerializationException) {
        null
    } catch (_: IllegalArgumentException) {
        null
    }

    companion object {
        const val DEFAULT_SYNC_INTERVAL_MINUTES = 30
        /** WorkManager's minimum periodic interval is 15 minutes. */
        val SYNC_INTERVAL_CHOICES = listOf(15, 30, 60, 120, 360)
        const val UNFILED_KEY = "__unfiled__"

        private val SYNC_INTERVAL = intPreferencesKey("sync_interval_minutes")
        private val EXPANDED_FOLDERS = stringSetPreferencesKey("expanded_folders")
        private val MENU_COLLAPSED = booleanPreferencesKey("menu_collapsed")
        private val USER_JSON = stringPreferencesKey("user_json")
        private val SYNC_SINCE = stringPreferencesKey("sync_since")
    }
}
