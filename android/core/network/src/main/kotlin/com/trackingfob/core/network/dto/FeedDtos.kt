package com.trackingfob.core.network.dto

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** docs/api.md 2: Folder. */
@Serializable
data class FolderDto(
    val id: String,
    val name: String,
    @SerialName("sort_order") val sortOrder: Int,
    @SerialName("unread_count") val unreadCount: Int,
)

@Serializable
data class FolderListResponse(val items: List<FolderDto>)

@Serializable
data class FolderNameRequest(val name: String)

@Serializable
data class FolderOrderRequest(@SerialName("folder_ids") val folderIds: List<String>)

@Serializable
data class SubscriptionOrderRequest(@SerialName("subscription_ids") val subscriptionIds: List<String>)

/** docs/api.md 2: Subscription. */
@Serializable
data class SubscriptionDto(
    val id: String,
    @SerialName("feed_id") val feedId: String,
    @SerialName("feed_url") val feedUrl: String,
    @SerialName("site_url") val siteUrl: String?,
    val title: String,
    @SerialName("title_override") val titleOverride: String?,
    @SerialName("folder_id") val folderId: String?,
    @SerialName("sort_order") val sortOrder: Int,
    @SerialName("unread_count") val unreadCount: Int,
    @SerialName("last_fetched_at") val lastFetchedAt: String?,
    @SerialName("last_error") val lastError: String?,
    @SerialName("created_at") val createdAt: String,
)

@Serializable
data class SubscriptionListResponse(val items: List<SubscriptionDto>)

@Serializable
data class CreateSubscriptionRequest(
    val url: String,
    @SerialName("folder_id") val folderId: String? = null,
    @SerialName("title_override") val titleOverride: String? = null,
)

/**
 * PATCH /subscriptions/{id}. Null = unchanged. `folder_id: ""` moves the subscription to
 * "unfiled"; `title_override: ""` clears the override (docs/api.md 1, 3.2).
 */
@Serializable
data class UpdateSubscriptionRequest(
    @SerialName("title_override") val titleOverride: String? = null,
    @SerialName("folder_id") val folderId: String? = null,
)

/** docs/api.md 3.2: Menu. */
@Serializable
data class MenuResponse(
    @SerialName("all_unread") val allUnread: Int,
    @SerialName("starred_count") val starredCount: Int,
    @SerialName("recommendations_new") val recommendationsNew: Int,
    val folders: List<MenuFolderDto>,
    val unfiled: MenuUnfiledDto,
)

@Serializable
data class MenuFolderDto(
    val id: String,
    val name: String,
    @SerialName("sort_order") val sortOrder: Int,
    @SerialName("unread_count") val unreadCount: Int,
    val subscriptions: List<MenuSubscriptionDto>,
)

@Serializable
data class MenuUnfiledDto(
    @SerialName("unread_count") val unreadCount: Int,
    val subscriptions: List<MenuSubscriptionDto>,
)

@Serializable
data class MenuSubscriptionDto(
    val id: String,
    @SerialName("feed_id") val feedId: String,
    val title: String,
    @SerialName("site_url") val siteUrl: String?,
    @SerialName("unread_count") val unreadCount: Int,
    @SerialName("has_error") val hasError: Boolean,
)
