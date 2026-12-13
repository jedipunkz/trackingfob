package com.trackingfob.feature.feeds

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowLeft
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.AllInbox
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.CreateNewFolder
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.DragHandle
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.ErrorOutline
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.GroupAdd
import androidx.compose.material.icons.filled.Inbox
import androidx.compose.material.icons.filled.Lightbulb
import androidx.compose.material.icons.filled.RssFeed
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.Star
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationDrawerItem
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.trackingfob.core.data.model.Menu
import com.trackingfob.core.data.model.MenuFolder
import com.trackingfob.core.data.model.MenuSubscription
import com.trackingfob.core.data.repository.SettingsRepository
import com.trackingfob.core.ui.ConfirmDialog
import com.trackingfob.core.ui.FolderPickerDialog
import com.trackingfob.core.ui.ReorderableColumn
import com.trackingfob.core.ui.TextInputDialog
import com.trackingfob.core.ui.errorMessage

/** Width of the collapsed permanent drawer (icons + counts only, design 5.3). */
val CollapsedMenuWidth = 72.dp
val ExpandedMenuWidth = 300.dp

/**
 * Left menu content (design 5.3.1). Used inside a ModalDrawerSheet when folded and inside a
 * PermanentDrawerSheet when unfolded. [onToggleCollapsed] is null in the modal drawer, which
 * has no collapsed form.
 */
@Composable
fun AppMenu(
    state: MenuUiState,
    selection: MenuSelection?,
    onSelect: (MenuSelection) -> Unit,
    viewModel: MenuViewModel,
    onToggleCollapsed: (() -> Unit)?,
    modifier: Modifier = Modifier,
) {
    if (state.collapsed && onToggleCollapsed != null) {
        CollapsedMenu(state, selection, onSelect, onToggleCollapsed, modifier)
    } else {
        FullMenu(state, selection, onSelect, viewModel, onToggleCollapsed, modifier)
    }
}

@Composable
private fun FullMenu(
    state: MenuUiState,
    selection: MenuSelection?,
    onSelect: (MenuSelection) -> Unit,
    viewModel: MenuViewModel,
    onToggleCollapsed: (() -> Unit)?,
    modifier: Modifier,
) {
    val menu = state.menu
    var dialog by remember { mutableStateOf<MenuDialog?>(null) }

    Column(modifier.fillMaxHeight().verticalScroll(rememberScrollState()).padding(horizontal = 12.dp)) {
        Row(
            Modifier.fillMaxWidth().padding(vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                stringResource(R.string.menu_title),
                style = MaterialTheme.typography.titleLarge,
                modifier = Modifier.weight(1f).padding(start = 12.dp),
            )
            if (onToggleCollapsed != null) {
                IconButton(onClick = onToggleCollapsed) {
                    Icon(Icons.AutoMirrored.Filled.KeyboardArrowLeft, stringResource(R.string.menu_collapse))
                }
            }
        }

        state.error?.let { error ->
            Text(
                errorMessage(error),
                color = MaterialTheme.colorScheme.error,
                style = MaterialTheme.typography.bodySmall,
                modifier = Modifier.padding(12.dp),
            )
        }

        MenuItem(
            label = stringResource(R.string.menu_all),
            icon = Icons.Filled.AllInbox,
            count = menu?.allUnread,
            selected = selection == MenuSelection.All,
            onClick = { onSelect(MenuSelection.All) },
        )
        MenuItem(
            label = stringResource(R.string.menu_starred),
            icon = Icons.Filled.Star,
            count = menu?.starredCount,
            selected = selection == MenuSelection.Starred,
            onClick = { onSelect(MenuSelection.Starred) },
        )
        MenuItem(
            label = stringResource(R.string.menu_recommendations),
            icon = Icons.Filled.Lightbulb,
            count = menu?.recommendationsNew,
            badge = true,
            selected = selection == MenuSelection.Recommendations,
            onClick = { onSelect(MenuSelection.Recommendations) },
        )

        if (menu != null) {
            if (state.editing) {
                EditableFolders(menu, viewModel, onDialog = { dialog = it })
            } else {
                menu.folders.forEach { folder ->
                    FolderSection(
                        folder = folder,
                        expanded = folder.id in state.expanded,
                        selection = selection,
                        onToggle = { viewModel.toggleExpanded(folder.id) },
                        onSelect = onSelect,
                        onLongPressSubscription = { dialog = MenuDialog.SubscriptionActions(it, folder.id) },
                    )
                }
            }
            UnfiledSection(
                menu = menu,
                expanded = SettingsRepository.UNFILED_KEY in state.expanded || state.editing,
                editing = state.editing,
                selection = selection,
                viewModel = viewModel,
                onSelect = onSelect,
                onLongPressSubscription = { dialog = MenuDialog.SubscriptionActions(it, null) },
            )
        }

        HorizontalDivider(Modifier.padding(vertical = 8.dp))

        if (state.editing) {
            MenuItem(
                label = stringResource(R.string.menu_create_folder),
                icon = Icons.Filled.CreateNewFolder,
                selected = false,
                onClick = { dialog = MenuDialog.CreateFolder },
            )
            MenuItem(
                label = stringResource(R.string.menu_edit_done),
                icon = Icons.Filled.Check,
                selected = false,
                onClick = { viewModel.setEditing(false) },
            )
        } else {
            MenuItem(
                label = stringResource(R.string.menu_add_subscription),
                icon = Icons.Filled.Add,
                selected = selection == MenuSelection.AddSubscription,
                onClick = { onSelect(MenuSelection.AddSubscription) },
            )
            MenuItem(
                label = stringResource(R.string.menu_settings),
                icon = Icons.Filled.Settings,
                selected = selection == MenuSelection.Settings,
                onClick = { onSelect(MenuSelection.Settings) },
            )
            if (state.isAdmin) {
                MenuItem(
                    label = stringResource(R.string.menu_invites),
                    icon = Icons.Filled.GroupAdd,
                    selected = selection == MenuSelection.Invites,
                    onClick = { onSelect(MenuSelection.Invites) },
                )
            }
            TextButton(
                onClick = { viewModel.setEditing(true) },
                modifier = Modifier.padding(start = 4.dp, bottom = 16.dp),
            ) {
                Icon(Icons.Filled.Edit, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(8.dp))
                Text(stringResource(R.string.menu_edit))
            }
        }
    }

    MenuDialogs(dialog, menu, viewModel, onDismiss = { dialog = null }, onShow = { dialog = it })
}

