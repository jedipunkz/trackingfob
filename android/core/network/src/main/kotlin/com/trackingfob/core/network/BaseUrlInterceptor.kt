package com.trackingfob.core.network

import okhttp3.Interceptor
import okhttp3.Response
import java.io.IOException

/**
 * Rewrites requests built against [TrackingfobApi.PLACEHOLDER_BASE_URL] to the server URL
 * from the settings, so the base URL can change at runtime without rebuilding Retrofit.
 */
class BaseUrlInterceptor(private val serverConfig: ServerConfig) : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val request = chain.request()
        val base = serverConfig.currentServerUrl()
            ?: throw IOException("Server URL is not configured")
        val original = request.url
        val basePath = base.encodedPath.trimEnd('/')
        val url = original.newBuilder()
            .scheme(base.scheme)
            .host(base.host)
            .port(base.port)
            .encodedPath(basePath + original.encodedPath)
            .build()
        return chain.proceed(request.newBuilder().url(url).build())
    }
}
