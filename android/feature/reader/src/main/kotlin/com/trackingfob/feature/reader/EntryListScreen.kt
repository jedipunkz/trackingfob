package com.trackingfob.feature.reader

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.DoneAll
import androidx.compose.material.icons.filled.Drafts
import androidx.compose.material.icons.filled.Markunread
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.filled.StarBorder
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SwipeToDismissBox
import androidx.compose.material3.SwipeToDismissBoxValue
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.material3.rememberSwipeToDismissBoxState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.paging.LoadState
import androidx.paging.compose.LazyPagingItems
import androidx.paging.compose.collectAsLazyPagingItems
import androidx.paging.compose.itemKey
import com.trackingfob.core.data.android.DataException
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.model.Entry
import com.trackingfob.core.data.model.EntryFilter
import com.trackingfob.core.ui.ConfirmDialog
import com.trackingfob.core.ui.MessageBox
import com.trackingfob.core.ui.errorMessage
import kotlinx.coroutines.launch

/**
 * Entry list (design 5.3): unread / starred / all tabs, swipe right = read toggle,
 * swipe left = star toggle, mark all read. [onMenuClick] is null when the menu is permanent.
 */
@Composable
fun EntryListScreen(
    viewModel: EntryListViewModel,
    title: String,
    selectedEntryId: Long?,
    onEntryClick: (Entry) -> Unit,
    onMenuClick: (() -> Unit)?,
    modifier: Modifier = Modifier,
) {
    val items = viewModel.entries.collectAsLazyPagingItems()
    val filter by viewModel.filter.collectAsStateWithLifecycle()
    val pending by viewModel.pendingChanges.collectAsStateWithLifecycle()
    val message by viewModel.message.collectAsStateWithLifecycle()
    val listState = rememberLazyListState()
    val snackbar = remember { SnackbarHostState() }
    val scope = rememberCoroutineScope()
    var confirmMarkAll by rememberSaveable { mutableStateOf(false) }

    val messageText = message?.let {
        when (it) {
            is EntryListMessage.MarkedAllRead -> stringResource(R.string.reader_marked_all_read, it.count)
            is EntryListMessage.Failed -> errorMessage(it.error)
        }
    }
    LaunchedEffect(messageText) {
        if (messageText != null) {
            snackbar.showSnackbar(messageText)
            viewModel.dismissMessage()
        }
    }

    Scaffold(
        modifier = modifier,
        snackbarHost = { SnackbarHost(snackbar) },
        topBar = {
            TopAppBar(
                title = { Text(title, maxLines = 1, overflow = TextOverflow.Ellipsis) },
                navigationIcon = {
                    if (onMenuClick != null) {
                        IconButton(onClick = onMenuClick) {
                            Icon(Icons.Filled.Menu, stringResource(R.string.reader_open_menu))
                        }
                    }
                },
                actions = {
                    IconButton(onClick = { confirmMarkAll = true }) {
                        Icon(Icons.Filled.DoneAll, stringResource(R.string.reader_mark_all_read))
                    }
                },
            )
        },
    ) { padding ->
        Column(Modifier.fillMaxSize().padding(padding)) {
            PrimaryTabRow(selectedTabIndex = filter.ordinal) {
                EntryFilter.entries.forEach { f ->
                    Tab(
                        selected = f == filter,
                        onClick = {
                            if (f == filter) {
                                scope.launch { listState.animateScrollToItem(0) }
                            } else {
                                viewModel.setFilter(f)
                            }
                        },
                        text = { Text(stringResource(f.labelRes())) },
                    )
                }
            }
            if (pending > 0) {
                Text(
                    stringResource(R.string.reader_pending_changes, pending),
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSecondaryContainer,
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(MaterialTheme.colorScheme.secondaryContainer)
                        .padding(horizontal = 16.dp, vertical = 6.dp),
                )
            }
            val refreshing = items.loadState.refresh is LoadState.Loading
            PullToRefreshBox(
                isRefreshing = refreshing && items.itemCount > 0,
                onRefresh = {
                    viewModel.syncNow()
                    viewModel.restartSession()
                },
                modifier = Modifier.fillMaxSize(),
            ) {
                EntryListContent(
                    items = items,
                    listState = listState,
                    filter = filter,
                    selectedEntryId = selectedEntryId,
                    onEntryClick = onEntryClick,
                    onToggleRead = viewModel::toggleRead,
                    onToggleStarred = viewModel::toggleStarred,
                )
            }
        }
    }

    if (confirmMarkAll) {
        ConfirmDialog(
            title = stringResource(R.string.reader_mark_all_read),
            message = stringResource(R.string.reader_mark_all_read_message, title),
            confirmLabel = stringResource(R.string.reader_mark_all_read_confirm),
            onConfirm = {
                confirmMarkAll = false
                viewModel.markAllRead()
            },
            onDismiss = { confirmMarkAll = false },
        )
    }
}

