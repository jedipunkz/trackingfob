package com.trackingfob.core.network.dto

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** docs/api.md 2: Entry (list item). */
@Serializable
data class EntryDto(
    val id: Long,
    @SerialName("feed_id") val feedId: String,
    @SerialName("subscription_id") val subscriptionId: String,
    @SerialName("feed_title") val feedTitle: String,
    val url: String,
    val title: String,
    val author: String?,
    val summary: String?,
    @SerialName("published_at") val publishedAt: String,
    @SerialName("is_read") val isRead: Boolean,
    @SerialName("is_starred") val isStarred: Boolean,
)

/** docs/api.md 2: EntryDetail = Entry + content_html. */
@Serializable
data class EntryDetailDto(
    val id: Long,
    @SerialName("feed_id") val feedId: String,
    @SerialName("subscription_id") val subscriptionId: String,
    @SerialName("feed_title") val feedTitle: String,
    val url: String,
    val title: String,
    val author: String?,
    val summary: String?,
    @SerialName("published_at") val publishedAt: String,
    @SerialName("is_read") val isRead: Boolean,
    @SerialName("is_starred") val isStarred: Boolean,
    @SerialName("content_html") val contentHtml: String?,
)

@Serializable
data class EntryPageResponse(
    val items: List<EntryDto>,
    @SerialName("next_cursor") val nextCursor: String?,
)

/** docs/api.md 2: EntryState. */
@Serializable
data class EntryStateDto(
    @SerialName("entry_id") val entryId: Long,
    @SerialName("is_read") val isRead: Boolean,
    @SerialName("is_starred") val isStarred: Boolean,
    @SerialName("updated_at") val updatedAt: String,
)

/** One item of PUT /entries/state. A null flag is omitted, i.e. left unchanged. */
@Serializable
data class EntryStateUpdate(
    @SerialName("entry_id") val entryId: Long,
    @SerialName("is_read") val isRead: Boolean? = null,
    @SerialName("is_starred") val isStarred: Boolean? = null,
)

@Serializable
data class EntryStateUpdateRequest(val items: List<EntryStateUpdate>) {
    companion object {
        /** docs/api.md 3.3: at most 500 items per request. */
        const val MAX_ITEMS = 500
    }
}

/**
 * POST /entries/mark-all-read. Omit both [feedId] and [folderId] for all entries;
 * `folder_id: "none"` targets unfiled subscriptions.
 */
@Serializable
data class MarkAllReadRequest(
    @SerialName("feed_id") val feedId: String? = null,
    @SerialName("folder_id") val folderId: String? = null,
    val before: String,
)

@Serializable
data class MarkAllReadResponse(val updated: Int)

@Serializable
data class UnreadCountResponse(val unread: Int)

/** docs/api.md 3.4: GET /sync. */
@Serializable
data class SyncResponse(
    @SerialName("server_time") val serverTime: String,
    val folders: List<FolderDto>,
    val subscriptions: List<SubscriptionDto>,
    val entries: List<EntryDto>,
    val states: List<EntryStateDto>,
    @SerialName("has_more") val hasMore: Boolean,
    @SerialName("next_cursor") val nextCursor: String?,
)

/** Query value of `status` for GET /entries. */
enum class EntryStatus(val wireValue: String) {
    UNREAD("unread"),
    STARRED("starred"),
    ALL("all"),
    ;

    override fun toString(): String = wireValue
}
