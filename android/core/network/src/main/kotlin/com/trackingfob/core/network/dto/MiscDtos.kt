package com.trackingfob.core.network.dto

import kotlinx.serialization.Serializable

/** docs/api.md 1.1: error body `{"error": {...}}`. */
@Serializable
data class ErrorEnvelope(val error: ApiErrorBody)

@Serializable
data class ApiErrorBody(
    val code: String,
    val message: String,
    /** Only present for validation errors and for 409 "multiple feeds" (feed URL list). */
    val details: List<String>? = null,
)

/** docs/api.md 3.5: POST /opml/import. */
@Serializable
data class OpmlImportResponse(
    val imported: Int,
    val skipped: Int,
    val errors: List<String>,
)

/** docs/api.md 3.8: GET /healthz. */
@Serializable
data class HealthResponse(val status: String)
