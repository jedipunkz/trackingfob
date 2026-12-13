package com.trackingfob.android

import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.width
import androidx.compose.material3.DrawerValue
import androidx.compose.material3.ModalDrawerSheet
import androidx.compose.material3.ModalNavigationDrawer
import androidx.compose.material3.PermanentDrawerSheet
import androidx.compose.material3.Surface
import androidx.compose.material3.VerticalDivider
import androidx.compose.material3.adaptive.currentWindowAdaptiveInfoV2
import androidx.compose.material3.adaptive.layout.calculatePaneScaffoldDirective
import androidx.compose.material3.adaptive.navigation3.ListDetailSceneStrategy
import androidx.compose.material3.adaptive.navigation3.LocalListDetailSceneScope
import androidx.compose.material3.adaptive.navigation3.rememberListDetailSceneStrategy
import androidx.compose.material3.rememberDrawerState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.compose.LifecycleStartEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.navigation3.rememberViewModelStoreNavEntryDecorator
import androidx.navigation3.runtime.NavBackStack
import androidx.navigation3.runtime.NavKey
import androidx.navigation3.runtime.entryProvider
import androidx.navigation3.runtime.rememberNavBackStack
import androidx.navigation3.runtime.rememberSaveableStateHolderNavEntryDecorator
import androidx.navigation3.ui.NavDisplay
import androidx.window.core.layout.WindowSizeClass
import com.trackingfob.android.navigation.AddSubscriptionKey
import com.trackingfob.android.navigation.EntryDetailKey
import com.trackingfob.android.navigation.EntryListKey
import com.trackingfob.android.navigation.InterestsKey
import com.trackingfob.android.navigation.InvitesKey
import com.trackingfob.android.navigation.ListKind
import com.trackingfob.android.navigation.RecommendationsKey
import com.trackingfob.android.navigation.SettingsKey
import com.trackingfob.android.navigation.initialFilter
import com.trackingfob.android.navigation.source
import com.trackingfob.android.navigation.toKey
import com.trackingfob.android.navigation.toSelection
import com.trackingfob.core.data.repository.SessionState
import com.trackingfob.core.ui.LoadingBox
import com.trackingfob.core.ui.MessageBox
import com.trackingfob.feature.auth.AuthScreen
import com.trackingfob.feature.feeds.AddSubscriptionScreen
import com.trackingfob.feature.feeds.AddSubscriptionViewModel
import com.trackingfob.feature.feeds.AppMenu
import com.trackingfob.feature.feeds.CollapsedMenuWidth
import com.trackingfob.feature.feeds.ExpandedMenuWidth
import com.trackingfob.feature.feeds.MenuSelection
import com.trackingfob.feature.feeds.MenuViewModel
import com.trackingfob.feature.reader.EntryDetailScreen
import com.trackingfob.feature.reader.EntryDetailViewModel
import com.trackingfob.feature.reader.EntryListScreen
import com.trackingfob.feature.reader.EntryListViewModel
import com.trackingfob.feature.recommendations.InterestsScreen
import com.trackingfob.feature.recommendations.InterestsViewModel
import com.trackingfob.feature.recommendations.RecommendationsScreen
import com.trackingfob.feature.recommendations.RecommendationsViewModel
import com.trackingfob.feature.settings.InvitesScreen
import com.trackingfob.feature.settings.InvitesViewModel
import com.trackingfob.feature.settings.SettingsScreen
import com.trackingfob.feature.settings.SettingsViewModel
import kotlinx.coroutines.launch

/** Root: login screen or the main UI depending on the session. */
@Composable
fun TrackingfobApp(sharedUrl: String?, onSharedUrlConsumed: () -> Unit) {
    val mainViewModel: MainViewModel = hiltViewModel()
    val session by mainViewModel.session.collectAsStateWithLifecycle()
    Surface(Modifier.fillMaxSize()) {
        when (session) {
            null -> LoadingBox()
            SessionState.LOGGED_OUT -> AuthScreen()
            SessionState.LOGGED_IN -> {
                LifecycleStartEffect(Unit) {
                    mainViewModel.syncOnForeground()
                    onStopOrDispose { }
                }
                MainScreen(sharedUrl, onSharedUrlConsumed)
            }
        }
    }
}

