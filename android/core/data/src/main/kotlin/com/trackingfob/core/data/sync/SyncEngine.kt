package com.trackingfob.core.data.sync

import com.trackingfob.core.network.ApiResult
import com.trackingfob.core.network.dto.EntryDto
import com.trackingfob.core.network.dto.FolderDto
import com.trackingfob.core.network.dto.SubscriptionDto
import com.trackingfob.core.network.dto.SyncResponse

/** Local side of /sync (Room in the app, in-memory in tests). */
interface SyncLocalStore {
    /** Replaces folders and subscriptions: /sync always returns all of them. */
    suspend fun replaceFoldersAndSubscriptions(folders: List<FolderDto>, subscriptions: List<SubscriptionDto>)

    /** Inserts or updates entries without touching local-only data. */
    suspend fun upsertEntries(entries: List<EntryDto>)

    suspend fun applyFlags(flags: List<EntryFlags>)
}

/** Where the `since` value for the next /sync is kept (DataStore in the app). */
interface SyncCursorStore {
    suspend fun lastServerTime(): String?
    suspend fun saveServerTime(serverTime: String)
}

sealed interface SyncResult {
    data class Success(val serverTime: String, val pages: Int, val entries: Int) : SyncResult

    /** The request failed; `since` was not advanced, so the next run repeats the same window. */
    data class Failed(val reason: ApiResult<Nothing>) : SyncResult

    /** The server broke the paging contract (has_more without next_cursor, or endless pages). */
    data class ProtocolError(val message: String) : SyncResult
}

/**
 * Incremental sync (design 4.5, docs/api.md 3.4).
 *
 * 1. Upload queued local changes first, so the pulled states already include them.
 * 2. GET /sync?since=<saved server_time>; while `has_more`, repeat with the same `since` and
 *    `cursor=<next_cursor>`.
 * 3. Save `server_time` only from the page with `has_more: false`. If anything fails in
 *    between, the saved value stays and the next run starts over from the same `since`
 *    (entries are upserted, so repeating a page is harmless).
 */
class SyncEngine(
    private val fetch: suspend (since: String?, cursor: String?) -> ApiResult<SyncResponse>,
    private val local: SyncLocalStore,
    private val cursorStore: SyncCursorStore,
    private val pending: PendingStateStore,
    private val queue: StateQueue,
    private val maxPages: Int = DEFAULT_MAX_PAGES,
) {

    suspend fun sync(): SyncResult {
        // Failures here are not fatal: unsent changes stay queued and win the merge below
        // when they are newer than the server state.
        queue.flush()

        val since = cursorStore.lastServerTime()
        var cursor: String? = null
        var pages = 0
        var entries = 0
        while (true) {
            if (pages >= maxPages) return SyncResult.ProtocolError("more than $maxPages sync pages")
            val page = when (val result = fetch(since, cursor)) {
                is ApiResult.Success -> result.value
                is ApiResult.HttpError -> return SyncResult.Failed(result)
                is ApiResult.NetworkError -> return SyncResult.Failed(result)
            }
            pages++
            apply(page)
            entries += page.entries.size

            if (!page.hasMore) {
                cursorStore.saveServerTime(page.serverTime)
                return SyncResult.Success(page.serverTime, pages, entries)
            }
            val next = page.nextCursor
            if (next.isNullOrEmpty() || next == cursor) {
                return SyncResult.ProtocolError("has_more without a new next_cursor")
            }
            cursor = next
        }
    }

    private suspend fun apply(page: SyncResponse) {
        local.replaceFoldersAndSubscriptions(page.folders, page.subscriptions)

        val ids = (page.entries.map { it.id } + page.states.map { it.entryId }).distinct()
        val queued = if (ids.isEmpty()) emptyMap() else pending.getAll(ids).associateBy { it.entryId }

        local.upsertEntries(StateMerger.overlay(page.entries, queued))
        val merge = StateMerger.merge(page.states, queued)
        local.applyFlags(merge.apply)
        merge.discard.forEach { pending.deleteIfUnchanged(it.entryId, it.updatedAt) }
    }

    companion object {
        /** 1000 entries per page: allows a backlog of 100k entries in one run. */
        const val DEFAULT_MAX_PAGES = 100
    }
}
