package com.trackingfob.core.data.sync

import com.trackingfob.core.network.dto.EntryDto
import com.trackingfob.core.network.dto.FolderDto
import com.trackingfob.core.network.dto.SubscriptionDto

class FakePendingStateStore : PendingStateStore {
    val rows = linkedMapOf<Long, PendingState>()

    override suspend fun get(entryId: Long) = rows[entryId]
    override suspend fun getAll(entryIds: List<Long>) = entryIds.mapNotNull { rows[it] }
    override suspend fun upsert(state: PendingState) {
        rows[state.entryId] = state
    }

    override suspend fun oldest(limit: Int) =
        rows.values.sortedWith(compareBy({ it.updatedAt }, { it.entryId })).take(limit)

    override suspend fun deleteIfUnchanged(entryId: Long, updatedAt: Long) {
        if (rows[entryId]?.updatedAt == updatedAt) rows.remove(entryId)
    }
}

class FakeSyncLocalStore : SyncLocalStore {
    var folders: List<FolderDto> = emptyList()
    var subscriptions: List<SubscriptionDto> = emptyList()
    val entries = linkedMapOf<Long, EntryDto>()

    override suspend fun replaceFoldersAndSubscriptions(folders: List<FolderDto>, subscriptions: List<SubscriptionDto>) {
        this.folders = folders
        this.subscriptions = subscriptions
    }

    override suspend fun upsertEntries(entries: List<EntryDto>) {
        entries.forEach { this.entries[it.id] = it }
    }

    override suspend fun applyFlags(flags: List<EntryFlags>) {
        flags.forEach { f ->
            entries[f.entryId]?.let { entries[f.entryId] = it.copy(isRead = f.isRead, isStarred = f.isStarred) }
        }
    }
}

class FakeCursorStore(var value: String? = null) : SyncCursorStore {
    val saved = mutableListOf<String>()
    override suspend fun lastServerTime() = value
    override suspend fun saveServerTime(serverTime: String) {
        value = serverTime
        saved += serverTime
    }
}

fun entry(id: Long, isRead: Boolean = false, isStarred: Boolean = false) = EntryDto(
    id = id,
    feedId = "fd1",
    subscriptionId = "s1",
    feedTitle = "Blog",
    url = "https://example.com/$id",
    title = "Entry $id",
    author = null,
    summary = null,
    publishedAt = "2026-12-13T05:14:36Z",
    isRead = isRead,
    isStarred = isStarred,
)
