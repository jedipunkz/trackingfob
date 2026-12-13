package com.trackingfob.core.data.sync

import java.time.Instant
import java.time.format.DateTimeParseException
import java.time.temporal.ChronoUnit

/** RFC 3339 UTC timestamps as used by the API (docs/api.md 1). */
object Rfc3339 {
    fun parseMillis(value: String): Long? = parse(value)?.toEpochMilli()

    fun parse(value: String): Instant? = try {
        Instant.parse(value)
    } catch (_: DateTimeParseException) {
        null
    }

    /** Formats with second precision, e.g. 2026-12-13T05:14:36Z. */
    fun format(epochMillis: Long): String =
        Instant.ofEpochMilli(epochMillis).truncatedTo(ChronoUnit.SECONDS).toString()
}
