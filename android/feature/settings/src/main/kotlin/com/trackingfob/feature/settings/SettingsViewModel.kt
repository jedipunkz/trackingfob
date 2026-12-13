package com.trackingfob.feature.settings

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.model.DataResult
import com.trackingfob.core.data.model.User
import com.trackingfob.core.data.repository.AuthRepository
import com.trackingfob.core.data.repository.PasswordRules
import com.trackingfob.core.data.repository.SettingsRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

sealed interface SettingsMessage {
    data object Saved : SettingsMessage
    data object InvalidMastodonHost : SettingsMessage
    data object PasswordChanged : SettingsMessage
    data object PasswordRule : SettingsMessage
    data object WrongCurrentPassword : SettingsMessage
    data class Failed(val error: DataError) : SettingsMessage
}

data class SettingsUiState(
    val busy: Boolean = false,
    val message: SettingsMessage? = null,
)

/** Settings screen (design 5.3, 4.7.7). */
@HiltViewModel
class SettingsViewModel @Inject constructor(
    private val authRepository: AuthRepository,
    private val settingsRepository: SettingsRepository,
) : ViewModel() {

    val user: StateFlow<User?> = authRepository.user
        .stateIn(viewModelScope, SharingStarted.Eagerly, null)

    val serverUrl: StateFlow<String?> = authRepository.serverUrl
        .stateIn(viewModelScope, SharingStarted.Eagerly, null)

    val syncInterval: StateFlow<Int> = settingsRepository.syncIntervalMinutes
        .stateIn(viewModelScope, SharingStarted.Eagerly, DEFAULT_INTERVAL)

    val syncIntervalChoices: List<Int> = settingsRepository.syncIntervalChoices

    private val _state = MutableStateFlow(SettingsUiState())
    val state: StateFlow<SettingsUiState> = _state.asStateFlow()

    init {
        viewModelScope.launch { authRepository.refreshUser() }
    }

    fun setSyncInterval(minutes: Int) {
        viewModelScope.launch { settingsRepository.setSyncIntervalMinutes(minutes) }
    }

    fun setDiscoveryEnabled(enabled: Boolean) = update { authRepository.updateSettings(discoveryEnabled = enabled) }

    /** Called after the user accepted the privacy notice (design 4.7.7) when enabling. */
    fun setExternalSearchEnabled(enabled: Boolean) =
        update { authRepository.updateSettings(externalSearchEnabled = enabled) }

    /** Host name only (e.g. mstdn.jp); blank clears it (PATCH with ""). */
    fun setMastodonInstance(input: String) {
        val host = MastodonHost.normalize(input)
        if (host == null) {
            _state.update { it.copy(message = SettingsMessage.InvalidMastodonHost) }
            return
        }
        update { authRepository.updateSettings(mastodonInstance = host) }
    }

    fun changePassword(current: String, new: String) {
        if (!PasswordRules.isValid(new)) {
            _state.update { it.copy(message = SettingsMessage.PasswordRule) }
            return
        }
        viewModelScope.launch {
            _state.update { it.copy(busy = true) }
            val message = when (val result = authRepository.changePassword(current, new)) {
                // The session ends here (all refresh tokens revoked); the app shows the login screen.
                is DataResult.Success -> SettingsMessage.PasswordChanged
                is DataResult.Failure -> {
                    val error = result.error
                    // docs/api.md 3.1: a wrong current password is 422. The new password
                    // was already checked by PasswordRules, so 422 means the current one.
                    if (error is DataError.Http && error.status == 422) {
                        SettingsMessage.WrongCurrentPassword
                    } else {
                        SettingsMessage.Failed(error)
                    }
                }
            }
            _state.update { it.copy(busy = false, message = message) }
        }
    }

    /** Logs out; also used before changing the server URL (the login screen asks for it). */
    fun logout() {
        viewModelScope.launch { authRepository.logout() }
    }

    fun dismissMessage() = _state.update { it.copy(message = null) }

    private fun update(block: suspend () -> DataResult<User>) {
        viewModelScope.launch {
            _state.update { it.copy(busy = true) }
            val result = block()
            _state.update {
                it.copy(
                    busy = false,
                    message = when (result) {
                        is DataResult.Success -> SettingsMessage.Saved
                        is DataResult.Failure -> SettingsMessage.Failed(result.error)
                    },
                )
            }
        }
    }

    private companion object {
        const val DEFAULT_INTERVAL = 30
    }
}

/** Validation of the Mastodon server setting (design 4.7.7: host name only). */
object MastodonHost {
    private val hostPattern =
        Regex("^(?=.{1,253}$)([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)(\\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)+$")

    /** Returns the host, "" to clear, or null when the input is not a host name. */
    fun normalize(input: String): String? {
        val trimmed = input.trim().lowercase()
            .removePrefix("https://")
            .removePrefix("http://")
            .trimEnd('/')
        if (trimmed.isEmpty()) return ""
        return trimmed.takeIf { hostPattern.matches(it) }
    }
}