@Composable
private fun MenuItem(
    label: String,
    icon: ImageVector,
    selected: Boolean,
    onClick: () -> Unit,
    count: Int? = null,
    badge: Boolean = false,
    modifier: Modifier = Modifier,
) {
    NavigationDrawerItem(
        label = { Text(label, maxLines = 1, overflow = TextOverflow.Ellipsis) },
        icon = { Icon(icon, contentDescription = null) },
        selected = selected,
        onClick = onClick,
        badge = {
            if (count != null && count > 0) {
                if (badge) Badge { Text(count.toString()) } else Text(count.toString())
            }
        },
        modifier = modifier,
    )
}

/** Plain row instead of NavigationDrawerItem so that long-press is not swallowed by its click. */
@OptIn(ExperimentalFoundationApi::class)
@Composable
private fun SubscriptionRow(
    subscription: MenuSubscription,
    selected: Boolean,
    onClick: () -> Unit,
    onLongPress: () -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    Row(
        Modifier
            .fillMaxWidth()
            .padding(start = 24.dp)
            .height(48.dp)
            .clip(CircleShape)
            .background(if (selected) colors.secondaryContainer else Color.Transparent)
            .combinedClickable(onClick = onClick, onLongClick = onLongPress)
            .padding(horizontal = 16.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (subscription.hasError) {
            Icon(
                Icons.Filled.ErrorOutline,
                contentDescription = stringResource(R.string.menu_feed_error),
                tint = colors.error,
                modifier = Modifier.size(20.dp),
            )
        } else {
            Icon(Icons.Filled.RssFeed, contentDescription = null, modifier = Modifier.size(20.dp))
        }
        Text(
            subscription.title,
            modifier = Modifier.weight(1f).padding(horizontal = 12.dp),
            style = MaterialTheme.typography.labelLarge,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
        )
        if (subscription.unreadCount > 0) {
            Text(subscription.unreadCount.toString(), style = MaterialTheme.typography.labelMedium)
        }
    }
}

@Composable
private fun FolderSection(
    folder: MenuFolder,
    expanded: Boolean,
    selection: MenuSelection?,
    onToggle: () -> Unit,
    onSelect: (MenuSelection) -> Unit,
    onLongPressSubscription: (MenuSubscription) -> Unit,
) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        MenuItem(
            label = folder.name,
            icon = Icons.Filled.Folder,
            count = folder.unreadCount,
            selected = selection is MenuSelection.Folder && selection.folderId == folder.id,
            onClick = { onSelect(MenuSelection.Folder(folder.id, folder.name)) },
            modifier = Modifier.weight(1f),
        )
        IconButton(onClick = onToggle) {
            Icon(
                if (expanded) Icons.Filled.ExpandLess else Icons.Filled.ExpandMore,
                contentDescription = stringResource(if (expanded) R.string.menu_fold else R.string.menu_unfold),
            )
        }
    }
    if (expanded) {
        folder.subscriptions.forEach { sub ->
            SubscriptionRow(
                subscription = sub,
                selected = selection is MenuSelection.Feed && selection.subscriptionId == sub.id,
                onClick = { onSelect(MenuSelection.Feed(sub.id, sub.feedId, sub.title)) },
                onLongPress = { onLongPressSubscription(sub) },
            )
        }
    }
}

