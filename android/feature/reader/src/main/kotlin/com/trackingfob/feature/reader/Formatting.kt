package com.trackingfob.feature.reader

import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter

private val dateTimeFormatter = DateTimeFormatter.ofPattern("yyyy/MM/dd HH:mm")

/** Local date and time for list rows and the detail header. */
internal fun formatDateTime(instant: Instant): String =
    dateTimeFormatter.format(instant.atZone(ZoneId.systemDefault()))