/**
 * Left menu + content (design 5.3). Folded (compact width): modal drawer, one pane.
 * Unfolded: permanent menu (collapsible to 72dp) and list + detail side by side.
 *
 * The NavDisplay stays at the same position in the composition in both layouts, so the
 * back stack, the selected entry, ViewModels and scroll positions survive fold / unfold.
 */
@Composable
private fun MainScreen(sharedUrl: String?, onSharedUrlConsumed: () -> Unit) {
    val backStack = rememberNavBackStack(EntryListKey(ListKind.ALL))
    val menuViewModel: MenuViewModel = hiltViewModel()
    val menuState by menuViewModel.state.collectAsStateWithLifecycle()
    val drawerState = rememberDrawerState(DrawerValue.Closed)
    val scope = rememberCoroutineScope()

    val windowInfo = currentWindowAdaptiveInfoV2()
    val wide = windowInfo.windowSizeClass.isWidthAtLeastBreakpoint(WindowSizeClass.WIDTH_DP_MEDIUM_LOWER_BOUND)

    // Shared URL from another app: open "add subscription" with it.
    LaunchedEffect(sharedUrl) {
        if (sharedUrl != null) {
            backStack.resetTo(AddSubscriptionKey(sharedUrl))
            onSharedUrlConsumed()
        }
    }
    LaunchedEffect(wide) {
        if (wide) drawerState.snapTo(DrawerValue.Closed)
    }

    val selection = backStack.firstOrNull()?.toSelection()
    val onSelect: (MenuSelection) -> Unit = { item ->
        backStack.resetTo(item.toKey())
        scope.launch { drawerState.close() }
    }
    val openDrawer: (() -> Unit)? = if (wide) null else ({ scope.launch { drawerState.open() } })

    ModalNavigationDrawer(
        drawerState = drawerState,
        gesturesEnabled = !wide,
        drawerContent = {
            if (!wide) {
                ModalDrawerSheet {
                    AppMenu(
                        state = menuState,
                        selection = selection,
                        onSelect = onSelect,
                        viewModel = menuViewModel,
                        onToggleCollapsed = null,
                    )
                }
            }
        },
    ) {
        Row(Modifier.fillMaxSize()) {
            if (wide) {
                val width by animateDpAsState(
                    if (menuState.collapsed) CollapsedMenuWidth else ExpandedMenuWidth,
                    label = "menuWidth",
                )
                PermanentDrawerSheet(Modifier.width(width).fillMaxHeight()) {
                    AppMenu(
                        state = menuState,
                        selection = selection,
                        onSelect = onSelect,
                        viewModel = menuViewModel,
                        onToggleCollapsed = { menuViewModel.setCollapsed(!menuState.collapsed) },
                    )
                }
                VerticalDivider()
            }
            Box(Modifier.weight(1f).fillMaxHeight()) {
                MainNavDisplay(backStack = backStack, twoPane = wide, openDrawer = openDrawer)
            }
        }
    }
}

