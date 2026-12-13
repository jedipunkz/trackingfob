package com.trackingfob.feature.reader

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.filled.Drafts
import androidx.compose.material.icons.filled.Markunread
import androidx.compose.material.icons.filled.Star
import androidx.compose.material.icons.filled.StarBorder
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.trackingfob.core.ui.LoadingBox
import com.trackingfob.core.ui.LocalPlatformActions
import com.trackingfob.core.ui.MessageBox
import com.trackingfob.core.ui.errorMessage

/**
 * Entry detail (design 5.3). [onBack] is null in the two-pane layout, where the list stays
 * visible next to it.
 */
@Composable
fun EntryDetailScreen(
    viewModel: EntryDetailViewModel,
    onBack: (() -> Unit)?,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val platform = LocalPlatformActions.current
    val entry = state.entry

    Scaffold(
        modifier = modifier,
        topBar = {
            TopAppBar(
                title = {
                    Text(entry?.feedTitle.orEmpty(), maxLines = 1, overflow = TextOverflow.Ellipsis)
                },
                navigationIcon = {
                    if (onBack != null) {
                        IconButton(onClick = onBack) {
                            Icon(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.reader_back))
                        }
                    }
                },
                actions = {
                    if (entry != null) {
                        IconButton(onClick = viewModel::toggleStarred) {
                            if (entry.isStarred) {
                                Icon(Icons.Filled.Star, stringResource(R.string.reader_unstar))
                            } else {
                                Icon(Icons.Filled.StarBorder, stringResource(R.string.reader_star))
                            }
                        }
                        IconButton(onClick = viewModel::toggleRead) {
                            if (entry.isRead) {
                                Icon(Icons.Filled.Markunread, stringResource(R.string.reader_mark_unread))
                            } else {
                                Icon(Icons.Filled.Drafts, stringResource(R.string.reader_mark_read))
                            }
                        }
                        IconButton(onClick = { platform.openUrl(entry.url) }) {
                            Icon(Icons.AutoMirrored.Filled.OpenInNew, stringResource(R.string.reader_open_original))
                        }
                    }
                },
            )
        },
    ) { padding ->
        val contentModifier = Modifier.fillMaxSize().padding(padding)
        when {
            entry == null && state.loadingEntry -> LoadingBox(contentModifier)
            entry == null -> MessageBox(stringResource(R.string.reader_entry_missing), contentModifier)
            else -> Column(contentModifier.verticalScroll(rememberScrollState())) {
                if (state.loadingContent) LinearProgressIndicator(Modifier.fillMaxWidth())
                Column(Modifier.padding(16.dp)) {
                    Text(entry.title.ifBlank { entry.url }, style = MaterialTheme.typography.headlineSmall)
                    Text(
                        listOfNotNull(entry.author, formatDateTime(entry.publishedAt)).joinToString(" · "),
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(top = 4.dp),
                    )
                }
                val html = entry.contentHtml
                if (html != null) {
                    EntryWebView(
                        html = html,
                        baseUrl = entry.url,
                        onOpenLink = platform::openUrl,
                        modifier = Modifier.fillMaxWidth(),
                    )
                } else if (!state.loadingContent) {
                    entry.summary?.takeIf { it.isNotBlank() }?.let {
                        Text(it, style = MaterialTheme.typography.bodyLarge, modifier = Modifier.padding(16.dp))
                    }
                }
                state.contentError?.let { error ->
                    Column(Modifier.padding(16.dp)) {
                        Text(
                            errorMessage(error),
                            color = MaterialTheme.colorScheme.error,
                            style = MaterialTheme.typography.bodySmall,
                        )
                        TextButton(onClick = viewModel::loadContent) { Text(stringResource(R.string.reader_retry)) }
                    }
                }
                TextButton(
                    onClick = { platform.openUrl(entry.url) },
                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 16.dp),
                ) {
                    Text(stringResource(R.string.reader_open_original))
                }
            }
        }
    }
}
