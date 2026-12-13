package com.trackingfob.feature.settings

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.trackingfob.core.data.model.CreatedInvite
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.model.DataResult
import com.trackingfob.core.data.model.Invite
import com.trackingfob.core.data.repository.AdminRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

sealed interface InviteMessage {
    data object AlreadyUsed : InviteMessage
    data class Failed(val error: DataError) : InviteMessage
}

data class InvitesUiState(
    val loading: Boolean = true,
    val invites: List<Invite> = emptyList(),
    val loadError: DataError? = null,
    val busy: Boolean = false,
    /**
     * The just-created invite with its plaintext code. Kept only in memory and shown once
     * (docs/api.md 3.7: the code is only in the creation response).
     */
    val created: CreatedInvite? = null,
    val message: InviteMessage? = null,
)

/** Invite management for administrators (design 5.3, docs/api.md 3.7). */
@HiltViewModel
class InvitesViewModel @Inject constructor(
    private val repository: AdminRepository,
) : ViewModel() {

    private val _state = MutableStateFlow(InvitesUiState())
    val state: StateFlow<InvitesUiState> = _state.asStateFlow()

    init {
        load()
    }

    fun load() {
        viewModelScope.launch {
            _state.update { it.copy(loading = true, loadError = null) }
            _state.update {
                when (val result = repository.invites()) {
                    is DataResult.Success -> it.copy(loading = false, invites = result.value)
                    is DataResult.Failure -> it.copy(loading = false, loadError = result.error)
                }
            }
        }
    }

    fun create(email: String?) {
        viewModelScope.launch {
            _state.update { it.copy(busy = true) }
            when (val result = repository.createInvite(email)) {
                is DataResult.Success -> {
                    _state.update {
                        it.copy(busy = false, created = result.value, invites = listOf(result.value.invite) + it.invites)
                    }
                }
                is DataResult.Failure -> _state.update {
                    it.copy(busy = false, message = InviteMessage.Failed(result.error))
                }
            }
        }
    }

    fun delete(invite: Invite) {
        viewModelScope.launch {
            _state.update { it.copy(busy = true) }
            val result = repository.deleteInvite(invite.id)
            _state.update { current ->
                when (result) {
                    is DataResult.Success -> current.copy(
                        busy = false,
                        invites = current.invites.filterNot { it.id == invite.id },
                    )
                    is DataResult.Failure -> {
                        val error = result.error
                        current.copy(
                            busy = false,
                            message = if (error is DataError.Http && error.status == 409) {
                                InviteMessage.AlreadyUsed
                            } else {
                                InviteMessage.Failed(error)
                            },
                        )
                    }
                }
            }
            if (result is DataResult.Failure) load()
        }
    }

    /** Forgets the plaintext code once the dialog is closed. */
    fun dismissCreated() = _state.update { it.copy(created = null) }

    fun dismissMessage() = _state.update { it.copy(message = null) }
}
