package com.trackingfob.feature.settings

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Switch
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
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.trackingfob.core.data.repository.PasswordRules
import com.trackingfob.core.ui.ConfirmDialog
import com.trackingfob.core.ui.TextInputDialog
import com.trackingfob.core.ui.errorMessage

private enum class SettingsDialog { SYNC_INTERVAL, SERVER_URL, LOGOUT, EXTERNAL_SEARCH, MASTODON, PASSWORD }

/** Settings (design 5.3). [onMenuClick] is null when the menu is permanent. */
@Composable
fun SettingsScreen(
    viewModel: SettingsViewModel,
    onMenuClick: (() -> Unit)?,
    modifier: Modifier = Modifier,
) {
    val user by viewModel.user.collectAsStateWithLifecycle()
    val serverUrl by viewModel.serverUrl.collectAsStateWithLifecycle()
    val interval by viewModel.syncInterval.collectAsStateWithLifecycle()
    val state by viewModel.state.collectAsStateWithLifecycle()
    var dialog by rememberSaveable { mutableStateOf<SettingsDialog?>(null) }
    val snackbar = remember { SnackbarHostState() }

    val messageText = state.message?.let {
        when (it) {
            SettingsMessage.Saved -> stringResource(R.string.settings_saved)
            SettingsMessage.InvalidMastodonHost -> stringResource(R.string.settings_mastodon_invalid)
            SettingsMessage.PasswordChanged -> stringResource(R.string.settings_password_changed)
            SettingsMessage.PasswordRule -> stringResource(
                R.string.settings_password_rule,
                PasswordRules.MIN_LENGTH,
                PasswordRules.MAX_LENGTH,
            )
            SettingsMessage.WrongCurrentPassword -> stringResource(R.string.settings_password_wrong)
            is SettingsMessage.Failed -> errorMessage(it.error)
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
                title = { Text(stringResource(R.string.settings_title)) },
                navigationIcon = {
                    if (onMenuClick != null) {
                        IconButton(onClick = onMenuClick) {
                            Icon(Icons.Filled.Menu, stringResource(R.string.settings_open_menu))
                        }
                    }
                },
            )
        },
    ) { padding ->
        Column(
            Modifier.fillMaxSize().padding(padding).verticalScroll(rememberScrollState()),
        ) {
            SectionHeader(stringResource(R.string.settings_section_sync))
            ClickableItem(
                title = stringResource(R.string.settings_sync_interval),
                summary = intervalLabel(interval),
                onClick = { dialog = SettingsDialog.SYNC_INTERVAL },
            )

            HorizontalDivider()
            SectionHeader(stringResource(R.string.settings_section_recommendations))
            SwitchItem(
                title = stringResource(R.string.settings_discovery),
                summary = stringResource(R.string.settings_discovery_summary),
                checked = user?.discoveryEnabled == true,
                enabled = user != null && !state.busy,
                onCheckedChange = viewModel::setDiscoveryEnabled,
            )
            SwitchItem(
                title = stringResource(R.string.settings_external_search),
                summary = stringResource(R.string.settings_external_search_summary),
                checked = user?.externalSearchEnabled == true,
                enabled = user != null && !state.busy,
                onCheckedChange = { enable ->
                    // Enabling sends interest terms to third parties: confirm first (design 4.7.7).
                    if (enable) dialog = SettingsDialog.EXTERNAL_SEARCH else viewModel.setExternalSearchEnabled(false)
                },
            )
            ClickableItem(
                title = stringResource(R.string.settings_mastodon),
                summary = user?.mastodonInstance ?: stringResource(R.string.settings_mastodon_unset),
                enabled = user != null,
                onClick = { dialog = SettingsDialog.MASTODON },
            )

            HorizontalDivider()
            SectionHeader(stringResource(R.string.settings_section_account))
            ClickableItem(
                title = stringResource(R.string.settings_account),
                summary = user?.email.orEmpty(),
                onClick = null,
            )
            ClickableItem(
                title = stringResource(R.string.settings_server_url),
                summary = serverUrl.orEmpty(),
                onClick = { dialog = SettingsDialog.SERVER_URL },
            )
            ClickableItem(
                title = stringResource(R.string.settings_change_password),
                summary = null,
                onClick = { dialog = SettingsDialog.PASSWORD },
            )
            ClickableItem(
                title = stringResource(R.string.settings_logout),
                summary = null,
                onClick = { dialog = SettingsDialog.LOGOUT },
            )
        }
    }

    when (dialog) {
        null -> Unit
        SettingsDialog.SYNC_INTERVAL -> AlertDialog(
            onDismissRequest = { dialog = null },
            title = { Text(stringResource(R.string.settings_sync_interval)) },
            text = {
                Column {
                    viewModel.syncIntervalChoices.forEach { minutes ->
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clickable {
                                    viewModel.setSyncInterval(minutes)
                                    dialog = null
                                }
                                .padding(vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            RadioButton(selected = minutes == interval, onClick = null)
                            Text(intervalLabel(minutes), modifier = Modifier.padding(start = 12.dp))
                        }
                    }
                }
            },
            confirmButton = {},
            dismissButton = {
                TextButton(onClick = { dialog = null }) { Text(stringResource(R.string.settings_cancel)) }
            },
        )
        SettingsDialog.SERVER_URL -> ConfirmDialog(
            title = stringResource(R.string.settings_server_url),
            message = stringResource(R.string.settings_server_url_message),
            confirmLabel = stringResource(R.string.settings_logout),
            onConfirm = {
                dialog = null
                viewModel.logout()
            },
            onDismiss = { dialog = null },
        )
        SettingsDialog.LOGOUT -> ConfirmDialog(
            title = stringResource(R.string.settings_logout),
            message = stringResource(R.string.settings_logout_message),
            confirmLabel = stringResource(R.string.settings_logout),
            onConfirm = {
                dialog = null
                viewModel.logout()
            },
            onDismiss = { dialog = null },
        )
        SettingsDialog.EXTERNAL_SEARCH -> ConfirmDialog(
            title = stringResource(R.string.settings_external_search),
            message = stringResource(R.string.settings_external_search_privacy),
            confirmLabel = stringResource(R.string.settings_enable),
            onConfirm = {
                dialog = null
                viewModel.setExternalSearchEnabled(true)
            },
            onDismiss = { dialog = null },
        )
        SettingsDialog.MASTODON -> TextInputDialog(
            title = stringResource(R.string.settings_mastodon),
            label = stringResource(R.string.settings_mastodon_hint),
            initial = user?.mastodonInstance.orEmpty(),
            allowEmpty = true,
            onConfirm = {
                dialog = null
                viewModel.setMastodonInstance(it)
            },
            onDismiss = { dialog = null },
        )
        SettingsDialog.PASSWORD -> ChangePasswordDialog(
            onConfirm = { current, new ->
                dialog = null
                viewModel.changePassword(current, new)
            },
            onDismiss = { dialog = null },
        )
    }
}

