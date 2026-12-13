package com.trackingfob.core.data.android

import androidx.room3.withWriteTransaction
import com.trackingfob.core.data.sync.EntryFlags
import com.trackingfob.core.data.sync.EntryListStore
import com.trackingfob.core.data.sync.ListCursor
import com.trackingfob.core.data.sync.PendingState
import com.trackingfob.core.data.sync.PendingStateStore
import com.trackingfob.core.data.sync.SyncLocalStore
import com.trackingfob.core.database.TrackingfobDatabase
import com.trackingfob.core.database.dao.EntryDao
import com.trackingfob.core.database.entity.EntryListKeyEntity
import com.trackingfob.core.network.dto.EntryDto
import com.trackingfob.core.network.dto.FolderDto
import com.trackingfob.core.network.dto.SubscriptionDto
import javax.inject.Inject

class RoomPendingStateStore @Inject constructor(
    private val db: TrackingfobDatabase,
) : PendingStateStore {
    private val dao get() = db.pendingStateDao()

    override suspend fun get(entryId: Long): PendingState? = dao.get(entryId)?.toModel()

    override suspend fun getAll(entryIds: List<Long>): List<PendingState> =
        entryIds.chunked(EntryDao.MAX_SQL_VARIABLES).flatMap { chunk -> dao.getAll(chunk).map { it.toModel() } }

    override suspend fun upsert(state: PendingState) = dao.upsert(state.toEntity())

    override suspend fun oldest(limit: Int): List<PendingState> = dao.oldest(limit).map { it.toModel() }

    override suspend fun deleteIfUnchanged(entryId: Long, updatedAt: Long) =
        dao.deleteIfUnchanged(entryId, updatedAt)
}

class RoomSyncLocalStore @Inject constructor(
    private val db: TrackingfobDatabase,
) : SyncLocalStore {

    override suspend fun replaceFoldersAndSubscriptions(
        folders: List<FolderDto>,
        subscriptions: List<SubscriptionDto>,
    ) {
        db.withWriteTransaction {
            db.folderDao().replaceAll(folders.map { it.toEntity() })
            db.subscriptionDao().replaceAll(subscriptions.map { it.toEntity() })
        }
    }

    override suspend fun upsertEntries(entries: List<EntryDto>) {
        db.entryDao().upsertFromServer(entries.map { it.toServerFields() })
    }

    override suspend fun applyFlags(flags: List<EntryFlags>) {
        if (flags.isEmpty()) return
        db.withWriteTransaction {
            flags.forEach { db.entryDao().applyServerState(it.entryId, it.isRead, it.isStarred) }
        }
    }
}

class RoomEntryListStore @Inject constructor(
    private val db: TrackingfobDatabase,
) : EntryListStore {

    override suspend fun cursor(listKey: String): ListCursor? =
        db.entryListKeyDao().get(listKey)?.let { ListCursor(it.nextCursor, it.endReached) }

    override suspend fun saveCursor(listKey: String, cursor: ListCursor) =
        db.entryListKeyDao().upsert(EntryListKeyEntity(listKey, cursor.nextCursor, cursor.endReached))

    override suspend fun upsertEntries(entries: List<EntryDto>) =
        db.entryDao().upsertFromServer(entries.map { it.toServerFields() })
}
