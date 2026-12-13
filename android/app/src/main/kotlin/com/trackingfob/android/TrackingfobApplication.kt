package com.trackingfob.android

import android.app.Application
import androidx.hilt.work.HiltWorkerFactory
import androidx.work.Configuration
import com.trackingfob.core.data.di.ApplicationScope
import com.trackingfob.core.data.repository.AuthRepository
import com.trackingfob.core.data.repository.SessionState
import com.trackingfob.core.data.repository.SettingsRepository
import dagger.hilt.android.HiltAndroidApp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import javax.inject.Inject

@HiltAndroidApp
class TrackingfobApplication : Application(), Configuration.Provider {

    @Inject lateinit var workerFactory: HiltWorkerFactory

    @Inject lateinit var authRepository: AuthRepository

    @Inject lateinit var settingsRepository: SettingsRepository

    @Inject @ApplicationScope lateinit var appScope: CoroutineScope

    /** On-demand WorkManager initialization so workers get Hilt dependencies. */
    override val workManagerConfiguration: Configuration
        get() = Configuration.Builder().setWorkerFactory(workerFactory).build()

    override fun onCreate() {
        super.onCreate()
        appScope.launch {
            // Keep the periodic sync registered (design 5.1: every 30 minutes by default).
            if (authRepository.sessionState.first() == SessionState.LOGGED_IN) {
                settingsRepository.ensurePeriodicSync(settingsRepository.syncIntervalMinutes.first())
            }
        }
    }
}
