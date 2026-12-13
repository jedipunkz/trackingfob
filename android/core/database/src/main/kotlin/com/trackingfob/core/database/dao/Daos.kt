package com.trackingfob.core.database.dao

import androidx.paging.PagingSource
import androidx.room3.Dao
import androidx.room3.DaoReturnTypeConverters
import androidx.room3.Query
import androidx.room3.Transaction
import androidx.room3.Upsert
import androidx.room3.paging.PagingSourceDaoReturnTypeConverter
import com.trackingfob.core.database.entity.EntryEntity
import com.trackingfob.core.database.entity.EntryListKeyEntity
import com.trackingfob.core.database.entity.EntryServerFields
import com.trackingfob.core.database.entity.FolderEntity
import com.trackingfob.core.database.entity.MenuCacheEntity
import com.trackingfob.core.database.entity.PendingStateEntity
import com.trackingfob.core.database.entity.SubscriptionEntity
import kotlinx.coroutines.flow.Flow

@Dao
interface FolderDao {
    @Query("SELECT * FROM folders ORDER BY sort_order")
    fun observeAll(): Flow<List<FolderEntity>>

    @Query("SELECT * FROM folders ORDER BY sort_order")
    suspend fun getAll(): List<FolderEntity>

    @Upsert
    suspend fun upsertAll(folders: List<FolderEntity>)

    @Query("DELETE FROM folders")
    suspend fun deleteAll()

    /** /sync always returns every folder, so the table is replaced. */
    @Transaction
    suspend fun replaceAll(folders: List<FolderEntity>) {
        deleteAll()
        upsertAll(folders)
    }
}

@Dao
interface SubscriptionDao {
    @Query("SELECT * FROM subscriptions ORDER BY sort_order")
    fun observeAll(): Flow<List<SubscriptionEntity>>

    @Upsert
    suspend fun upsertAll(subscriptions: List<SubscriptionEntity>)

    @Query("DELETE FROM subscriptions")
    suspend fun deleteAll()

    @Query("DELETE FROM subscriptions WHERE id = :id")
    suspend fun delete(id: String)

    /** /sync always returns every subscription, so the table is replaced. */
    @Transaction
    suspend fun replaceAll(subscriptions: List<SubscriptionEntity>) {
        deleteAll()
        upsertAll(subscriptions)
    }
}

@Dao
@DaoReturnTypeConverters(PagingSourceDaoReturnTypeConverter::class)
interface EntryDao {

    /**
     * Entries of one list, newest first (same order as the server: published_at desc, id desc).
     *
     * - [feedId]: restrict to one feed, or null.
     * - [folderMode]: 0 = any folder, 1 = subscriptions in [folderId], 2 = unfiled.
     * - [status]: "unread", "starred" or "all". Entries whose flag was changed on this device at
     *   or after [sessionStart] stay visible, so marking an entry read does not make it jump out
     *   of the list the user is looking at.
     */
    @Query(
        """
        SELECT e.* FROM entries e
        LEFT JOIN subscriptions s ON s.id = e.subscription_id
        WHERE (:feedId IS NULL OR e.feed_id = :feedId)
          AND (:folderMode = 0
               OR (:folderMode = 1 AND s.folder_id = :folderId)
               OR (:folderMode = 2 AND s.folder_id IS NULL))
          AND (:status != 'unread' OR e.is_read = 0 OR e.read_changed_at >= :sessionStart)
          AND (:status != 'starred' OR e.is_starred = 1 OR e.star_changed_at >= :sessionStart)
        ORDER BY e.published_at DESC, e.id DESC
        """,
    )
    fun pagingSource(
        feedId: String?,
        folderMode: Int,
        folderId: String?,
        status: String,
        sessionStart: Long,
    ): PagingSource<Int, EntryEntity>

    /** Ids of unread entries of one list published at or before [before] (offline mark-all-read). */
    @Query(
        """
        SELECT e.id FROM entries e
        LEFT JOIN subscriptions s ON s.id = e.subscription_id
        WHERE e.is_read = 0 AND e.published_at <= :before
          AND (:feedId IS NULL OR e.feed_id = :feedId)
          AND (:folderMode = 0
               OR (:folderMode = 1 AND s.folder_id = :folderId)
               OR (:folderMode = 2 AND s.folder_id IS NULL))
        """,
    )
    suspend fun unreadIds(feedId: String?, folderMode: Int, folderId: String?, before: Long): List<Long>

    @Query("SELECT * FROM entries WHERE id = :id")
    fun observe(id: Long): Flow<EntryEntity?>

    @Query("SELECT * FROM entries WHERE id = :id")
    suspend fun get(id: Long): EntryEntity?

    @Query("SELECT id FROM entries WHERE id IN (:ids)")
    suspend fun existingIds(ids: List<Long>): List<Long>