@Composable
private fun MainNavDisplay(
    backStack: NavBackStack<NavKey>,
    twoPane: Boolean,
    openDrawer: (() -> Unit)?,
) {
    // Material's default directive only splits at the expanded width class; the unfolded
    // Fold inner screen is narrower in portrait, so two panes are allowed from medium width.
    val defaultDirective = calculatePaneScaffoldDirective(currentWindowAdaptiveInfoV2())
    val directive = defaultDirective.copy(maxHorizontalPartitions = if (twoPane) 2 else 1)
    val listDetail = rememberListDetailSceneStrategy<NavKey>(directive = directive)

    NavDisplay(
        backStack = backStack,
        onBack = { if (backStack.size > 1) backStack.removeAt(backStack.lastIndex) },
        entryDecorators = listOf(
            rememberSaveableStateHolderNavEntryDecorator(),
            rememberViewModelStoreNavEntryDecorator(),
        ),
        sceneStrategies = listOf(listDetail),
        entryProvider = entryProvider {
            entry<EntryListKey>(
                metadata = ListDetailSceneStrategy.listPane(
                    detailPlaceholder = { MessageBox(stringResource(R.string.select_entry)) },
                ),
            ) { key ->
                val viewModel = hiltViewModel<EntryListViewModel, EntryListViewModel.Factory>(
                    creationCallback = { it.create(key.source, key.initialFilter) },
                )
                EntryListScreen(
                    viewModel = viewModel,
                    title = key.title ?: stringResource(key.defaultTitle()),
                    selectedEntryId = (backStack.lastOrNull() as? EntryDetailKey)?.entryId,
                    onEntryClick = { entry -> backStack.showDetail(EntryDetailKey(entry.id)) },
                    onMenuClick = openDrawer,
                )
            }
            entry<EntryDetailKey>(metadata = ListDetailSceneStrategy.detailPane()) { key ->
                val viewModel = hiltViewModel<EntryDetailViewModel, EntryDetailViewModel.Factory>(
                    creationCallback = { it.create(key.entryId) },
                )
                // In the two-pane scene the list is visible, so no back button.
                val singlePane = LocalListDetailSceneScope.current == null
                EntryDetailScreen(
                    viewModel = viewModel,
                    onBack = if (singlePane) ({ backStack.removeAt(backStack.lastIndex) }) else null,
                )
            }
            entry<RecommendationsKey> {
                RecommendationsScreen(
                    viewModel = hiltViewModel<RecommendationsViewModel>(),
                    onMenuClick = openDrawer,
                    onOpenInterests = { backStack.add(InterestsKey) },
                    onOpenSettings = { backStack.resetTo(SettingsKey) },
                )
            }
            entry<InterestsKey> {
                InterestsScreen(
                    viewModel = hiltViewModel<InterestsViewModel>(),
                    onBack = { backStack.removeAt(backStack.lastIndex) },
                )
            }
            entry<AddSubscriptionKey> { key ->
                val viewModel = hiltViewModel<AddSubscriptionViewModel, AddSubscriptionViewModel.Factory>(
                    creationCallback = { it.create(key.sharedUrl) },
                )
                AddSubscriptionScreen(
                    viewModel = viewModel,
                    showBack = false,
                    onNavigationClick = { openDrawer?.invoke() },
                )
            }
            entry<SettingsKey> {
                SettingsScreen(viewModel = hiltViewModel<SettingsViewModel>(), onMenuClick = openDrawer)
            }
            entry<InvitesKey> {
                InvitesScreen(viewModel = hiltViewModel<InvitesViewModel>(), onMenuClick = openDrawer)
            }
        },
    )
}

private fun EntryListKey.defaultTitle(): Int = when (kind) {
    ListKind.ALL -> R.string.title_all
    ListKind.STARRED -> R.string.title_starred
    ListKind.UNFILED -> R.string.title_unfiled
    ListKind.FOLDER, ListKind.FEED -> R.string.title_entries
}

/** Replaces the whole back stack with a top-level destination (left menu selection). */
private fun NavBackStack<NavKey>.resetTo(key: NavKey) {
    if (size == 1 && first() == key) return
    clear()
    add(key)
}

/** Opens an entry; a detail already on top is replaced so the stack stays list -> detail. */
private fun NavBackStack<NavKey>.showDetail(key: EntryDetailKey) {
    when (val top = lastOrNull()) {
        key -> Unit
        is EntryDetailKey -> set(lastIndex, key)
        else -> if (top != null) add(key)
    }
}
