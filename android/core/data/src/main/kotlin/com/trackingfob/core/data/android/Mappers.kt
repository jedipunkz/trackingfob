package com.trackingfob.core.data.android

import com.trackingfob.core.data.model.Entry
import com.trackingfob.core.data.model.Menu
import com.trackingfob.core.data.model.MenuFolder
import com.trackingfob.core.data.model.MenuSubscription
import com.trackingfob.core.data.model.MenuUnfiled
import com.trackingfob.core.data.model.User
import com.trackingfob.core.data.sync.PendingState
import com.trackingfob.core.data.sync.Rfc3339
import com.trackingfob.core.database.entity.EntryEntity
import com.trackingfob.core.database.entity.EntryServerFields
import com.trackingfob.core.database.entity.FolderEntity
import com.trackingfob.core.database.entity.PendingStateEntity
import com.trackingfob.core.database.entity.SubscriptionEntity
import com.trackingfob.core.network.dto.EntryDetailDto
import com.trackingfob.core.network.dto.EntryDto
import com.trackingfob.core.network.dto.FolderDto
import com.trackingfob.core.network.dto.MenuResponse
import com.trackingfob.core.network.dto.MenuSubscriptionDto
import com.trackingfob.core.network.dto.SubscriptionDto
import com.trackingfob.core.network.dto.UserDto
import java.time.Instant

internal fun EntryDto.toServerFields() = EntryServerFields(
    id = id,
    feedId = feedId,
    subscriptionId = subscriptionId,
    feedTitle = feedTitle,
    url = url,
    title = title,
    author = author,
    summary = summary,
    publishedAt = Rfc3339.parseMillis(publishedAt) ?: 0L,
    isRead = isRead,
    isStarred = isStarred,
)

internal fun EntryDetailDto.toServerFields() = EntryServerFields(
    id = id,
    feedId = feedId,
    subscriptionId = subscriptionId,
    feedTitle = feedTitle,
    url = url,
    title = title,
    author = author,
    summary = summary,
    publishedAt = Rfc3339.parseMillis(publishedAt) ?: 0L,
    isRead = isRead,
    isStarred = isStarred,
)

internal fun EntryEntity.toModel() = Entry(
    id = id,
    feedId = feedId,
    subscriptionId = subscriptionId,
    feedTitle = feedTitle,
    url = url,
    title = title,
    author = author,
    summary = summary,
    publishedAt = Instant.ofEpochMilli(publishedAt),
    isRead = isRead,
    isStarred = isStarred,
    contentHtml = contentHtml,
)

internal fun FolderDto.toEntity() = FolderEntity(id, name, sortOrder, unreadCount)

internal fun SubscriptionDto.toEntity() = SubscriptionEntity(
    id = id,
    feedId = feedId,
    feedUrl = feedUrl,
    siteUrl = siteUrl,
    title = title,
    titleOverride = titleOverride,
    folderId = folderId,
    sortOrder = sortOrder,
    unreadCount = unreadCount,
    lastFetchedAt = lastFetchedAt,
    lastError = lastError,
    createdAt = createdAt,
)

internal fun PendingStateEntity.toModel() = PendingState(entryId, isRead, isStarred, updatedAt)

internal fun PendingState.toEntity() = PendingStateEntity(entryId, isRead, isStarred, updatedAt)

internal fun UserDto.toModel() = User(
    id = id,
    email = email,
    isAdmin = isAdmin,
    discoveryEnabled = discoveryEnabled,
    externalSearchEnabled = externalSearchEnabled,
    mastodonInstance = mastodonInstance,
)

internal fun MenuResponse.toModel() = Menu(
    allUnread = allUnread,
    starredCount = starredCount,
    recommendationsNew = recommendationsNew,
    folders = folders.sortedBy { it.sortOrder }.map { folder ->
        MenuFolder(
            id = folder.id,
            name = folder.name,
            sortOrder = folder.sortOrder,
            unreadCount = folder.unreadCount,
            subscriptions = folder.subscriptions.map { it.toModel() },
        )
    },
    unfiled = MenuUnfiled(unfiled.unreadCount, unfiled.subscriptions.map { it.toModel() }),
)

private fun MenuSubscriptionDto.toModel() =
    MenuSubscription(id, feedId, title, siteUrl, unreadCount, hasError)
