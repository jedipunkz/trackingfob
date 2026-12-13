package com.trackingfob.core.network

import okhttp3.Interceptor
import okhttp3.Response

/** Adds `Authorization: Bearer <access_token>` when an access token is held (design 5.4). */
class AuthInterceptor(private val tokenStore: TokenStore) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val request = chain.request()
        if (request.header(AUTHORIZATION) != null || isUnauthenticatedPath(request.url.encodedPath)) {
            return chain.proceed(request)
        }
        val token = tokenStore.accessToken ?: return chain.proceed(request)
        return chain.proceed(
            request.newBuilder().header(AUTHORIZATION, "Bearer $token").build(),
        )
    }

    companion object {
        const val AUTHORIZATION = "Authorization"

        private val UNAUTHENTICATED_SUFFIXES = listOf(
            "/api/v1/auth/login",
            "/api/v1/auth/register",
            "/api/v1/auth/refresh",
        )

        /** Endpoints that never take a bearer token and whose 401 must not trigger a refresh. */
        fun isUnauthenticatedPath(encodedPath: String): Boolean =
            UNAUTHENTICATED_SUFFIXES.any { encodedPath.endsWith(it) }
    }
}
