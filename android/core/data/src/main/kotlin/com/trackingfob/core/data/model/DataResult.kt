package com.trackingfob.core.data.model

import com.trackingfob.core.network.ApiResult

/** Result type exposed by repositories; UI code never sees exceptions. */
sealed interface DataResult<out T> {
    data class Success<T>(val value: T) : DataResult<T>
    data class Failure(val error: DataError) : DataResult<Nothing>
}

sealed interface DataError {
    /** No connection, timeout, no server URL configured or an unreadable response. */
    data object Network : DataError

    /** 401 that could not be fixed by refreshing the token (the session is gone). */
    data object Unauthorized : DataError

    /** Any other non-2xx response with the server's error body (docs/api.md 1.1). */
    data class Http(
        val status: Int,
        val code: String?,
        val message: String?,
        val details: List<String>,
    ) : DataError
}

fun <T> ApiResult<T>.toDataResult(): DataResult<T> = when (this) {
    is ApiResult.Success -> DataResult.Success(value)
    is ApiResult.NetworkError -> DataResult.Failure(DataError.Network)
    is ApiResult.HttpError -> DataResult.Failure(toDataError())
}

fun ApiResult.HttpError.toDataError(): DataError =
    if (code == 401) {
        DataError.Unauthorized
    } else {
        DataError.Http(code, errorBody?.code, errorBody?.message, errorBody?.details.orEmpty())
    }

inline fun <T, R> DataResult<T>.map(transform: (T) -> R): DataResult<R> = when (this) {
    is DataResult.Success -> DataResult.Success(transform(value))
    is DataResult.Failure -> this
}

fun <T> DataResult<T>.getOrNull(): T? = (this as? DataResult.Success)?.value

fun DataResult<*>.errorOrNull(): DataError? = (this as? DataResult.Failure)?.error
