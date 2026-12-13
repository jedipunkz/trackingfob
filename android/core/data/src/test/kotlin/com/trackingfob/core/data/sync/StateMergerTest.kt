package com.trackingfob.core.data.sync

import com.trackingfob.core.network.dto.EntryStateDto
import org.junit.Assert.assertEquals
import org.junit.Test

class StateMergerTest {

    private val serverTime = "2026-12-13T05:00:00Z"
    private val serverMillis = Rfc3339.parseMillis(serverTime)!!

    @Test
    fun server_state_applies_when_nothing_is_queued() {
        val result = StateMerger.merge(listOf(EntryStateDto(1, true, true, serverTime)), emptyMap())
        assertEquals(listOf(EntryFlags(1, isRead = true, isStarred = true)), result.apply)
        assertEquals(emptyList<PendingState>(), result.discard)
    }

    @Test
    fun newer_local_change_wins_only_for_the_flag_it_touched() {
        val local = PendingState(1, isRead = false, isStarred = null, updatedAt = serverMillis + 1)
        val result = StateMerger.merge(listOf(EntryStateDto(1, true, true, serverTime)), mapOf(1L to local))
        assertEquals(listOf(EntryFlags(1, isRead = false, isStarred = true)), result.apply)
        assertEquals(emptyList<PendingState>(), result.discard)
    }

    @Test
    fun newer_server_state_wins_and_discards_the_local_change() {
        val local = PendingState(1, isRead = false, isStarred = null, updatedAt = serverMillis - 1)
        val result = StateMerger.merge(listOf(EntryStateDto(1, true, false, serverTime)), mapOf(1L to local))
        assertEquals(listOf(EntryFlags(1, isRead = true, isStarred = false)), result.apply)
        assertEquals(listOf(local), result.discard)
    }

    @Test
    fun overlay_puts_queued_flags_on_server_entries() {
        val local = PendingState(2, isRead = true, isStarred = null, updatedAt = 1)
        val out = StateMerger.overlay(listOf(entry(1), entry(2, isStarred = true)), mapOf(2L to local))
        assertEquals(false, out[0].isRead)
        assertEquals(true, out[1].isRead)
        assertEquals(true, out[1].isStarred)
    }
}
