package com.trackingfob.core.data.sync

import com.trackingfob.core.network.ApiResult
import com.trackingfob.core.network.dto.EntryDto
import com.trackingfob.core.network.dto.EntryPageResponse
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException

class EntryPageLoaderTest {

    private class Store : EntryListStore {
        val cursors = mutableMapOf<String, ListCursor>()
        val entries = linkedMapOf<Long, EntryDto>()
        override suspend fun cursor(listKey: String) = cursors[listKey]
        override suspend fun saveCursor(listKey: String, cursor: ListCursor) {
            cursors[listKey] = cursor
        }
        override suspend fun upsertEntries(entries: List<EntryDto>) {
            entries.forEach { this.entries[it.id] = it }
        }
    }

    private val store = Store()
    private val pending = FakePendingStateStore()
    private val requestedCursors = mutableListOf<String?>()
    private val pages = ArrayDeque<ApiResult<EntryPageResponse>>()
    private val loader = EntryPageLoader(
        fetch = { _, cursor -> requestedCursors += cursor; pages.removeFirst() },
        store = store,
        pending = pending,
    )
    private val request = EntryListRequest("all:unread", "unread", null, null, 50)

    @Test
    fun refresh_then_append_follows_next_cursor_until_null() = runTest {
        pages += ApiResult.Success(EntryPageResponse(listOf(entry(3), entry(2)), nextCursor = "c1"))
        pages += ApiResult.Success(EntryPageResponse(listOf(entry(1)), nextCursor = null))

        assertEquals(PageLoadResult.Loaded(endReached = false), loader.refresh(request))
        assertEquals(PageLoadResult.Loaded(endReached = true), loader.append(request))
        // The end is remembered: no further request.
        assertEquals(PageLoadResult.Loaded(endReached = true), loader.append(request))

        assertEquals(listOf(null, "c1"), requestedCursors)
        assertEquals(setOf(3L, 2L, 1L), store.entries.keys)
    }

    @Test
    fun refresh_restarts_from_the_first_page() = runTest {
        store.cursors["all:unread"] = ListCursor(null, endReached = true)
        pages += ApiResult.Success(EntryPageResponse(listOf(entry(9)), nextCursor = "c9"))

        loader.refresh(request)

        assertEquals(listOf<String?>(null), requestedCursors)
        assertEquals(ListCursor("c9", false), store.cursors["all:unread"])
    }

    @Test
    fun failed_append_keeps_the_cursor() = runTest {
        store.cursors["all:unread"] = ListCursor("c1", endReached = false)
        pages += ApiResult.NetworkError(IOException())

        assertTrue(loader.append(request) is PageLoadResult.Failed)
        assertEquals(ListCursor("c1", false), store.cursors["all:unread"])
    }

    @Test
    fun queued_local_flags_are_kept_when_saving_server_pages() = runTest {
        pending.rows[5] = PendingState(5, isRead = true, isStarred = null, updatedAt = 1)
        pages += ApiResult.Success(EntryPageResponse(listOf(entry(5, isRead = false)), nextCursor = null))

        loader.refresh(request)

        assertEquals(true, store.entries[5]!!.isRead)
    }
}
