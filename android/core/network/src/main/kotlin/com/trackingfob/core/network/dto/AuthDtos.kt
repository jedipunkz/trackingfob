package com.trackingfob.core.network.dto

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/** docs/api.md 2: User. */
@Serializable
data class UserDto(
    val id: String,
    val email: String,
    @SerialName("is_admin") val isAdmin: Boolean,
    @SerialName("discovery_enabled") val discoveryEnabled: Boolean,
    @SerialName("external_search_enabled") val externalSearchEnabled: Boolean,
    @SerialName("mastodon_instance") val mastodonInstance: String?,
    @SerialName("created_at") val createdAt: String,
)

/** docs/api.md 2: TokenResponse. */
@Serializable
data class TokenResponse(
    @SerialName("access_token") val accessToken: String,
    @SerialName("access_token_expires_at") val accessTokenExpiresAt: String,
    @SerialName("refresh_token") val refreshToken: String,
    @SerialName("refresh_token_expires_at") val refreshTokenExpiresAt: String,
    val user: UserDto,
)

@Serializable
data class RegisterRequest(
    val email: String,
    val password: String,
    @SerialName("invite_code") val inviteCode: String,
)

@Serializable
data class LoginRequest(
    val email: String,
    val password: String,
)

/** Body of POST /auth/refresh and POST /auth/logout. */
@Serializable
data class RefreshTokenRequest(
    @SerialName("refresh_token") val refreshToken: String,
)

/**
 * PATCH /me. A null property is omitted from the JSON (no change); an empty string clears
 * [mastodonInstance] on the server (docs/api.md 1).
 */
@Serializable
data class UpdateMeRequest(
    @SerialName("discovery_enabled") val discoveryEnabled: Boolean? = null,
    @SerialName("external_search_enabled") val externalSearchEnabled: Boolean? = null,
    @SerialName("mastodon_instance") val mastodonInstance: String? = null,
)

@Serializable
data class ChangePasswordRequest(
    @SerialName("current_password") val currentPassword: String,
    @SerialName("new_password") val newPassword: String,
)
