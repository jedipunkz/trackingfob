package com.trackingfob.feature.feeds

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.repository.AddSubscriptionResult
import com.trackingfob.core.data.repository.MenuRepository
import dagger.assisted.Assisted
import dagger.assisted.AssistedFactory
import dagger.assisted.AssistedInject
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

sealed interface AddSubscriptionMessage {
    data class Added(val title: String) : AddSubscriptionMessage
    data object AlreadySubscribed : AddSubscriptionMessage
    data class NotAFeed(val serverMessage: String?) : AddSubscriptionMessage
    data class Failed(val error: DataError) : AddSubscriptionMessage
}

data class AddSubscriptionUiState(
    val url: String = "",
    val folderId: String? = null,
    val submitting: Boolean = false,
    /** Non-empty when the server answered 409 with several feed URLs (docs/api.md 3.2). */
    val feedChoices: List<String> = emptyList(),
    val message: AddSubscriptionMessage? = null,
) {
    val canSubmit: Boolean get() = url.isNotBlank() && !submitting
}

/**
 * Add a subscription by site or feed URL (design 5.3.1). [initialUrl] comes from a share intent.
 */
@HiltViewModel(assistedFactory = AddSubscriptionViewModel.Factory::class)
class AddSubscriptionViewModel @AssistedInject constructor(
    @Assisted initialUrl: String?,
    private val menuRepository: MenuRepository,
) : ViewModel() {

    @AssistedFactory
    interface Factory {
        fun create(initialUrl: String?): AddSubscriptionViewModel
    }

    private val _state = MutableStateFlow(AddSubscriptionUiState(url = initialUrl.orEmpty()))
    val state: StateFlow<AddSubscriptionUiState> = _state.asStateFlow()

    /** Folder choices (id to name) from the cached menu. */
    val folders: StateFlow<List<Pair<String, String>>> = menuRepository.menu
        .map { menu -> menu?.folders.orEmpty().map { it.id to it.name } }
        .stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), emptyList())

    fun setUrl(url: String) = _state.update { it.copy(url = url, message = null, feedChoices = emptyList()) }

    fun setFolder(folderId: String?) = _state.update { it.copy(folderId = folderId) }

    fun dismissChoices() = _state.update { it.copy(feedChoices = emptyList()) }

    fun dismissMessage() = _state.update { it.copy(message = null) }

    fun submit() = send(_state.value.url)

    /** Re-sends the request with the feed URL the user picked from a 409 list. */
    fun chooseFeed(feedUrl: String) {
        _state.update { it.copy(url = feedUrl, feedChoices = emptyList()) }
        send(feedUrl)
    }

    private fun send(url: String) {
        if (url.isBlank() || _state.value.submitting) return
        viewModelScope.launch {
            _state.update { it.copy(submitting = true, message = null) }
            val result = menuRepository.addSubscription(url, _state.value.folderId)
            _state.update { current ->
                when (result) {
                    is AddSubscriptionResult.Added -> current.copy(
                        submitting = false,
                        url = "",
                        message = AddSubscriptionMessage.Added(result.title),
                    )
                    is AddSubscriptionResult.MultipleFeeds -> current.copy(
                        submitting = false,
                        feedChoices = result.feedUrls,
                    )
                    AddSubscriptionResult.AlreadySubscribed -> current.copy(
                        submitting = false,
                        message = AddSubscriptionMessage.AlreadySubscribed,
                    )
                    is AddSubscriptionResult.NotAFeed -> current.copy(
                        submitting = false,
                        message = AddSubscriptionMessage.NotAFeed(result.message),
                    )
                    is AddSubscriptionResult.Failed -> current.copy(
                        submitting = false,
                        message = AddSubscriptionMessage.Failed(result.error),
                    )
                }
            }
        }
    }
}
