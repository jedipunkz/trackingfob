package com.trackingfob.feature.recommendations

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.model.DataResult
import com.trackingfob.core.data.model.InterestMode
import com.trackingfob.core.data.model.InterestTerm
import com.trackingfob.core.data.repository.RecommendationRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

data class InterestsUiState(
    val loading: Boolean = true,
    val terms: List<InterestTerm> = emptyList(),
    val loadError: DataError? = null,
    val actionError: DataError? = null,
)

/** Interest terms list: switch each term between pinned / auto / excluded (design 5.3.2). */
@HiltViewModel
class InterestsViewModel @Inject constructor(
    private val repository: RecommendationRepository,
) : ViewModel() {

    private val _state = MutableStateFlow(InterestsUiState())
    val state: StateFlow<InterestsUiState> = _state.asStateFlow()

    init {
        load()
    }

    fun load() {
        viewModelScope.launch {
            _state.update { it.copy(loading = true, loadError = null) }
            _state.update {
                when (val result = repository.interests()) {
                    is DataResult.Success -> it.copy(loading = false, terms = result.value)
                    is DataResult.Failure -> it.copy(loading = false, loadError = result.error)
                }
            }
        }
    }

    fun setMode(term: String, mode: InterestMode) {
        val previous = _state.value.terms
        // Optimistic: the server keeps the order (pinned, auto by weight, excluded) on the next load.
        _state.update { s -> s.copy(terms = s.terms.map { if (it.term == term) it.copy(mode = mode) else it }) }
        viewModelScope.launch {
            when (val result = repository.setInterestMode(term, mode)) {
                is DataResult.Success -> _state.update { s ->
                    s.copy(terms = s.terms.map { if (it.term == term) result.value else it })
                }
                is DataResult.Failure -> _state.update { it.copy(terms = previous, actionError = result.error) }
            }
        }
    }

    fun dismissError() = _state.update { it.copy(actionError = null) }
}
