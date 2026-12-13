package com.trackingfob.core.data.sync

import com.trackingfob.core.network.ApiResult
import com.trackingfob.core.network.dto.EntryDto
import com.trackingfob.core.network.dto.EntryPageResponse

/** Parameters of GET /entries for one list. [listKey] identifies the list's cursor. */
data class EntryListRequest(
    val listKey: String,
    val status: String,
    val feedId: String?,
    val folderId: String?,
    val pageSize: Int,
)

data class ListCursor(val nextCursor: String?, val endReached: Boolean)

interface EntryListStore {
    suspend fun cursor(listKey: String): ListCursor?
    suspend fun saveCursor(listKey: String, cursor: ListCursor)
    suspend fun upsertEntries(entries: List<EntryDto>)
}

sealed interface PageLoadResult {
    data class Loaded(val endReached: Boolean) : PageLoadResult
    data class Failed(val reason: ApiResult<Nothing>) : PageLoadResult
}

/**
 * Cursor handling for the entry list (docs/api.md 3.3). The paging RemoteMediator delegates to
 * this class: refresh starts from the first page, append continues from the stored
 * `next_cursor`; `next_cursor: null` marks the end of the list.
 */
class EntryPageLoader(
    private val fetch: suspend (EntryListRequest, cursor: String?) -> ApiResult<EntryPageResponse>,
    private val store: EntryListStore,
    private val pending: PendingStateStore,
) {

    suspend fun refresh(request: EntryListRequest): PageLoadResult = load(request, cursor = null)

    suspend fun append(request: EntryListRequest): PageLoadResult {
        val stored = store.cursor(request.listKey)
        if (stored != null && (stored.endReached || stored.nextCursor == null)) {
            return PageLoadResult.Loaded(endReached = true)
        }
        // No cursor yet (append before the first refresh finished): start from the first page.
        return load(request, cursor = stored?.nextCursor)
    }

    private suspend fun load(request: EntryListRequest, cursor: String?): PageLoadResult {
        val page = when (val result = fetch(request, cursor)) {
            is ApiResult.Success -> result.value
            is ApiResult.HttpError -> return PageLoadResult.Failed(result)
            is ApiResult.NetworkError -> return PageLoadResult.Failed(result)
        }
        val ids = page.items.map { it.id }
        val queued = if (ids.isEmpty()) emptyMap() else pending.getAll(ids).associateBy { it.entryId }
        store.upsertEntries(StateMerger.overlay(page.items, queued))
        val end = page.nextCursor == null || page.items.isEmpty()
        store.saveCursor(request.listKey, ListCursor(page.nextCursor, end))
        return PageLoadResult.Loaded(endReached = end)
    }
}
