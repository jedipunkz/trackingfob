package com.trackingfob.core.data.sync

import com.trackingfob.core.network.ApiResult
import com.trackingfob.core.network.dto.EntryStateDto
import com.trackingfob.core.network.dto.FolderDto
import com.trackingfob.core.network.dto.SyncResponse
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException

class SyncEngineTest {

    private val local = FakeSyncLocalStore()
    private val cursorStore = FakeCursorStore()
    private val pending = FakePendingStateStore()
    private val flushed = mutableListOf<Int>()
    private val queue = StateQueue(pending, { flushed += it.items.size; ApiResult.Success(Unit) }, { 10_000L })
    private val calls = mutableListOf<Pair<String?, String?>>()
    private val responses = ArrayDeque<ApiResult<SyncResponse>>()

    private val engine = SyncEngine(
        fetch = { since, cursor -> calls += since to cursor; responses.removeFirst() },
        local = local,
        cursorStore = cursorStore,
        pending = pending,
        queue = queue,
    )

    private fun page(
        serverTime: String,
        hasMore: Boolean,
        next: String?,
        entries: List<Long> = emptyList(),
        states: List<EntryStateDto> = emptyList(),
    ) = ApiResult.Success(
        SyncResponse(
            serverTime = serverTime,
            folders = listOf(FolderDto("f1", "Tech", 0, 1)),
            subscriptions = emptyList(),
            entries = entries.map { entry(it) },
            states = states,
            hasMore = hasMore,
            nextCursor = next,
        ),
    )

    @Test
    fun first_sync_has_no_since_and_stores_server_time() = runTest {
        responses += page("2026-12-13T05:00:00Z", hasMore = false, next = null, entries = listOf(1, 2))

        val result = engine.sync()

        assertEquals(SyncResult.Success("2026-12-13T05:00:00Z", pages = 1, entries = 2), result)
        assertEquals(listOf<Pair<String?, String?>>(null to null), calls)
        assertEquals("2026-12-13T05:00:00Z", cursorStore.value)
        assertEquals(setOf(1L, 2L), local.entries.keys)
        assertEquals("Tech", local.folders.single().name)
    }

    @Test
    fun pages_reuse_the_same_since_and_only_the_last_server_time_is_saved() = runTest {
        cursorStore.value = "2026-12-12T00:00:00Z"
        responses += page("2026-12-13T05:00:00Z", hasMore = true, next = "c1", entries = listOf(1))
        responses += page("2026-12-13T05:00:01Z", hasMore = true, next = "c2", entries = listOf(2))
        responses += page("2026-12-13T05:00:02Z", hasMore = false, next = null, entries = listOf(3))

        val result = engine.sync()

        assertTrue(result is SyncResult.Success)
        assertEquals(
            listOf("2026-12-12T00:00:00Z" to null, "2026-12-12T00:00:00Z" to "c1", "2026-12-12T00:00:00Z" to "c2"),
            calls,
        )
        assertEquals(listOf("2026-12-13T05:00:02Z"), cursorStore.saved)
    }

    @Test
    fun failure_mid_way_keeps_the_previous_since() = runTest {
        cursorStore.value = "2026-12-12T00:00:00Z"
        responses += page("2026-12-13T05:00:00Z", hasMore = true, next = "c1", entries = listOf(1))
        responses += ApiResult.NetworkError(IOException("offline"))

        val result = engine.sync()

        assertTrue(result is SyncResult.Failed)
        assertEquals("2026-12-12T00:00:00Z", cursorStore.value)
        assertTrue(cursorStore.saved.isEmpty())
        // The first page is kept; repeating it next time is harmless (upsert).
        assertEquals(setOf(1L), local.entries.keys)
    }

    @Test
    fun has_more_without_cursor_is_a_protocol_error() = runTest {
        responses += page("2026-12-13T05:00:00Z", hasMore = true, next = null)

        val result = engine.sync()

        assertTrue(result is SyncResult.ProtocolError)
        assertNull(cursorStore.value)
    }

    @Test
    fun endless_paging_is_bounded() = runTest {
        val bounded = SyncEngine(
            fetch = { _, cursor -> page("t", hasMore = true, next = (cursor ?: "c") + "x") },
            local = local, cursorStore = cursorStore, pending = pending, queue = queue, maxPages = 3,
        )
        assertTrue(bounded.sync() is SyncResult.ProtocolError)
        assertNull(cursorStore.value)
    }

    @Test
    fun queued_changes_are_flushed_before_pulling() = runTest {
        queue.enqueue(7, isRead = true)
        responses += page("2026-12-13T05:00:00Z", hasMore = false, next = null)

        engine.sync()

        assertEquals(listOf(1), flushed)
        assertTrue(pending.rows.isEmpty())
    }

    @Test
    fun unsent_newer_local_change_survives_server_state() = runTest {
        val offlineQueue = StateQueue(pending, { ApiResult.NetworkError(IOException()) }, { Long.MAX_VALUE - 10 })
        val offlineEngine = SyncEngine(
            fetch = { _, _ -> responses.removeFirst() },
            local = local, cursorStore = cursorStore, pending = pending, queue = offlineQueue,
        )
        offlineQueue.enqueue(1, isRead = true)
        responses += page(
            "2026-12-13T05:00:00Z", hasMore = false, next = null, entries = listOf(1),
            states = listOf(EntryStateDto(1, isRead = false, isStarred = true, updatedAt = "2026-12-13T04:00:00Z")),
        )

        offlineEngine.sync()

        assertEquals(true, local.entries[1]!!.isRead)
        assertEquals(true, local.entries[1]!!.isStarred)
        assertEquals(1, pending.rows.size)
    }
}
