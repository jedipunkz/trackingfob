package com.trackingfob.android.navigation

import androidx.navigation3.runtime.NavKey
import com.trackingfob.core.data.model.EntryFilter
import com.trackingfob.core.data.model.EntrySource
import com.trackingfob.feature.feeds.MenuSelection
import kotlinx.serialization.Serializable

/** Navigation 3 keys. They are saved in the back stack, so they only hold plain values. */
@Serializable
data class EntryListKey(
    val kind: ListKind,
    val id: String? = null,
    val subscriptionId: String? = null,
    val title: String? = null,
) : NavKey

@Serializable
enum class ListKind { ALL, STARRED, FOLDER, UNFILED, FEED }

@Serializable
data class EntryDetailKey(val entryId: Long) : NavKey

@Serializable
data object RecommendationsKey : NavKey

@Serializable
data object InterestsKey : NavKey

@Serializable
data class AddSubscriptionKey(val sharedUrl: String? = null) : NavKey

@Serializable
data object SettingsKey : NavKey

@Serializable
data object InvitesKey : NavKey

val EntryListKey.source: EntrySource
    get() = when (kind) {
        ListKind.ALL, ListKind.STARRED -> EntrySource.All
        ListKind.FOLDER -> EntrySource.Folder(requireNotNull(id))
        ListKind.UNFILED -> EntrySource.Unfiled
        ListKind.FEED -> EntrySource.Feed(requireNotNull(id))
    }

val EntryListKey.initialFilter: EntryFilter
    get() = if (kind == ListKind.STARRED) EntryFilter.STARRED else EntryFilter.UNREAD

/** Top-level destination of a left-menu item. */
fun MenuSelection.toKey(): NavKey = when (this) {
    MenuSelection.All -> EntryListKey(ListKind.ALL)
    MenuSelection.Starred -> EntryListKey(ListKind.STARRED)
    MenuSelection.Recommendations -> RecommendationsKey
    is MenuSelection.Folder -> EntryListKey(ListKind.FOLDER, id = folderId, title = name)
    MenuSelection.Unfiled -> EntryListKey(ListKind.UNFILED)
    is MenuSelection.Feed -> EntryListKey(ListKind.FEED, id = feedId, subscriptionId = subscriptionId, title = title)
    MenuSelection.AddSubscription -> AddSubscriptionKey()
    MenuSelection.Settings -> SettingsKey
    MenuSelection.Invites -> InvitesKey
}

/** Which menu item to highlight for the root of the back stack. */
fun NavKey.toSelection(): MenuSelection? = when (this) {
    is EntryListKey -> when (kind) {
        ListKind.ALL -> MenuSelection.All
        ListKind.STARRED -> MenuSelection.Starred
        ListKind.FOLDER -> MenuSelection.Folder(id.orEmpty(), title.orEmpty())
        ListKind.UNFILED -> MenuSelection.Unfiled
        ListKind.FEED -> MenuSelection.Feed(subscriptionId.orEmpty(), id.orEmpty(), title.orEmpty())
    }
    RecommendationsKey, InterestsKey -> MenuSelection.Recommendations
    is AddSubscriptionKey -> MenuSelection.AddSubscription
    SettingsKey -> MenuSelection.Settings
    InvitesKey -> MenuSelection.Invites
    else -> null
}