    @Upsert
    suspend fun insertNew(entries: List<EntryEntity>)

    @Query(
        """
        UPDATE entries SET feed_id = :feedId, subscription_id = :subscriptionId,
            feed_title = :feedTitle, url = :url, title = :title, author = :author,
            summary = :summary, published_at = :publishedAt, is_read = :isRead,
            is_starred = :isStarred
        WHERE id = :id
        """,
    )
    suspend fun updateServerFields(
        id: Long,
        feedId: String,
        subscriptionId: String,
        feedTitle: String,
        url: String,
        title: String,
        author: String?,
        summary: String?,
        publishedAt: Long,
        isRead: Boolean,
        isStarred: Boolean,
    )

    /**
     * Inserts or updates entries from the server, keeping the local-only columns (cached
     * content_html and *_changed_at) of existing rows.
     */
    @Transaction
    suspend fun upsertFromServer(entries: List<EntryServerFields>) {
        if (entries.isEmpty()) return
        val existing = entries.map { it.id }.chunked(MAX_SQL_VARIABLES)
            .flatMap { existingIds(it) }
            .toHashSet()
        val (update, insert) = entries.partition { it.id in existing }
        update.forEach {
            updateServerFields(
                it.id, it.feedId, it.subscriptionId, it.feedTitle, it.url, it.title, it.author,
                it.summary, it.publishedAt, it.isRead, it.isStarred,
            )
        }
        insertNew(
            insert.map {
                EntryEntity(
                    id = it.id, feedId = it.feedId, subscriptionId = it.subscriptionId,
                    feedTitle = it.feedTitle, url = it.url, title = it.title, author = it.author,
                    summary = it.summary, publishedAt = it.publishedAt, isRead = it.isRead,
                    isStarred = it.isStarred, contentHtml = null, readChangedAt = 0,
                    starChangedAt = 0,
                )
            },
        )
    }

    @Query("UPDATE entries SET content_html = :html WHERE id = :id")
    suspend fun setContent(id: Long, html: String?)

    @Query("UPDATE entries SET is_read = :isRead, read_changed_at = :changedAt WHERE id = :id")
    suspend fun setRead(id: Long, isRead: Boolean, changedAt: Long)

    @Query("UPDATE entries SET is_starred = :isStarred, star_changed_at = :changedAt WHERE id = :id")
    suspend fun setStarred(id: Long, isStarred: Boolean, changedAt: Long)

    /** Applies a state from the server (no local change marker). */
    @Query("UPDATE entries SET is_read = :isRead, is_starred = :isStarred WHERE id = :id")
    suspend fun applyServerState(id: Long, isRead: Boolean, isStarred: Boolean)

    @Query("DELETE FROM entries WHERE subscription_id = :subscriptionId")
    suspend fun deleteBySubscription(subscriptionId: String)

    /** Retention on the device: drop old, unstarred entries (server keeps 180 days, design 4.3.1). */
    @Query("DELETE FROM entries WHERE is_starred = 0 AND published_at < :before")
    suspend fun deleteOlderThan(before: Long)

    companion object {
        const val MAX_SQL_VARIABLES = 900
    }
}

@Dao
interface PendingStateDao {
    @Query("SELECT * FROM pending_states WHERE entry_id = :entryId")
    suspend fun get(entryId: Long): PendingStateEntity?

    @Query("SELECT * FROM pending_states WHERE entry_id IN (:ids)")
    suspend fun getAll(ids: List<Long>): List<PendingStateEntity>

    @Upsert
    suspend fun upsert(state: PendingStateEntity)

    @Query("SELECT * FROM pending_states ORDER BY updated_at, entry_id LIMIT :limit")
    suspend fun oldest(limit: Int): List<PendingStateEntity>

    @Query("DELETE FROM pending_states WHERE entry_id = :entryId AND updated_at = :updatedAt")
    suspend fun deleteIfUnchanged(entryId: Long, updatedAt: Long)

    @Query("DELETE FROM pending_states WHERE entry_id = :entryId")
    suspend fun delete(entryId: Long)

    @Query("SELECT COUNT(*) FROM pending_states")
    fun observeCount(): Flow<Int>
}

@Dao
interface MenuCacheDao {
    @Query("SELECT * FROM menu_cache WHERE id = 0")
    fun observe(): Flow<MenuCacheEntity?>

    @Upsert
    suspend fun upsert(cache: MenuCacheEntity)
}

@Dao
interface EntryListKeyDao {
    @Query("SELECT * FROM entry_list_keys WHERE list_key = :listKey")
    suspend fun get(listKey: String): EntryListKeyEntity?

    @Upsert
    suspend fun upsert(key: EntryListKeyEntity)

    @Query("DELETE FROM entry_list_keys")
    suspend fun deleteAll()
}
