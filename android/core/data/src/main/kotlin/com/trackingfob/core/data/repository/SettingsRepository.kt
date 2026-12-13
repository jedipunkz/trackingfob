package com.trackingfob.core.data.repository

import com.trackingfob.core.data.android.AppPreferences
import com.trackingfob.core.data.work.SyncScheduler
import kotlinx.coroutines.flow.Flow
import javax.inject.Inject
import javax.inject.Singleton

/** Device-local settings (design 5.3: sync interval) and left-menu layout state. */
@Singleton
class SettingsRepository @Inject constructor(
    private val prefs: AppPreferences,
    private val scheduler: SyncScheduler,
) {
    val syncIntervalMinutes: Flow<Int> = prefs.syncIntervalMinutes
    val syncIntervalChoices: List<Int> = AppPreferences.SYNC_INTERVAL_CHOICES
    val menuCollapsed: Flow<Boolean> = prefs.menuCollapsed

    suspend fun setSyncIntervalMinutes(minutes: Int) {
        require(minutes in AppPreferences.SYNC_INTERVAL_CHOICES)
        prefs.setSyncIntervalMinutes(minutes)
        scheduler.schedulePeriodicSync(minutes)
    }

    suspend fun setMenuCollapsed(collapsed: Boolean) = prefs.setMenuCollapsed(collapsed)

    /** Re-registers the periodic sync at app start (keeps the stored interval). */
    fun ensurePeriodicSync(minutes: Int) = scheduler.schedulePeriodicSync(minutes)

    companion object {
        const val UNFILED_KEY = AppPreferences.UNFILED_KEY
    }
}
