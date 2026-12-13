package com.trackingfob.core.ui

import androidx.compose.runtime.Composable
import androidx.compose.ui.res.stringResource
import com.trackingfob.core.data.model.DataError
import com.trackingfob.core.data.repository.AuthRepository

/** Japanese user-facing message for a [DataError] (codes from docs/api.md 1.1). */
@Composable
fun errorMessage(error: DataError): String = when (error) {
    DataError.Network -> stringResource(R.string.error_network)
    DataError.Unauthorized -> stringResource(R.string.error_unauthorized)
    is DataError.Http -> when {
        error.code == AuthRepository.INVALID_SERVER_URL -> stringResource(R.string.error_invalid_server_url)
        error.status == 403 -> stringResource(R.string.error_forbidden)
        error.status == 404 -> stringResource(R.string.error_not_found)
        error.status == 409 -> stringResource(R.string.error_conflict)
        error.status == 422 || error.status == 400 -> buildString {
            append(stringResource(R.string.error_validation))
            if (error.details.isNotEmpty()) append("\n").append(error.details.joinToString("\n"))
        }
        error.status == 423 -> stringResource(R.string.error_locked)
        error.status == 429 -> stringResource(R.string.error_rate_limited)
        error.status == 503 -> stringResource(R.string.error_unavailable)
        else -> stringResource(R.string.error_server, error.status)
    }
}