@Composable
private fun intervalLabel(minutes: Int): String =
    if (minutes % 60 == 0) {
        stringResource(R.string.settings_interval_hours, minutes / 60)
    } else {
        stringResource(R.string.settings_interval_minutes, minutes)
    }

@Composable
private fun SectionHeader(text: String) {
    Text(
        text,
        style = MaterialTheme.typography.titleSmall,
        color = MaterialTheme.colorScheme.primary,
        modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 16.dp, bottom = 4.dp),
    )
}

@Composable
private fun ClickableItem(title: String, summary: String?, onClick: (() -> Unit)?, enabled: Boolean = true) {
    Column(
        Modifier
            .fillMaxWidth()
            .let { if (onClick != null && enabled) it.clickable(onClick = onClick) else it }
            .padding(horizontal = 16.dp, vertical = 12.dp),
    ) {
        Text(title, style = MaterialTheme.typography.bodyLarge)
        if (!summary.isNullOrEmpty()) {
            Text(summary, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

@Composable
private fun SwitchItem(
    title: String,
    summary: String,
    checked: Boolean,
    enabled: Boolean,
    onCheckedChange: (Boolean) -> Unit,
) {
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(enabled = enabled) { onCheckedChange(!checked) }
            .padding(horizontal = 16.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(16.dp),
    ) {
        Column(Modifier.weight(1f)) {
            Text(title, style = MaterialTheme.typography.bodyLarge)
            Text(summary, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Switch(checked = checked, onCheckedChange = onCheckedChange, enabled = enabled)
    }
}

@Composable
private fun ChangePasswordDialog(onConfirm: (String, String) -> Unit, onDismiss: () -> Unit) {
    var current by rememberSaveable { mutableStateOf("") }
    var new by rememberSaveable { mutableStateOf("") }
    var confirm by rememberSaveable { mutableStateOf("") }
    val mismatch = confirm.isNotEmpty() && confirm != new
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.settings_change_password)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                PasswordField(current, { current = it }, stringResource(R.string.settings_password_current))
                PasswordField(new, { new = it }, stringResource(R.string.settings_password_new))
                PasswordField(confirm, { confirm = it }, stringResource(R.string.settings_password_confirm))
                Text(
                    if (mismatch) {
                        stringResource(R.string.settings_password_mismatch)
                    } else {
                        stringResource(R.string.settings_password_note, PasswordRules.MIN_LENGTH, PasswordRules.MAX_LENGTH)
                    },
                    style = MaterialTheme.typography.bodySmall,
                    color = if (mismatch) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        },
        confirmButton = {
            TextButton(
                onClick = { onConfirm(current, new) },
                enabled = current.isNotEmpty() && new.isNotEmpty() && new == confirm,
            ) { Text(stringResource(R.string.settings_change)) }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.settings_cancel)) } },
    )
}

@Composable
private fun PasswordField(value: String, onValueChange: (String) -> Unit, label: String) {
    OutlinedTextField(
        value = value,
        onValueChange = onValueChange,
        label = { Text(label) },
        singleLine = true,
        visualTransformation = PasswordVisualTransformation(),
        keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
    )
}
