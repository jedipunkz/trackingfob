package com.trackingfob.core.data.repository

import com.trackingfob.core.data.android.AppPreferences
import com.trackingfob.core.data.android.toModel
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.model.DataResult
import com.trackingfob.core.data.model.Menu
import com.trackingfob.core.data.model.map
import com.trackingfob.core.data.model.toDataError
import com.trackingfob.core.data.model.toDataResult
import com.trackingfob.core.database.TrackingfobDatabase
import com.trackingfob.core.database.entity.MenuCacheEntity
import com.trackingfob.core.network.ApiResult
import com.trackingfob.core.network.TrackingfobApi
import com.trackingfob.core.network.TrackingfobJson
import com.trackingfob.core.network.apiCall
import com.trackingfob.core.network.dto.CreateSubscriptionRequest
import com.trackingfob.core.network.dto.FolderNameRequest
import com.trackingfob.core.network.dto.FolderOrderRequest
import com.trackingfob.core.network.dto.MenuResponse
import com.trackingfob.core.network.dto.SubscriptionOrderRequest
import com.trackingfob.core.network.dto.UpdateSubscriptionRequest
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.serialization.SerializationException
import javax.inject.Inject
import javax.inject.Singleton

/** Outcome of POST /subscriptions (docs/api.md 3.2). */
sealed interface AddSubscriptionResult {
    data class Added(val title: String) : AddSubscriptionResult

    /** The page links several feeds; the user picks one and the request is sent again. */
    data class MultipleFeeds(val feedUrls: List<String>) : AddSubscriptionResult

    data object AlreadySubscribed : AddSubscriptionResult

    /** 422: not a feed and no feed link found, or invalid input. */
    data class NotAFeed(val message: String?) : AddSubscriptionResult

    data class Failed(val error: DataError) : AddSubscriptionResult
}

