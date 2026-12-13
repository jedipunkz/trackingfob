package com.trackingfob.core.data.sync

import com.trackingfob.core.network.ApiResult
import com.trackingfob.core.network.dto.EntryStateUpdate
import com.trackingfob.core.network.dto.EntryStateUpdateRequest
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.IOException

class StateQueueTest {

    private val store = FakePendingStateStore()
    private var now = 1_000L
    private val sent = mutableListOf<EntryStateUpdateRequest>()
    private var response: (EntryStateUpdateRequest) -> ApiResult<Unit> = { ApiResult.Success(Unit) }
    private val queue = StateQueue(store, { req -> sent += req; response(req) }, { now })

    @Test
    fun changes_to_the_same_entry_are_merged() = runTest {
        queue.enqueue(1, isRead = true)
        now = 2_000
        queue.enqueue(1, isStarred = true)
        now = 3_000
        queue.enqueue(1, isRead = false)

        assertEquals(PendingState(1, isRead = false, isStarred = true, updatedAt = 3_000), store.rows[1])
    }

    @Test
    fun timestamps_increase_even_if_the_clock_does_not() = runTest {
        queue.enqueue(1, isRead = true)
        queue.enqueue(1, isRead = false)
        assertEquals(1_001L, store.rows[1]!!.updatedAt)
    }

    @Test
    fun flush_sends_only_changed_flags_and_empties_the_queue() = runTest {
        queue.enqueue(1, isRead = true)
        now++
        queue.enqueue(2, isStarred = false)

        val result = queue.flush()

        assertEquals(FlushResult.Done(sent = 2, dropped = 0), result)
        assertEquals(
            listOf(EntryStateUpdate(1, isRead = true), EntryStateUpdate(2, isStarred = false)),
            sent.single().items,
        )
        assertTrue(store.rows.isEmpty())
    }

    @Test
    fun flush_splits_into_batches_of_500() = runTest {
        repeat(1_201) { queue.enqueue(it.toLong(), isRead = true); now++ }

        queue.flush()

        assertEquals(listOf(500, 500, 201), sent.map { it.items.size })
        assertTrue(store.rows.isEmpty())
    }

    @Test
    fun network_error_keeps_the_queue() = runTest {
        queue.enqueue(1, isRead = true)
        response = { ApiResult.NetworkError(IOException("offline")) }

        val result = queue.flush()

        assertTrue(result is FlushResult.Retry)
        assertEquals(1, store.rows.size)
    }

    @Test
    fun server_error_and_rate_limit_keep_the_queue() = runTest {
        queue.enqueue(1, isRead = true)
        for (code in listOf(401, 429, 500, 503)) {
            response = { ApiResult.HttpError(code, null) }
            assertTrue(queue.flush() is FlushResult.Retry)
            assertEquals(1, store.rows.size)
        }
    }

    @Test
    fun permanently_rejected_batch_is_dropped() = runTest {
        queue.enqueue(1, isRead = true)
        response = { ApiResult.HttpError(422, null) }

        assertEquals(FlushResult.Done(sent = 0, dropped = 1), queue.flush())
        assertTrue(store.rows.isEmpty())
    }

    @Test
    fun change_queued_during_an_in_flight_flush_is_not_lost() = runTest {
        queue.enqueue(1, isRead = true)
        var first = true
        response = {
            if (first) {
                first = false
                // While PUT /entries/state is in flight the user toggles the entry again.
                store.rows[1] = store.rows[1]!!.mergedWith(PendingState(1, isRead = false, isStarred = null, updatedAt = 5_000))
            }
            ApiResult.Success(Unit)
        }

        queue.flush()

        // The newer change was not deleted with the first batch; it went out in a second one.
        assertEquals(
            listOf(listOf(EntryStateUpdate(1, isRead = true)), listOf(EntryStateUpdate(1, isRead = false))),
            sent.map { it.items },
        )
        assertTrue(store.rows.isEmpty())
    }
}
