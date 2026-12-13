package com.trackingfob.core.network

import kotlinx.serialization.json.Json
import okhttp3.Dispatcher
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import java.util.concurrent.TimeUnit

/** Builds the OkHttp / Retrofit stack. Plain Kotlin so it can be exercised by JVM tests. */
object ApiClientFactory {

    fun baseClient(
        serverConfig: ServerConfig,
        debugInterceptors: List<Interceptor> = emptyList(),
    ): OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(10, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .addInterceptor(BaseUrlInterceptor(serverConfig))
        .apply { debugInterceptors.forEach { addInterceptor(it) } }
        .build()

    fun authenticatedClient(
        base: OkHttpClient,
        tokenStore: TokenStore,
        refresher: TokenRefresher,
    ): OkHttpClient = base.newBuilder()
        // Own dispatcher: the refresh request runs on [base]'s dispatcher while calls of this
        // client block in TokenAuthenticator. Sharing one dispatcher would deadlock once every
        // per-host slot is taken by a call that waits for the refresh.
        .dispatcher(Dispatcher())
        // POST /subscriptions waits for the first fetch of the feed (up to 30 s on the server).
        .readTimeout(45, TimeUnit.SECONDS)
        .addInterceptor(AuthInterceptor(tokenStore))
        .authenticator(TokenAuthenticator(refresher))
        .build()

    fun retrofit(client: OkHttpClient, json: Json = TrackingfobJson): Retrofit =
        Retrofit.Builder()
            .baseUrl(TrackingfobApi.PLACEHOLDER_BASE_URL)
            .client(client)
            .addConverterFactory(json.asConverterFactory("application/json; charset=utf-8".toMediaType()))
            .build()

    /** Wires everything: a bare client for refresh calls and an authenticated one for the rest. */
    fun create(
        serverConfig: ServerConfig,
        tokenStore: TokenStore,
        debugInterceptors: List<Interceptor> = emptyList(),
        json: Json = TrackingfobJson,
    ): Clients {
        val base = baseClient(serverConfig, debugInterceptors)
        val refreshApi = retrofit(base, json).create(AuthRefreshApi::class.java)
        val refresher = TokenRefresher.create(tokenStore, refreshApi)
        val client = authenticatedClient(base, tokenStore, refresher)
        val api = retrofit(client, json).create(TrackingfobApi::class.java)
        return Clients(api = api, refresher = refresher, okHttpClient = client)
    }

    class Clients(
        val api: TrackingfobApi,
        val refresher: TokenRefresher,
        val okHttpClient: OkHttpClient,
    )
}
