package com.trackingfob.feature.auth

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.model.DataResult
import com.trackingfob.core.data.repository.AuthRepository
import com.trackingfob.core.data.repository.PasswordRules
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

enum class AuthMode { LOGIN, REGISTER }

/** Why the last attempt failed, resolved to a message by the screen. */
sealed interface AuthFailure {
    data object BadCredentials : AuthFailure
    data object InvalidInvite : AuthFailure
    data object PasswordRule : AuthFailure
    data class Other(val error: DataError) : AuthFailure
}

data class AuthUiState(
    val mode: AuthMode = AuthMode.LOGIN,
    val serverUrl: String = "",
    val email: String = "",
    val password: String = "",
    val inviteCode: String = "",
    val loading: Boolean = false,
    val failure: AuthFailure? = null,
) {
    val canSubmit: Boolean
        get() = !loading && serverUrl.isNotBlank() && email.isNotBlank() && password.isNotEmpty() &&
            (mode == AuthMode.LOGIN || inviteCode.isNotBlank())
}

@HiltViewModel
class AuthViewModel @Inject constructor(
    private val auth: AuthRepository,
) : ViewModel() {

    private val _state = MutableStateFlow(AuthUiState())
    val state: StateFlow<AuthUiState> = _state.asStateFlow()

    init {
        viewModelScope.launch {
            val saved = auth.serverUrl.first()
            if (saved != null) _state.update { if (it.serverUrl.isEmpty()) it.copy(serverUrl = saved) else it }
        }
    }

    fun setMode(mode: AuthMode) = _state.update { it.copy(mode = mode, failure = null) }
    fun setServerUrl(value: String) = _state.update { it.copy(serverUrl = value, failure = null) }
    fun setEmail(value: String) = _state.update { it.copy(email = value, failure = null) }
    fun setPassword(value: String) = _state.update { it.copy(password = value, failure = null) }
    fun setInviteCode(value: String) = _state.update { it.copy(inviteCode = value, failure = null) }

    fun submit() {
        val s = _state.value
        if (!s.canSubmit) return
        if (s.mode == AuthMode.REGISTER && !PasswordRules.isValid(s.password)) {
            _state.update { it.copy(failure = AuthFailure.PasswordRule) }
            return
        }
        _state.update { it.copy(loading = true, failure = null) }
        viewModelScope.launch {
            val result = when (s.mode) {
                AuthMode.LOGIN -> auth.login(s.serverUrl, s.email, s.password)
                AuthMode.REGISTER -> auth.register(s.serverUrl, s.email, s.password, s.inviteCode)
            }
            // On success the session state flips and the app leaves this screen.
            val failure = (result as? DataResult.Failure)?.let { mapFailure(s.mode, it.error) }
            _state.update {
                it.copy(loading = false, failure = failure, password = if (failure == null) "" else it.password)
            }
        }
    }

    private fun mapFailure(mode: AuthMode, error: DataError): AuthFailure = when {
        // 401 on login: wrong e-mail or password (same answer for both, design 4.2).
        error is DataError.Unauthorized && mode == AuthMode.LOGIN -> AuthFailure.BadCredentials
        // Register (docs/api.md 3.1): 422 for an invalid / expired / e-mail-bound invite code,
        // 409 for a used code or an already registered e-mail. Password rules are checked before sending.
        error is DataError.Http && mode == AuthMode.REGISTER && (error.status == 409 || error.status == 422) ->
            AuthFailure.InvalidInvite
        else -> AuthFailure.Other(error)
    }
}