/** Left menu, folders and subscriptions. The last GET /menu is cached in Room for offline use. */
@Singleton
class MenuRepository @Inject constructor(
    private val api: TrackingfobApi,
    private val db: TrackingfobDatabase,
    private val prefs: AppPreferences,
) {
    private val cacheDao get() = db.menuCacheDao()

    val menu: Flow<Menu?> = cacheDao.observe().map { cache -> cache?.let { decode(it.json)?.toModel() } }

    val expandedFolders: Flow<Set<String>> = prefs.expandedFolders

    suspend fun toggleExpanded(key: String) = prefs.toggleFolderExpanded(key)

    suspend fun refresh(): DataResult<Unit> =
        apiCall { api.menu() }.toDataResult().map { saveCache(it) }

    suspend fun createFolder(name: String): DataResult<Unit> =
        apiCall { api.createFolder(FolderNameRequest(name.trim())) }.toDataResult().thenRefresh()

    suspend fun renameFolder(id: String, name: String): DataResult<Unit> =
        apiCall { api.renameFolder(id, FolderNameRequest(name.trim())) }.toDataResult().thenRefresh()

    /** Subscriptions of the folder move to "unfiled" on the server. */
    suspend fun deleteFolder(id: String): DataResult<Unit> =
        apiCall { api.deleteFolder(id) }.toDataResult().thenRefresh()

    /** [folderIds] must list every folder of the user (docs/api.md 3.2). */
    suspend fun reorderFolders(folderIds: List<String>): DataResult<Unit> {
        updateCache { menu ->
            val byId = menu.folders.associateBy { it.id }
            val reordered = folderIds.mapIndexedNotNull { index, id -> byId[id]?.copy(sortOrder = index) }
            if (reordered.size != menu.folders.size) menu else menu.copy(folders = reordered)
        }
        return apiCall { api.reorderFolders(FolderOrderRequest(folderIds)) }.toDataResult().refreshOnFailure()
    }

    /** [folderId] null = unfiled. [subscriptionIds] must list every subscription of that folder. */
    suspend fun reorderSubscriptions(folderId: String?, subscriptionIds: List<String>): DataResult<Unit> {
        updateCache { menu ->
            fun <T> List<T>.reorder(id: (T) -> String): List<T> {
                val byId = associateBy(id)
                val out = subscriptionIds.mapNotNull { byId[it] }
                return if (out.size == size) out else this
            }
            if (folderId == null) {
                menu.copy(unfiled = menu.unfiled.copy(subscriptions = menu.unfiled.subscriptions.reorder { it.id }))
            } else {
                menu.copy(
                    folders = menu.folders.map { f ->
                        if (f.id == folderId) f.copy(subscriptions = f.subscriptions.reorder { it.id }) else f
                    },
                )
            }
        }
        val pathId = folderId ?: TrackingfobApi.FOLDER_NONE
        return apiCall { api.reorderSubscriptions(pathId, SubscriptionOrderRequest(subscriptionIds)) }
            .toDataResult().refreshOnFailure()
    }

    /** [folderId] null moves the subscription to "unfiled" (`folder_id: ""`). */
    suspend fun moveSubscription(subscriptionId: String, folderId: String?): DataResult<Unit> =
        apiCall {
            api.updateSubscription(subscriptionId, UpdateSubscriptionRequest(folderId = folderId ?: ""))
        }.toDataResult().thenRefresh()

    /** [title] null or blank removes the custom title (`title_override: ""`). */
    suspend fun renameSubscription(subscriptionId: String, title: String?): DataResult<Unit> =
        apiCall {
            api.updateSubscription(
                subscriptionId,
                UpdateSubscriptionRequest(titleOverride = title?.trim().orEmpty()),
            )
        }.toDataResult().thenRefresh()

    suspend fun unsubscribe(subscriptionId: String): DataResult<Unit> {
        val result = apiCall { api.deleteSubscription(subscriptionId) }.toDataResult()
        if (result is DataResult.Success) {
            db.entryDao().deleteBySubscription(subscriptionId)
            db.subscriptionDao().delete(subscriptionId)
        }
        return result.thenRefresh()
    }

    suspend fun addSubscription(url: String, folderId: String?): AddSubscriptionResult {
        val result = apiCall {
            api.createSubscription(CreateSubscriptionRequest(url = url.trim(), folderId = folderId))
        }
        return when (result) {
            is ApiResult.Success -> {
                refresh()
                AddSubscriptionResult.Added(result.value.title)
            }
            is ApiResult.HttpError -> when (result.code) {
                409 -> {
                    val feeds = result.errorBody?.details.orEmpty()
                    if (feeds.isNotEmpty()) {
                        AddSubscriptionResult.MultipleFeeds(feeds)
                    } else {
                        AddSubscriptionResult.AlreadySubscribed
                    }
                }
                422 -> AddSubscriptionResult.NotAFeed(result.errorBody?.message)
                else -> AddSubscriptionResult.Failed(result.toDataError())
            }
            is ApiResult.NetworkError -> AddSubscriptionResult.Failed(DataError.Network)
        }
    }

    private suspend fun DataResult<*>.thenRefresh(): DataResult<Unit> = when (this) {
        is DataResult.Success -> {
            refresh()
            DataResult.Success(Unit)
        }
        is DataResult.Failure -> this
    }

    private suspend fun DataResult<Unit>.refreshOnFailure(): DataResult<Unit> {
        if (this is DataResult.Failure) refresh()
        return this
    }

    private suspend fun saveCache(menu: MenuResponse) {
        cacheDao.upsert(
            MenuCacheEntity(
                json = TrackingfobJson.encodeToString(MenuResponse.serializer(), menu),
                fetchedAt = System.currentTimeMillis(),
            ),
        )
    }

    /** Optimistic local change so drag-and-drop does not snap back while the request runs. */
    private suspend fun updateCache(transform: (MenuResponse) -> MenuResponse) {
        val current = cacheDao.observe().first()?.let { decode(it.json) } ?: return
        saveCache(transform(current))
    }

    private fun decode(json: String): MenuResponse? = try {
        TrackingfobJson.decodeFromString(MenuResponse.serializer(), json)
    } catch (_: SerializationException) {
        null
    } catch (_: IllegalArgumentException) {
        null
    }
}
