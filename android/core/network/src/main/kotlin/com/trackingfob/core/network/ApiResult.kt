package com.trackingfob.core.network

import com.trackingfob.core.network.dto.ApiErrorBody
import com.trackingfob.core.network.dto.ErrorEnvelope
import kotlinx.coroutines.CancellationException
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import retrofit2.HttpException
import java.io.IOException

/**
 * Result of an API call (design 5.4). Exceptions from Retrofit / OkHttp are converted here so
 * they never leak into the repository layer.
 */
sealed interface ApiResult<out T> {
    data class Success<T>(val value: T) : ApiResult<T>

    /** Non-2xx response. [errorBody] is the parsed `{"error": {...}}` body when present. */
    data class HttpError(val code: Int, val errorBody: ApiErrorBody?) : ApiResult<Nothing>

    /**
     * The request did not produce a usable response: I/O failure, no server URL configured, or a
     * response body that does not match the contract ([cause] is then a SerializationException).
     */
    data class NetworkError(val cause: Throwable) : ApiResult<Nothing>
}

inline fun <T, R> ApiResult<T>.map(transform: (T) -> R): ApiResult<R> = when (this) {
    is ApiResult.Success -> ApiResult.Success(transform(value))
    is ApiResult.HttpError -> this
    is ApiResult.NetworkError -> this
}

fun <T> ApiResult<T>.getOrNull(): T? = (this as? ApiResult.Success)?.value

/** Runs [block] and maps every failure to an [ApiResult]. Cancellation is rethrown. */
suspend fun <T> apiCall(json: Json = TrackingfobJson, block: suspend () -> T): ApiResult<T> =
    try {
        ApiResult.Success(block())
    } catch (e: CancellationException) {
        throw e
    } catch (e: HttpException) {
        ApiResult.HttpError(e.code(), parseErrorBody(json, e.response()?.errorBody()?.string()))
    } catch (e: IOException) {
        ApiResult.NetworkError(e)
    } catch (e: SerializationException) {
        ApiResult.NetworkError(e)
    } catch (e: IllegalArgumentException) {
        // Retrofit / OkHttp report malformed URLs and similar client-side problems this way.
        ApiResult.NetworkError(e)
    }

internal fun parseErrorBody(json: Json, body: String?): ApiErrorBody? {
    if (body.isNullOrBlank()) return null
    return try {
        json.decodeFromString(ErrorEnvelope.serializer(), body).error
    } catch (_: SerializationException) {
        null
    } catch (_: IllegalArgumentException) {
        null
    }
}
