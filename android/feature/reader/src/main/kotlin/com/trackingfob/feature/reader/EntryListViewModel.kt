package com.trackingfob.feature.reader

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import androidx.paging.PagingData
import androidx.paging.cachedIn
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.model.DataResult
import com.trackingfob.core.data.model.Entry
import com.trackingfob.core.data.model.EntryFilter
import com.trackingfob.core.data.model.EntrySource
import com.trackingfob.core.data.repository.EntryRepository
import com.trackingfob.core.data.repository.SyncRepository
import dagger.assisted.Assisted
import dagger.assisted.AssistedFactory
import dagger.assisted.AssistedInject
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

sealed interface EntryListMessage {
    data class MarkedAllRead(val count: Int) : EntryListMessage
    data class Failed(val error: DataError) : EntryListMessage
}

/** Filter plus the moment it was chosen; see [EntryRepository.pager] for why the time matters. */
private data class ListQuery(val filter: EntryFilter, val sessionStart: Long)

@OptIn(ExperimentalCoroutinesApi::class)
@HiltViewModel(assistedFactory = EntryListViewModel.Factory::class)
class EntryListViewModel @AssistedInject constructor(
    @Assisted val source: EntrySource,
    @Assisted initialFilter: EntryFilter,
    private val entryRepository: EntryRepository,
    private val syncRepository: SyncRepository,
) : ViewModel() {

    @AssistedFactory
    interface Factory {
        fun create(source: EntrySource, initialFilter: EntryFilter): EntryListViewModel
    }

    private val query = MutableStateFlow(ListQuery(initialFilter, System.currentTimeMillis()))

    val filter: StateFlow<EntryFilter> = query
        .map { it.filter }
        .stateIn(viewModelScope, SharingStarted.Eagerly, initialFilter)

    /** Cached in the ViewModel so the list survives fold / unfold and pane changes (design 5.3). */
    val entries: Flow<PagingData<Entry>> = query
        .flatMapLatest { entryRepository.pager(source, it.filter, it.sessionStart) }
        .cachedIn(viewModelScope)

    val pendingChanges: StateFlow<Int> = entryRepository.pendingChanges
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), 0)

    private val _message = MutableStateFlow<EntryListMessage?>(null)
    val message: StateFlow<EntryListMessage?> = _message.asStateFlow()

    fun setFilter(filter: EntryFilter) {
        if (filter != query.value.filter) query.value = ListQuery(filter, System.currentTimeMillis())
    }

    /** Pull to refresh: send queued states and pull changes; Paging refreshes the list itself. */
    fun syncNow() = syncRepository.syncInBackground()

    /** Restarts the list so entries read during this session disappear from "unread". */
    fun restartSession() = query.update { it.copy(sessionStart = System.currentTimeMillis()) }

    fun toggleRead(entry: Entry) {
        viewModelScope.launch { entryRepository.setRead(entry.id, !entry.isRead) }
    }

    fun toggleStarred(entry: Entry) {
        viewModelScope.launch { entryRepository.setStarred(entry.id, !entry.isStarred) }
    }

    fun markAllRead() {
        viewModelScope.launch {
            _message.value = when (val result = entryRepository.markAllRead(source, System.currentTimeMillis())) {
                is DataResult.Success -> EntryListMessage.MarkedAllRead(result.value)
                is DataResult.Failure -> EntryListMessage.Failed(result.error)
            }
        }
    }

    fun dismissMessage() {
        _message.value = null
    }
}
