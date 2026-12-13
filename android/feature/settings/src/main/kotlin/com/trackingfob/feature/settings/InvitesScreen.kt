package com.trackingfob.feature.settings

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.trackingfob.core.data.model.CreatedInvite
import com.trackingfob.core.data.model.Invite
import com.trackingfob.core.data.model.InviteStatus
import com.trackingfob.core.ui.ConfirmDialog
import com.trackingfob.core.ui.LoadingBox
import com.trackingfob.core.ui.LocalPlatformActions
import com.trackingfob.core.ui.MessageBox
import com.trackingfob.core.ui.TextInputDialog
import com.trackingfob.core.ui.errorMessage
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

private val dateFormatter = DateTimeFormatter.ofPattern("yyyy/MM/dd HH:mm")

private fun Instant.format(): String = dateFormatter.format(atZone(ZoneId.systemDefault()))

/** Invite management (administrators only). [onMenuClick] is null when the menu is permanent. */
@Composable
fun InvitesScreen(
    viewModel: InvitesViewModel,
    onMenuClick: (() -> Unit)?,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val snackbar = remember { SnackbarHostState() }
    var creating by rememberSaveable { mutableStateOf(false) }
    var deleting by remember { mutableStateOf<Invite?>(null) }

    val messageText = state.message?.let {
        when (it) {
            InviteMessage.AlreadyUsed -> stringResource(R.string.invites_already_used)
            is InviteMessage.Failed -> errorMessage(it.error)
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
                title = { Text(stringResource(R.string.invites_title)) },
                navigationIcon = {
                    if (onMenuClick != null) {
                        IconButton(onClick = onMenuClick) {
                            Icon(Icons.Filled.Menu, stringResource(R.string.settings_open_menu))
                        }
                    }
                },
            )
        },
        floatingActionButton = {
            ExtendedFloatingActionButton(
                onClick = { if (!state.busy) creating = true },
                icon = { Icon(Icons.Filled.Add, contentDescription = null) },
                text = { Text(stringResource(R.string.invites_create)) },
            )
        },
    ) { padding ->
        val contentModifier = Modifier.fillMaxSize().padding(padding)
        val loadError = state.loadError
        when {
            state.loading && state.invites.isEmpty() -> LoadingBox(contentModifier)
            loadError != null && state.invites.isEmpty() -> MessageBox(
                message = errorMessage(loadError),
                modifier = contentModifier,
                action = { TextButton(onClick = viewModel::load) { Text(stringResource(R.string.settings_retry)) } },
            )
            state.invites.isEmpty() -> MessageBox(stringResource(R.string.invites_empty), contentModifier)
            else -> LazyColumn(contentModifier) {
                items(state.invites, key = { it.id }) { invite ->
                    InviteRow(invite, onDelete = { deleting = invite })
                    HorizontalDivider()
                }
            }
        }
    }

    if (creating) {
        TextInputDialog(
            title = stringResource(R.string.invites_create),
            label = stringResource(R.string.invites_email_hint),
            initial = "",
            allowEmpty = true,
            onConfirm = {
                creating = false
                viewModel.create(it.ifBlank { null })
            },
            onDismiss = { creating = false },
        )
    }
    deleting?.let { invite ->
        ConfirmDialog(
            title = stringResource(R.string.invites_delete),
            message = stringResource(R.string.invites_delete_message),
            confirmLabel = stringResource(R.string.invites_delete),
            onConfirm = {
                deleting = null
                viewModel.delete(invite)
            },
            onDismiss = { deleting = null },
        )
    }
    state.created?.let { created -> CreatedInviteDialog(created, onDismiss = viewModel::dismissCreated) }
}

@Composable
private fun InviteRow(invite: Invite, onDelete: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().padding(start = 16.dp, top = 8.dp, bottom = 8.dp, end = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(
                invite.email ?: stringResource(R.string.invites_no_email),
                style = MaterialTheme.typography.bodyLarge,
            )
            Text(
                when (invite.status) {
                    InviteStatus.ACTIVE -> stringResource(R.string.invites_status_active, invite.expiresAt.format())
                    InviteStatus.USED -> stringResource(
                        R.string.invites_status_used,
                        invite.usedAt?.format().orEmpty(),
                        invite.usedByEmail.orEmpty(),
                    )
                    InviteStatus.EXPIRED -> stringResource(R.string.invites_status_expired, invite.expiresAt.format())
                    InviteStatus.UNKNOWN -> stringResource(R.string.invites_status_unknown)
                },
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                stringResource(R.string.invites_created_at, invite.createdAt.format()),
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        // Only unused invites can be revoked (docs/api.md 3.7).
        if (invite.status != InviteStatus.USED) {
            IconButton(onClick = onDelete) {
                Icon(Icons.Filled.Delete, stringResource(R.string.invites_delete))
            }
        }
    }
}

/** Shows the plaintext code once, with a copy button (clipboard flagged as sensitive). */
@Composable
private fun CreatedInviteDialog(created: CreatedInvite, onDismiss: () -> Unit) {
    val platform = LocalPlatformActions.current
    val label = stringResource(R.string.invites_code_label)
    AlertDialog(
        onDismissRequest = {},
        title = { Text(stringResource(R.string.invites_created_title)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(stringResource(R.string.invites_created_message), style = MaterialTheme.typography.bodyMedium)
                SelectionContainer {
                    Text(
                        created.code,
                        style = MaterialTheme.typography.titleMedium,
                        fontFamily = FontFamily.Monospace,
                    )
                }
            }
        },
        confirmButton = {
            TextButton(onClick = { platform.copySensitive(label, created.code) }) {
                Text(stringResource(R.string.invites_copy))
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text(stringResource(R.string.invites_close)) }
        },
    )
}
