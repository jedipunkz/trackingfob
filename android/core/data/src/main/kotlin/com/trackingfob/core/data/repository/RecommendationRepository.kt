package com.trackingfob.core.data.repository

import com.trackingfob.core.data.model.Candidate
import com.trackingfob.core.data.model.CandidateSource
import com.trackingfob.core.data.model.DataResult
import com.trackingfob.core.data.model.InterestMode
import com.trackingfob.core.data.model.InterestTerm
import com.trackingfob.core.data.model.Recommendations
import com.trackingfob.core.data.model.SampleEntry
import com.trackingfob.core.data.model.map
import com.trackingfob.core.data.model.toDataError
import com.trackingfob.core.data.model.toDataResult
import com.trackingfob.core.data.sync.Rfc3339
import com.trackingfob.core.network.ApiResult
import com.trackingfob.core.network.TrackingfobApi
import com.trackingfob.core.network.apiCall
import com.trackingfob.core.network.dto.CandidateDto
import com.trackingfob.core.network.dto.CandidateStatus
import com.trackingfob.core.network.dto.InterestModeRequest
import com.trackingfob.core.network.dto.InterestTermDto
import com.trackingfob.core.network.dto.RecommendationSubscribeRequest
import com.trackingfob.core.data.model.DataError
import javax.inject.Inject
import javax.inject.Singleton

sealed interface RefreshRecommendationsResult {
    data object Queued : RefreshRecommendationsResult

    /** 429: a manual run already happened within the last hour (docs/api.md 3.6). */
    data object TooSoon : RefreshRecommendationsResult

    data class Failed(val error: DataError) : RefreshRecommendationsResult
}

@Singleton
class RecommendationRepository @Inject constructor(
    private val api: TrackingfobApi,
    private val menuRepository: MenuRepository,
    private val syncRepository: SyncRepository,
) {
    suspend fun list(later: Boolean): DataResult<Recommendations> =
        apiCall { api.recommendations(if (later) CandidateStatus.LATER else CandidateStatus.NEW) }
            .toDataResult()
            .map { response ->
                Recommendations(
                    items = response.items.map { it.toModel() },
                    lastRunAt = response.lastRunAt?.let { Rfc3339.parse(it) },
                )
            }

    suspend fun subscribe(id: String, folderId: String?): DataResult<Unit> {
        val result = apiCall { api.subscribeRecommendation(id, RecommendationSubscribeRequest(folderId)) }
            .toDataResult()
        if (result is DataResult.Success) {
            menuRepository.refresh()
            syncRepository.syncInBackground()
        }
        return result.map { }
    }

    suspend fun dismiss(id: String): DataResult<Unit> =
        apiCall { api.dismissRecommendation(id) }.toDataResult().also { menuRepository.refresh() }

    suspend fun later(id: String): DataResult<Unit> =
        apiCall { api.laterRecommendation(id) }.toDataResult().also { menuRepository.refresh() }

    suspend fun refresh(): RefreshRecommendationsResult =
        when (val result = apiCall { api.refreshRecommendations() }) {
            is ApiResult.Success -> RefreshRecommendationsResult.Queued
            is ApiResult.HttpError ->
                if (result.code == 429) {
                    RefreshRecommendationsResult.TooSoon
                } else {
                    RefreshRecommendationsResult.Failed(result.toDataError())
                }
            is ApiResult.NetworkError -> RefreshRecommendationsResult.Failed(DataError.Network)
        }

    suspend fun interests(): DataResult<List<InterestTerm>> =
        apiCall { api.interests() }.toDataResult().map { r -> r.items.map { it.toModel() } }

    suspend fun setInterestMode(term: String, mode: InterestMode): DataResult<InterestTerm> =
        apiCall { api.setInterestMode(term, InterestModeRequest(mode.wireValue)) }
            .toDataResult()
            .map { it.toModel() }

    private fun CandidateDto.toModel() = Candidate(
        id = id,
        feedUrl = feedUrl,
        siteUrl = siteUrl,
        title = title,
        description = description,
        score = score,
        sources = sources.mapNotNull { CandidateSource.fromWire(it) },
        linkedBy = linkedBy.map { it.title },
        matchedTerms = matchedTerms.take(MAX_TERMS),
        sampleEntries = sampleEntries.take(MAX_SAMPLES).map { SampleEntry(it.title, it.url) },
    )

    private fun InterestTermDto.toModel() = InterestTerm(term, weight, InterestMode.fromWire(mode))

    private companion object {
        /** design 4.7.6: up to 5 matched terms are shown as chips. */
        const val MAX_TERMS = 5

        /** design 5.3.2: latest 3 entry titles per card. */
        const val MAX_SAMPLES = 3
    }
}
