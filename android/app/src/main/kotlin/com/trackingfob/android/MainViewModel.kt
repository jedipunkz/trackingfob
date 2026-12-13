package com.trackingfob.android

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.trackingfob.core.data.repository.AuthRepository
import com.trackingfob.core.data.repository.SessionState
import com.trackingfob.core.data.repository.SyncRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.stateIn
import javax.inject.Inject

@HiltViewModel
class MainViewModel @Inject constructor(
    authRepository: AuthRepository,
    private val syncRepository: SyncRepository,
) : ViewModel() {

    /** null until the stored session has been read (avoids flashing the login screen). */
    val session: StateFlow<SessionState?> = authRepository.sessionState
        .stateIn(viewModelScope, SharingStarted.Eagerly, null)

    /** Called when the app comes to the foreground while logged in. */
    fun syncOnForeground() = syncRepository.syncInBackground()
}