@Composable
private fun UnfiledSection(
    menu: Menu,
    expanded: Boolean,
    editing: Boolean,
    selection: MenuSelection?,
    viewModel: MenuViewModel,
    onSelect: (MenuSelection) -> Unit,
    onLongPressSubscription: (MenuSubscription) -> Unit,
) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        MenuItem(
            label = stringResource(R.string.menu_unfiled),
            icon = Icons.Filled.Inbox,
            count = menu.unfiled.unreadCount,
            selected = selection == MenuSelection.Unfiled,
            onClick = { if (!editing) onSelect(MenuSelection.Unfiled) },
            modifier = Modifier.weight(1f),
        )
        if (!editing) {
            IconButton(onClick = { viewModel.toggleExpanded(SettingsRepository.UNFILED_KEY) }) {
                Icon(
                    if (expanded) Icons.Filled.ExpandLess else Icons.Filled.ExpandMore,
                    contentDescription = stringResource(if (expanded) R.string.menu_fold else R.string.menu_unfold),
                )
            }
        }
    }
    if (!expanded) return
    if (editing) {
        EditableSubscriptions(folderId = null, subscriptions = menu.unfiled.subscriptions, viewModel = viewModel)
    } else {
        menu.unfiled.subscriptions.forEach { sub ->
            SubscriptionRow(
                subscription = sub,
                selected = selection is MenuSelection.Feed && selection.subscriptionId == sub.id,
                onClick = { onSelect(MenuSelection.Feed(sub.id, sub.feedId, sub.title)) },
                onLongPress = { onLongPressSubscription(sub) },
            )
        }
    }
}

