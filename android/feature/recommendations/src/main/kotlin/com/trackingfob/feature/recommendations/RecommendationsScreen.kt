package com.trackingfob.feature.recommendations

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Menu
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Tag
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SuggestionChip
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.trackingfob.core.data.model.Candidate
import com.trackingfob.core.data.model.CandidateSource
import com.trackingfob.core.ui.FolderPickerDialog
import com.trackingfob.core.ui.LocalPlatformActions
import com.trackingfob.core.ui.MessageBox
import com.trackingfob.core.ui.errorMessage
import java.time.ZoneId
import java.time.format.DateTimeFormatter

private val lastRunFormatter = DateTimeFormatter.ofPattern("yyyy/MM/dd HH:mm")

/**
 * Recommendations (design 5.3.2). [onMenuClick] is null when the menu is permanent.
 */
@Composable
fun RecommendationsScreen(
    viewModel: RecommendationsViewModel,
    onMenuClick: (() -> Unit)?,
    onOpenInterests: () -> Unit,
    onOpenSettings: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val user by viewModel.user.collectAsStateWithLifecycle()
    val folders by viewModel.folders.collectAsStateWithLifecycle()
    val snackbar = remember { SnackbarHostState() }
    var subscribeTarget by remember { mutableStateOf<Candidate?>(null) }

    val messageText = state.message?.let {
        when (it) {
            RecommendationMessage.RefreshQueued -> stringResource(R.string.rec_refresh_queued)
            RecommendationMessage.RefreshTooSoon -> stringResource(R.string.rec_refresh_too_soon)
            is RecommendationMessage.Subscribed -> stringResource(R.string.rec_subscribed, it.title)
            is RecommendationMessage.Failed -> errorMessage(it.error)
        }
    }
    LaunchedEffect(messageText) {
        if (messageText != null) {
            snackbar.showSnackbar(messageText)
            viewModel.dismissMessage()
        }
    }

    val discoveryEnabled = user?.discoveryEnabled != false

    Scaffold(
        modifier = modifier,
        snackbarHost = { SnackbarHost(snackbar) },
        topBar = {
            TopAppBar(
                title = { Text(stringResource(R.string.rec_title)) },
                navigationIcon = {
                    if (onMenuClick != null) {
                        IconButton(onClick = onMenuClick) {
                            Icon(Icons.Filled.Menu, stringResource(R.string.rec_open_menu))
                        }
                    }
                },
                actions = {
                    if (discoveryEnabled) {
                        IconButton(onClick = onOpenInterests) {
                            Icon(Icons.Filled.Tag, stringResource(R.string.rec_interests))
                        }
                        IconButton(onClick = viewModel::refresh) {
                            Icon(Icons.Filled.Refresh, stringResource(R.string.rec_refresh))
                        }
                    }
                },
            )
        },
    ) { padding ->
        val contentModifier = Modifier.fillMaxSize().padding(padding)
        if (!discoveryEnabled) {
            MessageBox(
                message = stringResource(R.string.rec_disabled_description),
                modifier = contentModifier,
                action = {
                    Button(onClick = viewModel::enableDiscovery, enabled = !state.enabling) {
                        Text(stringResource(R.string.rec_enable))
                    }
                },
            )
            return@Scaffold
        }
        Column(contentModifier) {
            TextButton(onClick = onOpenInterests, modifier = Modifier.padding(horizontal = 8.dp)) {
                Text(stringResource(R.string.rec_interests))
            }
            PrimaryTabRow(selectedTabIndex = state.tab.ordinal) {
                RecommendationTab.entries.forEach { tab ->
                    Tab(
                        selected = tab == state.tab,
                        onClick = { viewModel.selectTab(tab) },
                        text = {
                            Text(
                                stringResource(
                                    if (tab == RecommendationTab.NEW) R.string.rec_tab_new else R.string.rec_tab_later,
                                ),
                            )
                        },
                    )
                }
            }
            Text(
                state.lastRunAt?.let {
                    stringResource(R.string.rec_last_run, lastRunFormatter.format(it.atZone(ZoneId.systemDefault())))
                } ?: stringResource(R.string.rec_last_run_never),
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 8.dp),
            )
            Box(Modifier.weight(1f)) {
                when {
                    state.loading && state.items.isEmpty() ->
                        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
                    state.loadError != null && state.items.isEmpty() -> MessageBox(
                        message = errorMessage(state.loadError!!),
                        action = { TextButton(onClick = viewModel::load) { Text(stringResource(R.string.rec_retry)) } },
                    )
                    state.items.isEmpty() -> MessageBox(stringResource(R.string.rec_empty))
                    else -> LazyColumn(
                        contentPadding = PaddingValues(16.dp),
                        verticalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        items(state.items, key = { it.id }) { candidate ->
                            CandidateCard(
                                candidate = candidate,
                                busy = candidate.id in state.busyIds,
                                showLater = state.tab == RecommendationTab.NEW,
                                onSubscribe = { subscribeTarget = candidate },
                                onLater = { viewModel.later(candidate) },
                                onDismiss = { viewModel.dismiss(candidate) },
                            )
                        }
                    }
                }
            }
            if (user?.externalSearchEnabled == false) {
                ExternalSearchGuide(onOpenSettings)
            }
        }
    }

    subscribeTarget?.let { candidate ->
        FolderPickerDialog(
            title = stringResource(R.string.rec_subscribe_to_folder),
            folders = folders,
            selected = null,
            onPick = { folderId ->
                subscribeTarget = null
                viewModel.subscribe(candidate, folderId)
            },
            onDismiss = { subscribeTarget = null },
        )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun CandidateCard(
    candidate: Candidate,
    busy: Boolean,
    showLater: Boolean,
    onSubscribe: () -> Unit,
    onLater: () -> Unit,
    onDismiss: () -> Unit,
) {
    val platform = LocalPlatformActions.current
    val siteUrl = candidate.siteUrl ?: candidate.feedUrl
    Card(Modifier.fillMaxWidth()) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(candidate.title.ifBlank { siteUrl }, style = MaterialTheme.typography.titleMedium)
            Text(
                siteUrl,
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.primary,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.clickable { platform.openUrl(siteUrl) },
            )
            candidate.description?.takeIf { it.isNotBlank() }?.let {
                Text(it, style = MaterialTheme.typography.bodyMedium, maxLines = 3, overflow = TextOverflow.Ellipsis)
            }
            if (candidate.sampleEntries.isNotEmpty()) {
                Text(
                    stringResource(R.string.rec_recent_entries),
                    style = MaterialTheme.typography.labelMedium,
                    modifier = Modifier.padding(top = 4.dp),
                )
                candidate.sampleEntries.forEach { sample ->
                    Text(
                        "・${sample.title}",
                        style = MaterialTheme.typography.bodySmall,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.clickable { platform.openUrl(sample.url) },
                    )
                }
            }
            reasons(candidate).forEach { reason ->
                Text(reason, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            if (candidate.matchedTerms.isNotEmpty()) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    candidate.matchedTerms.forEach { term ->
                        SuggestionChip(onClick = {}, label = { Text(term) })
                    }
                }
            }
            Row(
                Modifier.fillMaxWidth().padding(top = 4.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End),
            ) {
                TextButton(onClick = onDismiss, enabled = !busy) { Text(stringResource(R.string.rec_dismiss)) }
                if (showLater) {
                    OutlinedButton(onClick = onLater, enabled = !busy) { Text(stringResource(R.string.rec_later)) }
                }
                Button(onClick = onSubscribe, enabled = !busy) { Text(stringResource(R.string.rec_subscribe)) }
            }
        }
    }
}

