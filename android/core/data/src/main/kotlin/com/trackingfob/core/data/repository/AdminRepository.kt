package com.trackingfob.core.data.repository

import com.trackingfob.core.data.model.CreatedInvite
import com.trackingfob.core.data.model.DataResult
import com.trackingfob.core.data.model.Invite
import com.trackingfob.core.data.model.InviteStatus
import com.trackingfob.core.data.model.map
import com.trackingfob.core.data.model.toDataResult
import com.trackingfob.core.data.sync.Rfc3339
import com.trackingfob.core.network.TrackingfobApi
import com.trackingfob.core.network.apiCall
import com.trackingfob.core.network.dto.CreateInviteRequest
import com.trackingfob.core.network.dto.InviteDto
import java.time.Instant
import javax.inject.Inject
import javax.inject.Singleton

/** Invite management for administrators (docs/api.md 3.7). */
@Singleton
class AdminRepository @Inject constructor(
    private val api: TrackingfobApi,
) {
    suspend fun invites(): DataResult<List<Invite>> =
        apiCall { api.invites() }.toDataResult().map { r -> r.items.map { it.toModel() } }

    /** The plaintext code is only in this result; it is never stored on the device. */
    suspend fun createInvite(email: String?): DataResult<CreatedInvite> =
        apiCall { api.createInvite(CreateInviteRequest(email?.trim()?.ifEmpty { null })) }
            .toDataResult()
            .map { CreatedInvite(it.invite.toModel(), it.code) }

    /** 409 if the invite was already used. */
    suspend fun deleteInvite(id: String): DataResult<Unit> =
        apiCall { api.deleteInvite(id) }.toDataResult()

    private fun InviteDto.toModel() = Invite(
        id = id,
        email = email,
        status = when (status) {
            "active" -> InviteStatus.ACTIVE
            "used" -> InviteStatus.USED
            "expired" -> InviteStatus.EXPIRED
            else -> InviteStatus.UNKNOWN
        },
        createdAt = Rfc3339.parse(createdAt) ?: Instant.EPOCH,
        expiresAt = Rfc3339.parse(expiresAt) ?: Instant.EPOCH,
        usedAt = usedAt?.let { Rfc3339.parse(it) },
        usedByEmail = usedByEmail,
    )
}
