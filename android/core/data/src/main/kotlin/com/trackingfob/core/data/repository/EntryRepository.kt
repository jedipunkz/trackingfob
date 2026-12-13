package com.trackingfob.core.data.repository

import androidx.paging.Pager
import androidx.paging.PagingConfig
import androidx.paging.PagingData
import androidx.paging.map
import androidx.room3.withWriteTransaction
import com.trackingfob.core.data.android.EntryRemoteMediator
import com.trackingfob.core.data.android.toModel
import com.trackingfob.core.data.android.toServerFields
import com.trackingfob.core.data.di.ApplicationScope
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.model.DataResult
import com.trackingfob.core.data.model.Entry
import com.trackingfob.core.data.model.EntryFilter
import com.trackingfob.core.data.model.EntrySource
import com.trackingfob.core.data.model.map
import com.trackingfob.core.data.model.toDataError
import com.trackingfob.core.data.model.toDataResult
import com.trackingfob.core.data.sync.EntryListRequest
import com.trackingfob.core.data.sync.EntryPageLoader
import com.trackingfob.core.data.sync.FlushResult
import com.trackingfob.core.data.sync.Rfc3339
import com.trackingfob.core.data.sync.StateQueue
import com.trackingfob.core.data.work.SyncScheduler
import com.trackingfob.core.database.TrackingfobDatabase
import com.trackingfob.core.network.ApiResult
import com.trackingfob.core.network.TrackingfobApi
import com.trackingfob.core.network.apiCall
import com.trackingfob.core.network.dto.MarkAllReadRequest
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import javax.inject.Inject
import javax.inject.Singleton

@Singleton
class EntryRepository @Inject constructor(
    private val api: TrackingfobApi,
    private val db: TrackingfobDatabase,
    private val loader: EntryPageLoader,
    private val queue: StateQueue,
    private val scheduler: SyncScheduler,
    private val menuRepository: MenuRepository,
    @ApplicationScope private val appScope: CoroutineScope,
) {
    private val entryDao get() = db.entryDao()

    val pendingChanges: Flow<Int> = db.pendingStateDao().observeCount()

    /**
     * Paged entry list backed by Room. [sessionStart] (epoch ms) keeps entries whose flag was
     * changed on this device since then visible in the unread / starred lists.
     */
    fun pager(source: EntrySource, filter: EntryFilter, sessionStart: Long): Flow<PagingData<Entry>> {
        val (folderMode, folderId) = when (source) {
            is EntrySource.Folder -> 1 to source.folderId
            EntrySource.Unfiled -> 2 to null
            else -> 0 to null
        }
        val feedId = (source as? EntrySource.Feed)?.feedId
        val request = EntryListRequest(
            listKey = "${source.key}|${filter.wireValue}",
            status = filter.wireValue,
            feedId = feedId,
            folderId = when (source) {
                is EntrySource.Folder -> source.folderId
                EntrySource.Unfiled -> TrackingfobApi.FOLDER_NONE
                else -> null
            },
            pageSize = PAGE_SIZE,
        )
        return Pager(
            config = PagingConfig(pageSize = PAGE_SIZE, prefetchDistance = PAGE_SIZE / 2, enablePlaceholders = false),
            remoteMediator = EntryRemoteMediator(loader, request),
            pagingSourceFactory = {
                entryDao.pagingSource(feedId, folderMode, folderId, filter.wireValue, sessionStart)
            },
        ).flow.map { data -> data.map { it.toModel() } }
    }

    fun observeEntry(id: Long): Flow<Entry?> = entryDao.observe(id).map { it?.toModel() }

    /** Fetches GET /entries/{id} and caches content_html for offline reading. */
    suspend fun loadContent(id: Long): DataResult<Unit> {
        val result = apiCall { api.entry(id) }
        if (result is ApiResult.Success) {
            val detail = result.value
            val queued = db.pendingStateDao().get(id)
            val fields = detail.toServerFields().let {
                it.copy(
                    isRead = queued?.isRead ?: it.isRead,
                    isStarred = queued?.isStarred ?: it.isStarred,
                )
            }
            db.withWriteTransaction {
                entryDao.upsertFromServer(listOf(fields))
                entryDao.setContent(id, detail.contentHtml)
            }
        }
        return result.toDataResult().map { }
    }

    suspend fun setRead(id: Long, isRead: Boolean) {
        entryDao.setRead(id, isRead, System.currentTimeMillis())
        queue.enqueue(id, isRead = isRead)
        flushInBackground()
    }

    suspend fun setStarred(id: Long, isStarred: Boolean) {
        entryDao.setStarred(id, isStarred, System.currentTimeMillis())
        queue.enqueue(id, isStarred = isStarred)
        flushInBackground()
    }

    /**
     * Marks every entry of [source] published up to [before] as read. Online this is one
     * POST /entries/mark-all-read; offline the visible entries are queued one by one.
     */
    suspend fun markAllRead(source: EntrySource, before: Long): DataResult<Int> {
        val request = MarkAllReadRequest(
            feedId = (source as? EntrySource.Feed)?.feedId,
            folderId = when (source) {
                is EntrySource.Folder -> source.folderId
                EntrySource.Unfiled -> TrackingfobApi.FOLDER_NONE
                else -> null
            },
            before = Rfc3339.format(before),
        )
        val (folderMode, folderId) = when (source) {
            is EntrySource.Folder -> 1 to source.folderId
            EntrySource.Unfiled -> 2 to null
            else -> 0 to null
        }
        val ids = entryDao.unreadIds(request.feedId, folderMode, folderId, before)
        return when (val result = apiCall { api.markAllRead(request) }) {
            is ApiResult.Success -> {
                val now = System.currentTimeMillis()
                db.withWriteTransaction { ids.forEach { entryDao.setRead(it, true, now) } }
                menuRepository.refresh()
                DataResult.Success(result.value.updated)
            }
            is ApiResult.NetworkError -> {
                val now = System.currentTimeMillis()
                ids.forEach {
                    entryDao.setRead(it, true, now)
                    queue.enqueue(it, isRead = true)
                }
                scheduler.enqueueStateFlush()
                DataResult.Success(ids.size)
            }
            is ApiResult.HttpError -> DataResult.Failure(result.toDataError())
        }
    }

    private fun flushInBackground() {
        appScope.launch {
            val result = queue.flush()
            if (result is FlushResult.Retry) scheduler.enqueueStateFlush()
        }
    }

    private companion object {
        const val PAGE_SIZE = 50
    }
}

/** Convenience for UI code that only needs to know whether a call worked. */
val DataResult<*>.failureOrNull: DataError? get() = (this as? DataResult.Failure)?.error
