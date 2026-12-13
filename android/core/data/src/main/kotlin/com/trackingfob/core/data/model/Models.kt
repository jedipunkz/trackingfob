package com.trackingfob.core.data.model

import java.time.Instant

data class User(
    val id: String,
    val email: String,
    val isAdmin: Boolean,
    val discoveryEnabled: Boolean,
    val externalSearchEnabled: Boolean,
    val mastodonInstance: String?,
)

/** Left menu (design 5.3.1, docs/api.md 3.2 Menu). */
data class Menu(
    val allUnread: Int,
    val starredCount: Int,
    val recommendationsNew: Int,
    val folders: List<MenuFolder>,
    val unfiled: MenuUnfiled,
)

data class MenuFolder(
    val id: String,
    val name: String,
    val sortOrder: Int,
    val unreadCount: Int,
    val subscriptions: List<MenuSubscription>,
)

data class MenuUnfiled(
    val unreadCount: Int,
    val subscriptions: List<MenuSubscription>,
)

data class MenuSubscription(
    val id: String,
    val feedId: String,
    val title: String,
    val siteUrl: String?,
    val unreadCount: Int,
    val hasError: Boolean,
)

/** Which entries a list shows (left menu selection). */
sealed interface EntrySource {
    /** Stable string used to key paging cursors and saved state. */
    val key: String

    data object All : EntrySource {
        override val key: String = "all"
    }

    data class Folder(val folderId: String) : EntrySource {
        override val key: String = "folder:$folderId"
    }

    data object Unfiled : EntrySource {
        override val key: String = "unfiled"
    }

    data class Feed(val feedId: String) : EntrySource {
        override val key: String = "feed:$feedId"
    }
}

enum class EntryFilter(val wireValue: String) {
    UNREAD("unread"),
    STARRED("starred"),
    ALL("all"),
}

data class Entry(
    val id: Long,
    val feedId: String,
    val subscriptionId: String,
    val feedTitle: String,
    val url: String,
    val title: String,
    val author: String?,
    val summary: String?,
    val publishedAt: Instant,
    val isRead: Boolean,
    val isStarred: Boolean,
    val contentHtml: String?,
)

data class Folder(
    val id: String,
    val name: String,
    val sortOrder: Int,
)

data class Subscription(
    val id: String,
    val feedId: String,
    val feedUrl: String,
    val title: String,
    val folderId: String?,
)

enum class CandidateSource(val wireValue: String) {
    LINK("link"),
    BLOGROLL("blogroll"),
    HACKER_NEWS("hn"),
    MASTODON("mastodon"),
    HATENA("hatena"),
    ;

    companion object {
        fun fromWire(value: String): CandidateSource? = entries.firstOrNull { it.wireValue == value }
    }
}

data class Candidate(
    val id: String,
    val feedUrl: String,
    val siteUrl: String?,
    val title: String,
    val description: String?,
    val score: Double,
    val sources: List<CandidateSource>,
    val linkedBy: List<String>,
    val matchedTerms: List<String>,
    val sampleEntries: List<SampleEntry>,
)

data class SampleEntry(val title: String, val url: String)

data class Recommendations(
    val items: List<Candidate>,
    val lastRunAt: Instant?,
)

enum class InterestMode(val wireValue: String) {
    AUTO("auto"),
    PINNED("pinned"),
    EXCLUDED("excluded"),
    ;

    companion object {
        fun fromWire(value: String): InterestMode = entries.firstOrNull { it.wireValue == value } ?: AUTO
    }
}

data class InterestTerm(val term: String, val weight: Double, val mode: InterestMode)

enum class InviteStatus { ACTIVE, USED, EXPIRED, UNKNOWN }

data class Invite(
    val id: String,
    val email: String?,
    val status: InviteStatus,
    val createdAt: Instant,
    val expiresAt: Instant,
    val usedAt: Instant?,
    val usedByEmail: String?,
)

data class CreatedInvite(val invite: Invite, val code: String)
