package com.trackingfob.core.data.di

import com.trackingfob.core.data.android.AppPreferences
import com.trackingfob.core.data.android.RoomEntryListStore
import com.trackingfob.core.data.android.RoomPendingStateStore
import com.trackingfob.core.data.android.RoomSyncLocalStore
import com.trackingfob.core.data.sync.EntryPageLoader
import com.trackingfob.core.data.sync.PendingStateStore
import com.trackingfob.core.data.sync.StateQueue
import com.trackingfob.core.data.sync.SyncEngine
import com.trackingfob.core.network.TrackingfobApi
import com.trackingfob.core.network.apiCall
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import javax.inject.Singleton

@Module
@InstallIn(SingletonComponent::class)
object DataModule {

    @Provides
    @Singleton
    @ApplicationScope
    fun provideApplicationScope(): CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    @Provides
    @Singleton
    fun providePendingStateStore(store: RoomPendingStateStore): PendingStateStore = store

    @Provides
    @Singleton
    fun provideStateQueue(api: TrackingfobApi, store: PendingStateStore): StateQueue =
        StateQueue(store = store, send = { request -> apiCall { api.updateEntryStates(request) } })

    @Provides
    @Singleton
    fun provideSyncEngine(
        api: TrackingfobApi,
        local: RoomSyncLocalStore,
        prefs: AppPreferences,
        pending: PendingStateStore,
        queue: StateQueue,
    ): SyncEngine = SyncEngine(
        fetch = { since, cursor -> apiCall { api.sync(since = since, cursor = cursor) } },
        local = local,
        cursorStore = prefs,
        pending = pending,
        queue = queue,
    )

    @Provides
    @Singleton
    fun provideEntryPageLoader(
        api: TrackingfobApi,
        store: RoomEntryListStore,
        pending: PendingStateStore,
    ): EntryPageLoader = EntryPageLoader(
        fetch = { request, cursor ->
            apiCall {
                api.entries(
                    status = com.trackingfob.core.network.dto.EntryStatus.entries
                        .first { it.wireValue == request.status },
                    feedId = request.feedId,
                    folderId = request.folderId,
                    cursor = cursor,
                    limit = request.pageSize,
                )
            }
        },
        store = store,
        pending = pending,
    )
}
