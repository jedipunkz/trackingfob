package com.trackingfob.core.network.di

import com.trackingfob.core.network.ApiClientFactory
import com.trackingfob.core.network.BuildConfig
import com.trackingfob.core.network.DataStoreServerConfig
import com.trackingfob.core.network.KeystoreTokenStore
import com.trackingfob.core.network.ServerConfig
import com.trackingfob.core.network.TokenStore
import com.trackingfob.core.network.TrackingfobApi
import com.trackingfob.core.network.TrackingfobJson
import dagger.Binds
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import kotlinx.serialization.json.Json
import okhttp3.Interceptor
import okhttp3.logging.HttpLoggingInterceptor
import javax.inject.Singleton

@Module
@InstallIn(SingletonComponent::class)
abstract class NetworkBindingsModule {
    @Binds
    abstract fun bindTokenStore(impl: KeystoreTokenStore): TokenStore

    @Binds
    abstract fun bindServerConfig(impl: DataStoreServerConfig): ServerConfig
}

/** Provides OkHttp / Retrofit / Json (design 5.4 NetworkModule). */
@Module
@InstallIn(SingletonComponent::class)
object NetworkModule {

    @Provides
    @Singleton
    fun provideJson(): Json = TrackingfobJson

    @Provides
    @Singleton
    fun provideClients(
        serverConfig: ServerConfig,
        tokenStore: TokenStore,
        json: Json,
    ): ApiClientFactory.Clients = ApiClientFactory.create(
        serverConfig = serverConfig,
        tokenStore = tokenStore,
        debugInterceptors = debugInterceptors(),
        json = json,
    )

    @Provides
    @Singleton
    fun provideApi(clients: ApiClientFactory.Clients): TrackingfobApi = clients.api

    private fun debugInterceptors(): List<Interceptor> {
        if (!BuildConfig.DEBUG) return emptyList()
        // Headers only: bodies contain passwords and tokens. Authorization is redacted.
        val logging = HttpLoggingInterceptor().apply {
            level = HttpLoggingInterceptor.Level.HEADERS
            redactHeader("Authorization")
            redactHeader("Cookie")
            redactHeader("Set-Cookie")
        }
        return listOf(logging)
    }
}
