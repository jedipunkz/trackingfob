package com.trackingfob.core.network.dto

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** docs/api.md 2: Invite. [status] is "active", "used" or "expired". */
@Serializable
data class InviteDto(
    val id: String,
    val email: String?,
    val status: String,
    @SerialName("created_at") val createdAt: String,
    @SerialName("expires_at") val expiresAt: String,
    @SerialName("used_at") val usedAt: String?,
    @SerialName("used_by_email") val usedByEmail: String?,
)

@Serializable
data class InviteListResponse(val items: List<InviteDto>)

@Serializable
data class CreateInviteRequest(val email: String? = null)

/** The plaintext [code] is only ever returned by this response (docs/api.md 3.7). */
@Serializable
data class CreateInviteResponse(
    val invite: InviteDto,
    val code: String,
)
