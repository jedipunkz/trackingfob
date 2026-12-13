package com.trackingfob.feature.feeds

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.model.DataResult
import com.trackingfob.core.data.model.Menu
import com.trackingfob.core.data.repository.AuthRepository
import com.trackingfob.core.data.repository.MenuRepository
import com.trackingfob.core.data.repository.SettingsRepository
import dagger.hilt.android.lifecycle.HiltViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import javax.inject.Inject

/** What the left menu points at; used for highlighting and navigation (design 5.3.1). */
sealed interface MenuSelection {
    data object All : MenuSelection
    data object Starred : MenuSelection
    data object Recommendations : MenuSelection
    data class Folder(val folderId: String, val name: String) : MenuSelection
    data object Unfiled : MenuSelection
    data class Feed(val subscriptionId: String, val feedId: String, val title: String) : MenuSelection
    data object AddSubscription : MenuSelection
    data object Settings : MenuSelection
    data object Invites : MenuSelection
}

data class MenuUiState(
    val menu: Menu? = null,
    val expanded: Set<String> = emptySet(),
    val isAdmin: Boolean = false,
    val collapsed: Boolean = false,
    val editing: Boolean = false,
    val busy: Boolean = false,
    val error: DataError? = null,
)

@HiltViewModel
class MenuViewModel @Inject constructor(
    private val menuRepository: MenuRepository,
    private val settingsRepository: SettingsRepository,
    authRepository: AuthRepository,
) : ViewModel() {

    private val local = MutableStateFlow(LocalState())

    val state: StateFlow<MenuUiState> = combine(
        menuRepository.menu,
        menuRepository.expandedFolders,
        authRepository.user,
        settingsRepository.menuCollapsed,
        local,
    ) { menu, expanded, user, collapsed, localState ->
        MenuUiState(
            menu = menu,
            expanded = expanded,
            isAdmin = user?.isAdmin == true,
            collapsed = collapsed,
            editing = localState.editing,
            busy = localState.busy,
            error = localState.error,
        )
    }.stateIn(viewModelScope, SharingStarted.WhileSubscribed(5_000), MenuUiState())

    init {
        refresh()
    }

    /** Silent: offline the cached menu is shown without an error (design 5.3.1). */
    fun refresh() {
        viewModelScope.launch { menuRepository.refresh() }
    }

    fun toggleExpanded(key: String) {
        viewModelScope.launch { menuRepository.toggleExpanded(key) }
    }

    fun setCollapsed(collapsed: Boolean) {
        viewModelScope.launch { settingsRepository.setMenuCollapsed(collapsed) }
    }

    fun setEditing(editing: Boolean) = local.update { it.copy(editing = editing, error = null) }

    fun dismissError() = local.update { it.copy(error = null) }

    fun createFolder(name: String) = launchOp { menuRepository.createFolder(name) }

    fun renameFolder(id: String, name: String) = launchOp { menuRepository.renameFolder(id, name) }

    fun deleteFolder(id: String) = launchOp { menuRepository.deleteFolder(id) }

    fun reorderFolders(ids: List<String>) = launchOp { menuRepository.reorderFolders(ids) }

    fun reorderSubscriptions(folderId: String?, ids: List<String>) =
        launchOp { menuRepository.reorderSubscriptions(folderId, ids) }

    fun moveSubscription(subscriptionId: String, folderId: String?) =
        launchOp { menuRepository.moveSubscription(subscriptionId, folderId) }

    fun renameSubscription(subscriptionId: String, title: String) =
        launchOp { menuRepository.renameSubscription(subscriptionId, title.ifBlank { null }) }

    fun unsubscribe(subscriptionId: String) = launchOp { menuRepository.unsubscribe(subscriptionId) }

    private fun launchOp(block: suspend () -> DataResult<Unit>) {
        viewModelScope.launch {
            local.update { it.copy(busy = true, error = null) }
            val result = block()
            local.update { it.copy(busy = false, error = (result as? DataResult.Failure)?.error) }
        }
    }

    private data class LocalState(
        val editing: Boolean = false,
        val busy: Boolean = false,
        val error: DataError? = null,
    )
}
