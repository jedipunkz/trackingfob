package com.trackingfob.core.network.dto

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** docs/api.md 2: Candidate. */
@Serializable
data class CandidateDto(
    val id: String,
    @SerialName("feed_url") val feedUrl: String,
    @SerialName("site_url") val siteUrl: String?,
    val title: String,
    val description: String?,
    val score: Double,
    /** "link", "blogroll", "hn", "mastodon", "hatena". Kept as strings so new sources do not break decoding. */
    val sources: List<String>,
    @SerialName("linked_by") val linkedBy: List<LinkedByDto>,
    @SerialName("matched_terms") val matchedTerms: List<String>,
    @SerialName("sample_entries") val sampleEntries: List<SampleEntryDto>,
    /** "new" or "later". */
    val status: String,
    @SerialName("discovered_at") val discoveredAt: String,
)

@Serializable
data class LinkedByDto(
    @SerialName("subscription_id") val subscriptionId: String,
    val title: String,
)

@Serializable
data class SampleEntryDto(
    val title: String,
    val url: String,
    @SerialName("published_at") val publishedAt: String?,
)

@Serializable
data class RecommendationListResponse(
    val items: List<CandidateDto>,
    @SerialName("last_run_at") val lastRunAt: String?,
)

@Serializable
data class RecommendationSubscribeRequest(
    @SerialName("folder_id") val folderId: String? = null,
)

@Serializable
data class RefreshQueuedResponse(val queued: Boolean)

/** docs/api.md 2: InterestTerm. [mode] is "auto", "pinned" or "excluded". */
@Serializable
data class InterestTermDto(
    val term: String,
    val weight: Double,
    val mode: String,
)

@Serializable
data class InterestListResponse(val items: List<InterestTermDto>)

@Serializable
data class InterestModeRequest(val mode: String)

/** Recommendation list filter for GET /recommendations. */
enum class CandidateStatus(val wireValue: String) {
    NEW("new"),
    LATER("later"),
    ;

    override fun toString(): String = wireValue
}
