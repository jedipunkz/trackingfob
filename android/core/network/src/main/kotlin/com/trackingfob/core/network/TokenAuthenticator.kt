package com.trackingfob.core.network

import kotlinx.coroutines.runBlocking
import okhttp3.Authenticator
import okhttp3.Request
import okhttp3.Response
import okhttp3.Route

/**
 * On 401, refreshes the access token through [TokenRefresher] (which serializes concurrent
 * refreshes with a Mutex) and retries the request once with the new token. If the refresh fails
 * the original 401 is returned; an invalid refresh token clears the [TokenStore], which moves
 * the app to the logged-out state (design 5.4).
 */
class TokenAuthenticator(private val refresher: TokenRefresher) : Authenticator {

    override fun authenticate(route: Route?, response: Response): Request? {
        val request = response.request
        if (AuthInterceptor.isUnauthenticatedPath(request.url.encodedPath)) return null
        if (priorResponseCount(response) >= MAX_ATTEMPTS) return null

        val failedToken = request.header(AuthInterceptor.AUTHORIZATION)?.removePrefix("Bearer ")
        // OkHttp calls authenticators on its own worker threads, so blocking here is acceptable.
        val newToken = runBlocking { refresher.refresh(failedToken) } ?: return null
        if (newToken == failedToken) return null
        return request.newBuilder()
            .header(AuthInterceptor.AUTHORIZATION, "Bearer $newToken")
            .build()
    }

    private fun priorResponseCount(response: Response): Int {
        var count = 1
        var prior = response.priorResponse
        while (prior != null) {
            count++
            prior = prior.priorResponse
        }
        return count
    }

    private companion object {
        const val MAX_ATTEMPTS = 2
    }
}
