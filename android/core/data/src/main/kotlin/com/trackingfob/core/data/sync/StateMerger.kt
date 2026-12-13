package com.trackingfob.core.data.sync

import com.trackingfob.core.network.dto.EntryDto
import com.trackingfob.core.network.dto.EntryStateDto

/** Read / star flags to write into the local cache. */
data class EntryFlags(val entryId: Long, val isRead: Boolean, val isStarred: Boolean)

data class MergeResult(
    val apply: List<EntryFlags>,
    /** Queued changes that lost against a newer server state and must be discarded. */
    val discard: List<PendingState>,
)

/**
 * Last-write-wins merge of server states with queued local changes (design 4.5): the newer
 * `updated_at` wins. A queued change only overrides the flags it touched.
 */
object StateMerger {

    fun merge(serverStates: List<EntryStateDto>, pending: Map<Long, PendingState>): MergeResult {
        val apply = ArrayList<EntryFlags>(serverStates.size)
        val discard = ArrayList<PendingState>()
        for (state in serverStates) {
            val local = pending[state.entryId]
            if (local == null) {
                apply += EntryFlags(state.entryId, state.isRead, state.isStarred)
                continue
            }
            val serverTime = Rfc3339.parseMillis(state.updatedAt) ?: Long.MIN_VALUE
            if (local.updatedAt > serverTime) {
                apply += EntryFlags(
                    state.entryId,
                    isRead = local.isRead ?: state.isRead,
                    isStarred = local.isStarred ?: state.isStarred,
                )
            } else {
                apply += EntryFlags(state.entryId, state.isRead, state.isStarred)
                discard += local
            }
        }
        return MergeResult(apply, discard)
    }

    /** Entry list items from the server, with queued local flags on top (not yet uploaded). */
    fun overlay(entries: List<EntryDto>, pending: Map<Long, PendingState>): List<EntryDto> =
        entries.map { entry ->
            val local = pending[entry.id] ?: return@map entry
            entry.copy(
                isRead = local.isRead ?: entry.isRead,
                isStarred = local.isStarred ?: entry.isStarred,
            )
        }
}
