package com.trackingfob.core.network

import kotlinx.serialization.json.Json

/**
 * JSON configuration shared by the API client.
 *
 * - `explicitNulls = false`: null request properties are omitted, which is how PATCH bodies
 *   express "do not change" (docs/api.md 1). Clearing a value is done with "" instead.
 * - `ignoreUnknownKeys = true`: additive server changes must not break older clients.
 */
val TrackingfobJson: Json = Json {
    explicitNulls = false
    ignoreUnknownKeys = true
    encodeDefaults = true
}
