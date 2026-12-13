package com.trackingfob.feature.recommendations

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.trackingfob.core.data.model.Candidate
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.model.DataResult
import com.trackingfob.core.data.model.User
import com.trackingfob.core.data.repository.AuthRepository
import com.trackingfob.core.data.repository.MenuRepository
import com.trackingfob.core.data.repository.RecommendationRepository
import com.trackingfob.core.data.repository.RefreshRecommendationsResult
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.time.Instant
import javax.inject.Inject

enum class RecommendationTab { NEW, LATER }

sealed interface RecommendationMessage {
    data object RefreshQueued : RecommendationMessage
    data object RefreshTooSoon : RecommendationMessage
    data class Subscribed(val title: String) : RecommendationMessage
    data class Failed(val error: DataError) : RecommendationMessage
}

data class RecommendationsUiState(
    val tab: RecommendationTab = RecommendationTab.NEW,
    val loading: Boolean = true,
    val items: List<Candidate> = emptyList(),
    val lastRunAt: Instant? = null,
    val loadError: DataError? = null,
    /** Candidates with a request in flight (buttons disabled). */
    val busyIds: Set<String> = emptySet(),
    val enabling: Boolean = false,
    val message: RecommendationMessage? = null,
)

/** Recommendations screen (design 5.3.2, docs/api.md 3.6). */
@HiltViewModel
class RecommendationsViewModel @Inject constructor(
    private val repository: RecommendationRepository,
    private val authRepository: AuthRepository,
    menuRepository: MenuRepository,
) : ViewModel() {

    private val _state = MutableStateFlow(RecommendationsUiState())
    val state: StateFlow<RecommendationsUiState> = _state.asStateFlow()

    /** discovery_enabled / external_search_enabled come from the cached user (GET /me). */
    val user: StateFlow<User?> = authRepository.user
        .stateIn(viewModelScope, SharingStarted.Eagerly, null)

    val folders: StateFlow<List<Pair<String, String>>> = menuRepository.menu
        .map { menu -> menu?.folders.orEmpty().map { it.id to it.name } }
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    init {
        viewModelScope.launch { authRepository.refreshUser() }
        load()
    }

    fun selectTab(tab: RecommendationTab) {
        if (tab == _state.value.tab) return
        _state.update { it.copy(tab = tab, items = emptyList()) }
        load()
    }

    fun load() {
        val tab = _state.value.tab
        viewModelScope.launch {
            _state.update { it.copy(loading = true, loadError = null) }
            val result = repository.list(later = tab == RecommendationTab.LATER)
            _state.update { current ->
                if (current.tab != tab) return@update current
                when (result) {
                    is DataResult.Success -> current.copy(
                        loading = false,
                        items = result.value.items,
                        lastRunAt = result.value.lastRunAt,
                    )
                    is DataResult.Failure -> current.copy(loading = false, loadError = result.error)
                }
            }
        }
    }

    fun enableDiscovery() {
        viewModelScope.launch {
            _state.update { it.copy(enabling = true) }
            val result = authRepository.updateSettings(discoveryEnabled = true)
            _state.update {
                it.copy(enabling = false, message = (result as? DataResult.Failure)?.let { f -> RecommendationMessage.Failed(f.error) })
            }
            if (result is DataResult.Success) load()
        }
    }

    fun refresh() {
        viewModelScope.launch {
            val message = when (val result = repository.refresh()) {
                RefreshRecommendationsResult.Queued -> RecommendationMessage.RefreshQueued
                RefreshRecommendationsResult.TooSoon -> RecommendationMessage.RefreshTooSoon
                is RefreshRecommendationsResult.Failed -> RecommendationMessage.Failed(result.error)
            }
            _state.update { it.copy(message = message) }
        }
    }

    fun subscribe(candidate: Candidate, folderId: String?) = act(candidate) {
        repository.subscribe(candidate.id, folderId).also { result ->
            if (result is DataResult.Success) {
                _state.update { it.copy(message = RecommendationMessage.Subscribed(candidate.title)) }
            }
        }
    }

    fun later(candidate: Candidate) = act(candidate) { repository.later(candidate.id) }

    fun dismiss(candidate: Candidate) = act(candidate) { repository.dismiss(candidate.id) }

    fun dismissMessage() = _state.update { it.copy(message = null) }

    /** Runs an action on one candidate and removes it from the list when it succeeds. */
    private fun act(candidate: Candidate, block: suspend () -> DataResult<Unit>) {
        if (candidate.id in _state.value.busyIds) return
        viewModelScope.launch {
            _state.update { it.copy(busyIds = it.busyIds + candidate.id) }
            val result = block()
            _state.update { current ->
                val base = current.copy(busyIds = current.busyIds - candidate.id)
                when (result) {
                    is DataResult.Success -> base.copy(items = base.items.filterNot { it.id == candidate.id })
                    is DataResult.Failure -> base.copy(message = RecommendationMessage.Failed(result.error))
                }
            }
        }
    }
}
