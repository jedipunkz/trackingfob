package com.trackingfob.core.data.repository

import com.trackingfob.core.data.di.ApplicationScope
import com.trackingfob.core.data.sync.SyncEngine
import com.trackingfob.core.data.sync.SyncResult
import com.trackingfob.core.database.dao.EntryDao
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.util.concurrent.TimeUnit
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class SyncRepository @Inject constructor(
    private val engine: SyncEngine,
    private val menuRepository: MenuRepository,
    private val entryDao: EntryDao,
    @ApplicationScope private val appScope: CoroutineScope,
) {
    private val mutex = Mutex()
    private val _syncing = MutableStateFlow(false)
    val syncing: StateFlow<Boolean> = _syncing.asStateFlow()

    /** Runs one incremental sync; concurrent callers wait for the running one. */
    suspend fun sync(): SyncResult = mutex.withLock {
        _syncing.value = true
        try {
            val result = engine.sync()
            if (result is SyncResult.Success) {
                menuRepository.refresh()
                entryDao.deleteOlderThan(System.currentTimeMillis() - LOCAL_RETENTION_MILLIS)
            }
            result
        } finally {
            _syncing.value = false
        }
    }

    fun syncInBackground() {
        appScope.launch { sync() }
    }

    private companion object {
        /** Same as the server retention (design 4.3.1); starred entries are kept. */
        val LOCAL_RETENTION_MILLIS = TimeUnit.DAYS.toMillis(180)
    }
}
