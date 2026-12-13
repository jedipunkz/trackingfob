package com.trackingfob.feature.recommendations

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.trackingfob.core.data.model.InterestMode
import com.trackingfob.core.data.model.InterestTerm
import com.trackingfob.core.ui.LoadingBox
import com.trackingfob.core.ui.MessageBox
import com.trackingfob.core.ui.errorMessage

/** Interest terms: pinned / auto / excluded per term (design 4.7.4, 5.3.2). */
@Composable
fun InterestsScreen(
    viewModel: InterestsViewModel,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val snackbar = remember { SnackbarHostState() }
    val actionError = state.actionError?.let { errorMessage(it) }
    LaunchedEffect(actionError) {
        if (actionError != null) {
            snackbar.showSnackbar(actionError)
            viewModel.dismissError()
        }
    }

    Scaffold(
        modifier = modifier,
        snackbarHost = { SnackbarHost(snackbar) },
        topBar = {
            TopAppBar(
                title = { Text(stringResource(R.string.rec_interests)) },
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(Icons.AutoMirrored.Filled.ArrowBack, stringResource(R.string.rec_back))
                    }
                },
            )
        },
    ) { padding ->
        val contentModifier = Modifier.fillMaxSize().padding(padding)
        val loadError = state.loadError
        when {
            state.loading && state.terms.isEmpty() -> LoadingBox(contentModifier)
            loadError != null && state.terms.isEmpty() -> MessageBox(
                message = errorMessage(loadError),
                modifier = contentModifier,
                action = { TextButton(onClick = viewModel::load) { Text(stringResource(R.string.rec_retry)) } },
            )
            state.terms.isEmpty() -> MessageBox(stringResource(R.string.rec_interests_empty), contentModifier)
            else -> LazyColumn(contentModifier) {
                item {
                    Text(
                        stringResource(R.string.rec_interests_description),
                        style = MaterialTheme.typography.bodySmall,
                        modifier = Modifier.padding(16.dp),
                    )
                }
                items(state.terms, key = { it.term }) { term ->
                    InterestRow(term, onModeChange = { viewModel.setMode(term.term, it) })
                    HorizontalDivider()
                }
            }
        }
    }
}

private val modeOrder = listOf(InterestMode.PINNED, InterestMode.AUTO, InterestMode.EXCLUDED)

@Composable
private fun InterestRow(term: InterestTerm, onModeChange: (InterestMode) -> Unit) {
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Column(Modifier.weight(1f)) {
            Text(term.term, style = MaterialTheme.typography.bodyLarge)
            Text(
                stringResource(R.string.rec_interest_weight, term.weight),
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        SingleChoiceSegmentedButtonRow {
            modeOrder.forEachIndexed { index, mode ->
                SegmentedButton(
                    selected = term.mode == mode,
                    onClick = { if (term.mode != mode) onModeChange(mode) },
                    shape = SegmentedButtonDefaults.itemShape(index, modeOrder.size),
                    label = { Text(stringResource(mode.labelRes())) },
                )
            }
        }
    }
}

private fun InterestMode.labelRes(): Int = when (this) {
    InterestMode.PINNED -> R.string.rec_mode_pinned
    InterestMode.AUTO -> R.string.rec_mode_auto
    InterestMode.EXCLUDED -> R.string.rec_mode_excluded
}