/** Reason lines per source (design 4.7.6). */
@Composable
private fun reasons(candidate: Candidate): List<String> = candidate.sources.distinct().map { source ->
    when (source) {
        CandidateSource.LINK ->
            if (candidate.linkedBy.isEmpty()) {
                stringResource(R.string.rec_reason_link_generic)
            } else {
                stringResource(R.string.rec_reason_link, candidate.linkedBy.joinToString("") { "『$it』" })
            }
        CandidateSource.BLOGROLL -> stringResource(R.string.rec_reason_blogroll)
        CandidateSource.HACKER_NEWS -> stringResource(R.string.rec_reason_hn)
        CandidateSource.MASTODON -> stringResource(R.string.rec_reason_mastodon)
        CandidateSource.HATENA -> stringResource(R.string.rec_reason_hatena)
    }
}

/** Shown while external search is off (design 5.3.2 / 4.7.7). */
@Composable
private fun ExternalSearchGuide(onOpenSettings: () -> Unit) {
    Card(Modifier.fillMaxWidth().padding(16.dp)) {
        Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Text(stringResource(R.string.rec_external_title), style = MaterialTheme.typography.titleSmall)
            Text(stringResource(R.string.rec_external_privacy), style = MaterialTheme.typography.bodySmall)
            AssistChip(onClick = onOpenSettings, label = { Text(stringResource(R.string.rec_open_settings)) })
        }
    }
}
