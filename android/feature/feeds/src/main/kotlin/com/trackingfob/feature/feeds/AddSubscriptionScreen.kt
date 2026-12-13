package com.trackingfob.feature.feeds

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Folder
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.trackingfob.core.ui.FolderPickerDialog
import com.trackingfob.core.ui.errorMessage

/**
 * Add subscription screen. [onNavigationClick] opens the drawer (or goes back when
 * [showBack] is true, e.g. when opened from a share intent).
 */
@Composable
fun AddSubscriptionScreen(
    viewModel: AddSubscriptionViewModel,
    showBack: Boolean,
    onNavigationClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val folders by viewModel.folders.collectAsStateWithLifecycle()
    var pickFolder by rememberSaveable { mutableStateOf(false) }

    Scaffold(
        modifier = modifier,
        topBar = {
            TopAppBar(
                title = { Text(stringResource(R.string.add_title)) },
                navigationIcon = {
                    IconButton(onClick = onNavigationClick) {
                        if (showBack) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.add_back))
                        } else {
                            Icon(Icons.Filled.Menu, stringResource(R.string.add_open_menu))
                        }
                    }
                },
            )
        },
    ) { padding ->
        Column(
            Modifier
                .fillMaxSize()
                .padding(padding)
                .verticalScroll(rememberScrollState())
                .padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            Text(stringResource(R.string.add_description), style = MaterialTheme.typography.bodyMedium)
            OutlinedTextField(
                value = state.url,
                onValueChange = viewModel::setUrl,
                label = { Text(stringResource(R.string.add_url_label)) },
                placeholder = { Text("https://example.com/") },
                singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Done),
                keyboardActions = KeyboardActions(onDone = { viewModel.submit() }),
                modifier = Modifier.fillMaxWidth(),
            )
            val folderName = folders.firstOrNull { it.first == state.folderId }?.second
                ?: stringResource(R.string.add_folder_unfiled)
            OutlinedButton(onClick = { pickFolder = true }, modifier = Modifier.fillMaxWidth()) {
                Icon(Icons.Filled.Folder, contentDescription = null)
                Spacer(Modifier.width(8.dp))
                Text(stringResource(R.string.add_folder_label, folderName))
            }
            Button(
                onClick = viewModel::submit,
                enabled = state.canSubmit,
                modifier = Modifier.fillMaxWidth(),
            ) {
                if (state.submitting) {
                    CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp)
                    Spacer(Modifier.width(8.dp))
                }
                Text(stringResource(R.string.add_submit))
            }
            state.message?.let { message ->
                val (text, isError) = when (message) {
                    is AddSubscriptionMessage.Added -> stringResource(R.string.add_done, message.title) to false
                    AddSubscriptionMessage.AlreadySubscribed -> stringResource(R.string.add_already) to true
                    is AddSubscriptionMessage.NotAFeed -> stringResource(R.string.add_not_a_feed) to true
                    is AddSubscriptionMessage.Failed -> errorMessage(message.error) to true
                }
                Text(
                    text,
                    color = if (isError) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.primary,
                    style = MaterialTheme.typography.bodyMedium,
                )
            }
        }
    }

    if (pickFolder) {
        FolderPickerDialog(
            title = stringResource(R.string.add_pick_folder),
            folders = folders,
            selected = state.folderId,
            onPick = {
                viewModel.setFolder(it)
                pickFolder = false
            },
            onDismiss = { pickFolder = false },
        )
    }

    if (state.feedChoices.isNotEmpty()) {
        AlertDialog(
            onDismissRequest = viewModel::dismissChoices,
            title = { Text(stringResource(R.string.add_choose_feed)) },
            text = {
                LazyColumn {
                    items(state.feedChoices) { url ->
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .clickable { viewModel.chooseFeed(url) }
                                .padding(vertical = 12.dp),
                        ) {
                            Text(url, style = MaterialTheme.typography.bodyMedium)
                        }
                    }
                }
            },
            confirmButton = {},
            dismissButton = {
                TextButton(onClick = viewModel::dismissChoices) { Text(stringResource(R.string.add_cancel)) }
            },
        )
    }
}
