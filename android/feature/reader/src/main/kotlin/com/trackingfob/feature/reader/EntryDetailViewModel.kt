package com.trackingfob.feature.reader

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.model.Entry
import com.trackingfob.core.data.repository.EntryRepository
import com.trackingfob.core.data.repository.failureOrNull
import dagger.assisted.Assisted
import dagger.assisted.AssistedFactory
import dagger.assisted.AssistedInject
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class EntryDetailUiState(
    val entry: Entry? = null,
    /** True until the cached row has been read once (distinguishes "loading" from "missing"). */
    val loadingEntry: Boolean = true,
    val loadingContent: Boolean = false,
    val contentError: DataError? = null,
)

@HiltViewModel(assistedFactory = EntryDetailViewModel.Factory::class)
class EntryDetailViewModel @AssistedInject constructor(
    @Assisted val entryId: Long,
    private val entryRepository: EntryRepository,
) : ViewModel() {

    @AssistedFactory
    interface Factory {
        fun create(entryId: Long): EntryDetailViewModel
    }

    private val content = MutableStateFlow(ContentState())

    val state: StateFlow<EntryDetailUiState> = combine(
        entryRepository.observeEntry(entryId),
        content,
    ) { entry, contentState ->
        EntryDetailUiState(
            entry = entry,
            loadingEntry = false,
            loadingContent = contentState.loading,
            contentError = contentState.error,
        )
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), EntryDetailUiState())

    init {
        viewModelScope.launch {
            // Opening an entry marks it read once; "mark unread" afterwards is respected.
            val entry = entryRepository.observeEntry(entryId).first()
            if (entry != null && !entry.isRead) entryRepository.setRead(entryId, true)
        }
        loadContent()
    }

    /** Refreshes content_html from the server; the cached copy stays visible offline. */
    fun loadContent() {
        viewModelScope.launch {
            content.update { it.copy(loading = true, error = null) }
            val result = entryRepository.loadContent(entryId)
            content.update { ContentState(loading = false, error = result.failureOrNull) }
        }
    }

    fun toggleRead() {
        val entry = state.value.entry ?: return
        viewModelScope.launch { entryRepository.setRead(entry.id, !entry.isRead) }
    }

    fun toggleStarred() {
        val entry = state.value.entry ?: return
        viewModelScope.launch { entryRepository.setStarred(entry.id, !entry.isStarred) }
    }

    private data class ContentState(val loading: Boolean = false, val error: DataError? = null)
}