/** Edit mode: drag folders, rename / delete them, drag subscriptions inside a folder. */
@Composable
private fun EditableFolders(menu: Menu, viewModel: MenuViewModel, onDialog: (MenuDialog) -> Unit) {
    var order by remember(menu.folders) { mutableStateOf(menu.folders) }
    ReorderableColumn(
        items = order,
        key = { it.id },
        onMove = { from, to -> order = order.toMutableList().apply { add(to, removeAt(from)) } },
        onDragEnd = {
            if (order.map { it.id } != menu.folders.map { it.id }) viewModel.reorderFolders(order.map { it.id })
        },
    ) { folder, handle, dragging ->
        Column {
            Row(
                Modifier.fillMaxWidth().padding(vertical = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Icon(
                    Icons.Filled.DragHandle,
                    contentDescription = stringResource(R.string.menu_drag),
                    modifier = handle.padding(12.dp),
                    tint = if (dragging) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Icon(Icons.Filled.Folder, contentDescription = null)
                Text(
                    folder.name,
                    modifier = Modifier.weight(1f).padding(horizontal = 12.dp),
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                IconButton(onClick = { onDialog(MenuDialog.RenameFolder(folder)) }) {
                    Icon(Icons.Filled.Edit, contentDescription = stringResource(R.string.menu_rename))
                }
                IconButton(onClick = { onDialog(MenuDialog.DeleteFolder(folder)) }) {
                    Icon(Icons.Filled.Delete, contentDescription = stringResource(R.string.menu_delete_folder))
                }
            }
            EditableSubscriptions(folderId = folder.id, subscriptions = folder.subscriptions, viewModel = viewModel)
        }
    }
}

@Composable
private fun EditableSubscriptions(folderId: String?, subscriptions: List<MenuSubscription>, viewModel: MenuViewModel) {
    var order by remember(subscriptions) { mutableStateOf(subscriptions) }
    ReorderableColumn(
        items = order,
        key = { it.id },
        onMove = { from, to -> order = order.toMutableList().apply { add(to, removeAt(from)) } },
        onDragEnd = {
            if (order.map { it.id } != subscriptions.map { it.id }) {
                viewModel.reorderSubscriptions(folderId, order.map { it.id })
            }
        },
        modifier = Modifier.padding(start = 32.dp),
    ) { sub, handle, dragging ->
        Row(Modifier.fillMaxWidth().height(44.dp), verticalAlignment = Alignment.CenterVertically) {
            Icon(
                Icons.Filled.DragHandle,
                contentDescription = stringResource(R.string.menu_drag),
                modifier = handle.padding(10.dp),
                tint = if (dragging) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(sub.title, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}

/** Icons and counts only (72dp). Folders show their initial under the icon. */
@Composable
private fun CollapsedMenu(
    state: MenuUiState,
    selection: MenuSelection?,
    onSelect: (MenuSelection) -> Unit,
    onExpand: () -> Unit,
    modifier: Modifier,
) {
    val menu = state.menu
    Column(
        modifier.width(CollapsedMenuWidth).fillMaxHeight().verticalScroll(rememberScrollState()),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        IconButton(onClick = onExpand, modifier = Modifier.padding(top = 8.dp)) {
            Icon(Icons.AutoMirrored.Filled.KeyboardArrowRight, stringResource(R.string.menu_expand))
        }
        RailItem(Icons.Filled.AllInbox, stringResource(R.string.menu_all), menu?.allUnread, selection == MenuSelection.All) {
            onSelect(MenuSelection.All)
        }
        RailItem(Icons.Filled.Star, stringResource(R.string.menu_starred), menu?.starredCount, selection == MenuSelection.Starred) {
            onSelect(MenuSelection.Starred)
        }
        RailItem(
            Icons.Filled.Lightbulb,
            stringResource(R.string.menu_recommendations),
            menu?.recommendationsNew,
            selection == MenuSelection.Recommendations,
        ) { onSelect(MenuSelection.Recommendations) }
        menu?.folders?.forEach { folder ->
            RailItem(
                Icons.Filled.Folder,
                folder.name,
                folder.unreadCount,
                selection is MenuSelection.Folder && selection.folderId == folder.id,
                caption = folder.name.take(2),
            ) { onSelect(MenuSelection.Folder(folder.id, folder.name)) }
        }
        if (menu != null) {
            RailItem(
                Icons.Filled.Inbox,
                stringResource(R.string.menu_unfiled),
                menu.unfiled.unreadCount,
                selection == MenuSelection.Unfiled,
            ) { onSelect(MenuSelection.Unfiled) }
        }
        HorizontalDivider(Modifier.width(48.dp).padding(vertical = 4.dp))
        RailItem(Icons.Filled.Add, stringResource(R.string.menu_add_subscription), null, selection == MenuSelection.AddSubscription) {
            onSelect(MenuSelection.AddSubscription)
        }
        RailItem(Icons.Filled.Settings, stringResource(R.string.menu_settings), null, selection == MenuSelection.Settings) {
            onSelect(MenuSelection.Settings)
        }
        if (state.isAdmin) {
            RailItem(Icons.Filled.GroupAdd, stringResource(R.string.menu_invites), null, selection == MenuSelection.Invites) {
                onSelect(MenuSelection.Invites)
            }
        }
    }
}

@Composable
private fun RailItem(
    icon: ImageVector,
    label: String,
    count: Int?,
    selected: Boolean,
    caption: String? = null,
    onClick: () -> Unit,
) {
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        IconButton(onClick = onClick) {
            BadgedBox(badge = { if (count != null && count > 0) Badge { Text(formatCount(count)) } }) {
                Icon(
                    icon,
                    contentDescription = label,
                    tint = if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        if (caption != null) {
            Box(Modifier.padding(bottom = 2.dp)) {
                Text(caption, style = MaterialTheme.typography.labelSmall, maxLines = 1)
            }
        }
    }
}

private fun formatCount(count: Int): String = if (count > 999) "999+" else count.toString()

/** Dialogs opened from the menu. */
private sealed interface MenuDialog {
    data object CreateFolder : MenuDialog
    data class RenameFolder(val folder: MenuFolder) : MenuDialog
    data class DeleteFolder(val folder: MenuFolder) : MenuDialog
    data class SubscriptionActions(val subscription: MenuSubscription, val folderId: String?) : MenuDialog
    data class MoveSubscription(val subscription: MenuSubscription, val folderId: String?) : MenuDialog
    data class RenameSubscription(val subscription: MenuSubscription) : MenuDialog
    data class Unsubscribe(val subscription: MenuSubscription) : MenuDialog
}

@Composable
private fun MenuDialogs(
    dialog: MenuDialog?,
    menu: Menu?,
    viewModel: MenuViewModel,
    onDismiss: () -> Unit,
    onShow: (MenuDialog) -> Unit,
) {
    when (dialog) {
        null -> Unit
        MenuDialog.CreateFolder -> TextInputDialog(
            title = stringResource(R.string.menu_create_folder),
            label = stringResource(R.string.menu_folder_name),
            initial = "",
            onConfirm = { viewModel.createFolder(it); onDismiss() },
            onDismiss = onDismiss,
        )
        is MenuDialog.RenameFolder -> TextInputDialog(
            title = stringResource(R.string.menu_rename_folder),
            label = stringResource(R.string.menu_folder_name),
            initial = dialog.folder.name,
            onConfirm = { viewModel.renameFolder(dialog.folder.id, it); onDismiss() },
            onDismiss = onDismiss,
        )
        is MenuDialog.DeleteFolder -> ConfirmDialog(
            title = stringResource(R.string.menu_delete_folder),
            message = stringResource(R.string.menu_delete_folder_message, dialog.folder.name),
            confirmLabel = stringResource(R.string.menu_delete),
            onConfirm = { viewModel.deleteFolder(dialog.folder.id); onDismiss() },
            onDismiss = onDismiss,
        )
        is MenuDialog.SubscriptionActions -> SubscriptionActionsMenu(dialog, onDismiss, onShow)
        is MenuDialog.MoveSubscription -> FolderPickerDialog(
            title = stringResource(R.string.menu_move_to_folder),
            folders = menu?.folders.orEmpty().map { it.id to it.name },
            selected = dialog.folderId,
            onPick = { viewModel.moveSubscription(dialog.subscription.id, it); onDismiss() },
            onDismiss = onDismiss,
        )
        is MenuDialog.RenameSubscription -> TextInputDialog(
            title = stringResource(R.string.menu_rename_subscription),
            label = stringResource(R.string.menu_subscription_title_hint),
            initial = dialog.subscription.title,
            allowEmpty = true,
            onConfirm = { viewModel.renameSubscription(dialog.subscription.id, it); onDismiss() },
            onDismiss = onDismiss,
        )
        is MenuDialog.Unsubscribe -> ConfirmDialog(
            title = stringResource(R.string.menu_unsubscribe),
            message = stringResource(R.string.menu_unsubscribe_message, dialog.subscription.title),
            confirmLabel = stringResource(R.string.menu_unsubscribe),
            onConfirm = { viewModel.unsubscribe(dialog.subscription.id); onDismiss() },
            onDismiss = onDismiss,
        )
    }
}

/** Long-press actions of a subscription: move to folder / rename / unsubscribe (design 5.3.1). */
@Composable
private fun SubscriptionActionsMenu(
    dialog: MenuDialog.SubscriptionActions,
    onDismiss: () -> Unit,
    onShow: (MenuDialog) -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(dialog.subscription.title, maxLines = 2, overflow = TextOverflow.Ellipsis) },
        text = {
            Column {
                ActionRow(stringResource(R.string.menu_move_to_folder)) {
                    onShow(MenuDialog.MoveSubscription(dialog.subscription, dialog.folderId))
                }
                ActionRow(stringResource(R.string.menu_rename)) {
                    onShow(MenuDialog.RenameSubscription(dialog.subscription))
                }
                ActionRow(stringResource(R.string.menu_unsubscribe)) {
                    onShow(MenuDialog.Unsubscribe(dialog.subscription))
                }
            }
        },
        confirmButton = {},
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.menu_close)) } },
    )
}

@Composable
private fun ActionRow(label: String, onClick: () -> Unit) {
    Text(
        label,
        style = MaterialTheme.typography.bodyLarge,
        modifier = Modifier.fillMaxWidth().clickable(onClick = onClick).padding(vertical = 14.dp),
    )
}
