package com.trackingfob.core.data.work

import android.content.Context
import androidx.hilt.work.HiltWorker
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.trackingfob.core.data.repository.SyncRepository
import com.trackingfob.core.data.sync.FlushResult
import com.trackingfob.core.data.sync.StateQueue
import com.trackingfob.core.data.sync.SyncResult
import com.trackingfob.core.network.ApiResult
import dagger.assisted.Assisted
import dagger.assisted.AssistedInject
import dagger.hilt.android.qualifiers.ApplicationContext
import java.util.concurrent.TimeUnit
import javax.inject.Inject
import javax.inject.Singleton

/** Periodic /sync (design 5.1: WorkManager, every 30 minutes by default, network required). */
@HiltWorker
class SyncWorker @AssistedInject constructor(
    @Assisted context: Context,
    @Assisted params: WorkerParameters,
    private val syncRepository: SyncRepository,
) : CoroutineWorker(context, params) {

    override suspend fun doWork(): Result = when (val result = syncRepository.sync()) {
        is SyncResult.Success -> Result.success()
        is SyncResult.ProtocolError -> Result.failure()
        is SyncResult.Failed -> {
            val reason = result.reason
            if (reason is ApiResult.HttpError && reason.code == 401) Result.failure() else Result.retry()
        }
    }
}

/** Uploads queued read / star changes once the network is back (design 4.5). */
@HiltWorker
class StateFlushWorker @AssistedInject constructor(
    @Assisted context: Context,
    @Assisted params: WorkerParameters,
    private val queue: StateQueue,
) : CoroutineWorker(context, params) {

    override suspend fun doWork(): Result = when (val result = queue.flush()) {
        is FlushResult.Done -> Result.success()
        is FlushResult.Retry -> {
            val reason = result.reason
            if (reason is ApiResult.HttpError && reason.code == 401) Result.failure() else Result.retry()
        }
    }
}

@Singleton
class SyncScheduler @Inject constructor(
    @ApplicationContext private val context: Context,
) {
    private val workManager get() = WorkManager.getInstance(context)

    private val networkConstraint = Constraints.Builder()
        .setRequiredNetworkType(NetworkType.CONNECTED)
        .build()

    fun schedulePeriodicSync(intervalMinutes: Int) {
        val request = PeriodicWorkRequestBuilder<SyncWorker>(intervalMinutes.toLong(), TimeUnit.MINUTES)
            .setConstraints(networkConstraint)
            .build()
        workManager.enqueueUniquePeriodicWork(PERIODIC_SYNC, ExistingPeriodicWorkPolicy.UPDATE, request)
    }

    fun enqueueStateFlush() {
        val request = OneTimeWorkRequestBuilder<StateFlushWorker>()
            .setConstraints(networkConstraint)
            .build()
        workManager.enqueueUniqueWork(STATE_FLUSH, ExistingWorkPolicy.KEEP, request)
    }

    fun cancelAll() {
        workManager.cancelUniqueWork(PERIODIC_SYNC)
        workManager.cancelUniqueWork(STATE_FLUSH)
    }

    private companion object {
        const val PERIODIC_SYNC = "periodic_sync"
        const val STATE_FLUSH = "state_flush"
    }
}
