package com.trackingfob.core.data.android

import androidx.paging.LoadType
import androidx.paging.PagingState
import androidx.paging.RemoteMediator
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.model.toDataError
import com.trackingfob.core.data.sync.EntryListRequest
import com.trackingfob.core.data.sync.EntryPageLoader
import com.trackingfob.core.data.sync.PageLoadResult
import com.trackingfob.core.database.entity.EntryEntity
import com.trackingfob.core.network.ApiResult
import java.io.IOException

/** Thrown into Paging's LoadState so the UI can show what went wrong. */
class DataException(val error: DataError) : IOException(error.toString())

/**
 * Paging 3 RemoteMediator for an entry list: Room is the single source of truth
 * (`room3-paging` PagingSource) and pages from GET /entries are written into it.
 * The cursor bookkeeping lives in [EntryPageLoader] (JVM-tested).
 */
class EntryRemoteMediator(
    private val loader: EntryPageLoader,
    private val request: EntryListRequest,
) : RemoteMediator<Int, EntryEntity>() {

    override suspend fun initialize(): InitializeAction = InitializeAction.LAUNCH_INITIAL_REFRESH

    override suspend fun load(loadType: LoadType, state: PagingState<Int, EntryEntity>): MediatorResult {
        val result = when (loadType) {
            LoadType.REFRESH -> loader.refresh(request)
            LoadType.PREPEND -> return MediatorResult.Success(endOfPaginationReached = true)
            LoadType.APPEND -> loader.append(request)
        }
        return when (result) {
            is PageLoadResult.Loaded -> MediatorResult.Success(endOfPaginationReached = result.endReached)
            is PageLoadResult.Failed -> MediatorResult.Error(DataException(result.reason.toError()))
        }
    }

    private fun ApiResult<Nothing>.toError(): DataError = when (this) {
        is ApiResult.HttpError -> toDataError()
        else -> DataError.Network
    }
}
