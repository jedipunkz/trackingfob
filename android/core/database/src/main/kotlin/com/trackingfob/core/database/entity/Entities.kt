package com.trackingfob.core.database.entity

import androidx.room3.ColumnInfo
import androidx.room3.Entity
import androidx.room3.Index
import androidx.room3.PrimaryKey

@Entity(tableName = "folders")
data class FolderEntity(
    @PrimaryKey val id: String,
    val name: String,
    @ColumnInfo(name = "sort_order") val sortOrder: Int,
    @ColumnInfo(name = "unread_count") val unreadCount: Int,
)

@Entity(tableName = "subscriptions", indices = [Index("folder_id"), Index("feed_id")])
data class SubscriptionEntity(
    @PrimaryKey val id: String,
    @ColumnInfo(name = "feed_id") val feedId: String,
    @ColumnInfo(name = "feed_url") val feedUrl: String,
    @ColumnInfo(name = "site_url") val siteUrl: String?,
    val title: String,
    @ColumnInfo(name = "title_override") val titleOverride: String?,
    @ColumnInfo(name = "folder_id") val folderId: String?,
    @ColumnInfo(name = "sort_order") val sortOrder: Int,
    @ColumnInfo(name = "unread_count") val unreadCount: Int,
    @ColumnInfo(name = "last_fetched_at") val lastFetchedAt: String?,
    @ColumnInfo(name = "last_error") val lastError: String?,
    @ColumnInfo(name = "created_at") val createdAt: String,
)

/**
 * Cached entry. Times are epoch milliseconds.
 *
 * [readChangedAt] / [starChangedAt] record when the flag was last changed on this device, so
 * the unread / starred lists can keep showing entries that were changed while the list was open
 * (see EntryDao.pagingSource).
 */
@Entity(
    tableName = "entries",
    indices = [
        Index(value = ["published_at", "id"]),
        Index("feed_id"),
        Index("subscription_id"),
    ],
)
data class EntryEntity(
    @PrimaryKey val id: Long,
    @ColumnInfo(name = "feed_id") val feedId: String,
    @ColumnInfo(name = "subscription_id") val subscriptionId: String,
    @ColumnInfo(name = "feed_title") val feedTitle: String,
    val url: String,
    val title: String,
    val author: String?,
    val summary: String?,
    @ColumnInfo(name = "published_at") val publishedAt: Long,
    @ColumnInfo(name = "is_read") val isRead: Boolean,
    @ColumnInfo(name = "is_starred") val isStarred: Boolean,
    @ColumnInfo(name = "content_html") val contentHtml: String?,
    @ColumnInfo(name = "read_changed_at") val readChangedAt: Long,
    @ColumnInfo(name = "star_changed_at") val starChangedAt: Long,
)

/** Server-side fields of an entry, used to upsert without touching local-only columns. */
data class EntryServerFields(
    val id: Long,
    val feedId: String,
    val subscriptionId: String,
    val feedTitle: String,
    val url: String,
    val title: String,
    val author: String?,
    val summary: String?,
    val publishedAt: Long,
    val isRead: Boolean,
    val isStarred: Boolean,
)

/**
 * Offline queue of read / star changes (design 4.5). One row per entry; a later change to the
 * same entry is merged into the row. A null flag means "not changed".
 */
@Entity(tableName = "pending_states")
data class PendingStateEntity(
    @PrimaryKey @ColumnInfo(name = "entry_id") val entryId: Long,
    @ColumnInfo(name = "is_read") val isRead: Boolean?,
    @ColumnInfo(name = "is_starred") val isStarred: Boolean?,
    /** Epoch milliseconds of the latest local change. */
    @ColumnInfo(name = "updated_at") val updatedAt: Long,
)

/** Last GET /menu response (JSON), so the left menu can be shown offline (design 5.3.1). */
@Entity(tableName = "menu_cache")
data class MenuCacheEntity(
    @PrimaryKey val id: Int = SINGLETON_ID,
    val json: String,
    @ColumnInfo(name = "fetched_at") val fetchedAt: Long,
) {
    companion object {
        const val SINGLETON_ID = 0
    }
}

/** Next GET /entries cursor per list (docs/api.md 3.3) for the paging RemoteMediator. */
@Entity(tableName = "entry_list_keys")
data class EntryListKeyEntity(
    @PrimaryKey @ColumnInfo(name = "list_key") val listKey: String,
    @ColumnInfo(name = "next_cursor") val nextCursor: String?,
    @ColumnInfo(name = "end_reached") val endReached: Boolean,
)
