package com.trackingfob.core.data.sync

import com.trackingfob.core.network.ApiResult
import com.trackingfob.core.network.dto.EntryStateUpdate
import com.trackingfob.core.network.dto.EntryStateUpdateRequest
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** A queued local change; a null flag was not changed. [updatedAt] is epoch milliseconds. */
data class PendingState(
    val entryId: Long,
    val isRead: Boolean?,
    val isStarred: Boolean?,
    val updatedAt: Long,
) {
    /** Combines this (older) change with a [newer] one for the same entry. */
    fun mergedWith(newer: PendingState): PendingState = PendingState(
        entryId = entryId,
        isRead = newer.isRead ?: isRead,
        isStarred = newer.isStarred ?: isStarred,
        updatedAt = newer.updatedAt,
    )

    fun toUpdate(): EntryStateUpdate = EntryStateUpdate(entryId, isRead = isRead, isStarred = isStarred)
}

/** Persistence of the queue (Room in the app, a map in tests). */
interface PendingStateStore {
    suspend fun get(entryId: Long): PendingState?
    suspend fun getAll(entryIds: List<Long>): List<PendingState>
    suspend fun upsert(state: PendingState)
    suspend fun oldest(limit: Int): List<PendingState>

    /** Deletes the row only if it still has [updatedAt], i.e. no newer change was queued meanwhile. */
    suspend fun deleteIfUnchanged(entryId: Long, updatedAt: Long)
}

sealed interface FlushResult {
    /** Everything that was queued when the flush started has been handled. */
    data class Done(val sent: Int, val dropped: Int) : FlushResult

    /** Stopped early; the remaining changes stay queued for the next attempt. */
    data class Retry(val sent: Int, val reason: ApiResult<Unit>) : FlushResult
}

/**
 * Offline queue of read / star changes, flushed with PUT /entries/state in batches of at most
 * 500 (design 4.5, docs/api.md 3.3).
 */
class StateQueue(
    private val store: PendingStateStore,
    private val send: suspend (EntryStateUpdateRequest) -> ApiResult<Unit>,
    private val clock: () -> Long = System::currentTimeMillis,
    private val batchSize: Int = EntryStateUpdateRequest.MAX_ITEMS,
) {
    private val enqueueMutex = Mutex()
    private val flushMutex = Mutex()

    init {
        require(batchSize in 1..EntryStateUpdateRequest.MAX_ITEMS)
    }

    /** Records a change, merged with an earlier queued change of the same entry. */
    suspend fun enqueue(entryId: Long, isRead: Boolean? = null, isStarred: Boolean? = null): PendingState {
        require(isRead != null || isStarred != null) { "Nothing to enqueue" }
        return enqueueMutex.withLock {
            val existing = store.get(entryId)
            // Strictly increasing per entry so deleteIfUnchanged never removes a newer change.
            val now = maxOf(clock(), (existing?.updatedAt ?: Long.MIN_VALUE) + 1)
            val change = PendingState(entryId, isRead, isStarred, now)
            val merged = existing?.mergedWith(change) ?: change
            store.upsert(merged)
            merged
        }
    }

    suspend fun flush(): FlushResult = flushMutex.withLock {
        var sent = 0
        var dropped = 0
        while (true) {
            val batch = store.oldest(batchSize)
            if (batch.isEmpty()) return@withLock FlushResult.Done(sent, dropped)
            when (val result = send(EntryStateUpdateRequest(batch.map { it.toUpdate() }))) {
                is ApiResult.Success -> {
                    batch.forEach { store.deleteIfUnchanged(it.entryId, it.updatedAt) }
                    sent += batch.size
                }
                is ApiResult.HttpError -> {
                    if (isPermanentRejection(result.code)) {
                        // The server will never accept this batch (e.g. 400/404/422). Drop it so
                        // it does not block every later change.
                        batch.forEach { store.deleteIfUnchanged(it.entryId, it.updatedAt) }
                        dropped += batch.size
                    } else {
                        return@withLock FlushResult.Retry(sent, result)
                    }
                }
                is ApiResult.NetworkError -> return@withLock FlushResult.Retry(sent, result)
            }
        }
        @Suppress("UNREACHABLE_CODE")
        FlushResult.Done(sent, dropped)
    }

    private fun isPermanentRejection(code: Int): Boolean =
        code in 400..499 && code != 401 && code != 403 && code != 408 && code != 429
}