@Composable
private fun EntryListContent(
    items: LazyPagingItems<Entry>,
    listState: LazyListState,
    filter: EntryFilter,
    selectedEntryId: Long?,
    onEntryClick: (Entry) -> Unit,
    onToggleRead: (Entry) -> Unit,
    onToggleStarred: (Entry) -> Unit,
) {
    val refresh = items.loadState.refresh
    val append = items.loadState.append
    // RemoteMediator errors: the cached rows are still shown, with a notice on top.
    val mediatorError = (items.loadState.mediator?.refresh as? LoadState.Error)?.error
    when {
        items.itemCount == 0 && refresh is LoadState.Loading -> {
            Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
            return
        }
        items.itemCount == 0 && mediatorError != null -> {
            MessageBox(
                message = errorMessage(mediatorError.toDataError()),
                action = { TextButton(onClick = items::retry) { Text(stringResource(R.string.reader_retry)) } },
            )
            return
        }
        items.itemCount == 0 && refresh is LoadState.NotLoading -> {
            MessageBox(message = stringResource(filter.emptyRes()))
            return
        }
    }

    LazyColumn(state = listState, modifier = Modifier.fillMaxSize()) {
        if (mediatorError != null) {
            item(key = "error") {
                Text(
                    errorMessage(mediatorError.toDataError()),
                    color = MaterialTheme.colorScheme.error,
                    style = MaterialTheme.typography.bodySmall,
                    modifier = Modifier.fillMaxWidth().padding(16.dp),
                )
            }
        }
        items(count = items.itemCount, key = items.itemKey { it.id }) { index ->
            val entry = items[index] ?: return@items
            SwipeableEntryRow(
                entry = entry,
                selected = entry.id == selectedEntryId,
                onClick = { onEntryClick(entry) },
                onToggleRead = { onToggleRead(entry) },
                onToggleStarred = { onToggleStarred(entry) },
            )
            HorizontalDivider()
        }
        when (append) {
            is LoadState.Loading -> item(key = "append") {
                Box(Modifier.fillMaxWidth().padding(16.dp), contentAlignment = Alignment.Center) {
                    CircularProgressIndicator(Modifier.size(24.dp))
                }
            }
            is LoadState.Error -> item(key = "append-error") {
                Row(
                    Modifier.fillMaxWidth().padding(8.dp),
                    horizontalArrangement = Arrangement.Center,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Text(errorMessage(append.error.toDataError()), style = MaterialTheme.typography.bodySmall)
                    TextButton(onClick = items::retry) { Text(stringResource(R.string.reader_retry)) }
                }
            }
            is LoadState.NotLoading -> Unit
        }
    }
}

@Composable
private fun SwipeableEntryRow(
    entry: Entry,
    selected: Boolean,
    onClick: () -> Unit,
    onToggleRead: () -> Unit,
    onToggleStarred: () -> Unit,
) {
    val state = rememberSwipeToDismissBoxState()
    val scope = rememberCoroutineScope()
    SwipeToDismissBox(
        state = state,
        backgroundContent = { SwipeBackground(state.dismissDirection, entry) },
        onDismiss = { direction ->
            when (direction) {
                SwipeToDismissBoxValue.StartToEnd -> onToggleRead()
                SwipeToDismissBoxValue.EndToStart -> onToggleStarred()
                SwipeToDismissBoxValue.Settled -> Unit
            }
            // The row stays in place (only its flag changes), so spring back.
            scope.launch { state.reset() }
        },
    ) {
        EntryRow(entry, selected, onClick)
    }
}

@Composable
private fun SwipeBackground(direction: SwipeToDismissBoxValue, entry: Entry) {
    val colors = MaterialTheme.colorScheme
    val (icon, label, alignment) = when (direction) {
        SwipeToDismissBoxValue.EndToStart -> Triple(
            if (entry.isStarred) Icons.Filled.StarBorder else Icons.Filled.Star,
            stringResource(if (entry.isStarred) R.string.reader_unstar else R.string.reader_star),
            Alignment.CenterEnd,
        )
        else -> Triple(
            if (entry.isRead) Icons.Filled.Markunread else Icons.Filled.Drafts,
            stringResource(if (entry.isRead) R.string.reader_mark_unread else R.string.reader_mark_read),
            Alignment.CenterStart,
        )
    }
    Box(
        Modifier.fillMaxSize().background(colors.secondaryContainer).padding(horizontal = 24.dp),
        contentAlignment = alignment,
    ) {
        if (direction != SwipeToDismissBoxValue.Settled) {
            Icon(icon, contentDescription = label, tint = colors.onSecondaryContainer)
        }
    }
}

@Composable
private fun EntryRow(entry: Entry, selected: Boolean, onClick: () -> Unit) {
    val colors = MaterialTheme.colorScheme
    Row(
        Modifier
            .fillMaxWidth()
            .background(if (selected) colors.secondaryContainer else colors.surface)
            .clickable(onClick = onClick)
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalAlignment = Alignment.Top,
    ) {
        Column(Modifier.weight(1f).alpha(if (entry.isRead) 0.6f else 1f)) {
            Text(
                "${entry.feedTitle} · ${formatDateTime(entry.publishedAt)}",
                style = MaterialTheme.typography.labelSmall,
                color = colors.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                entry.title.ifBlank { entry.url },
                style = MaterialTheme.typography.titleSmall,
                fontWeight = if (entry.isRead) FontWeight.Normal else FontWeight.Bold,
                maxLines = 2,
                overflow = TextOverflow.Ellipsis,
            )
            entry.summary?.takeIf { it.isNotBlank() }?.let {
                Text(
                    it,
                    style = MaterialTheme.typography.bodySmall,
                    color = colors.onSurfaceVariant,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
        if (entry.isStarred) {
            Icon(
                Icons.Filled.Star,
                contentDescription = stringResource(R.string.reader_starred),
                tint = colors.primary,
                modifier = Modifier.padding(start = 8.dp).size(18.dp),
            )
        }
    }
}

private fun Throwable.toDataError(): DataError = (this as? DataException)?.error ?: DataError.Network

private fun EntryFilter.labelRes(): Int = when (this) {
    EntryFilter.UNREAD -> R.string.reader_filter_unread
    EntryFilter.STARRED -> R.string.reader_filter_starred
    EntryFilter.ALL -> R.string.reader_filter_all
}

private fun EntryFilter.emptyRes(): Int = when (this) {
    EntryFilter.UNREAD -> R.string.reader_empty_unread
    EntryFilter.STARRED -> R.string.reader_empty_starred
    EntryFilter.ALL -> R.string.reader_empty_all
}
