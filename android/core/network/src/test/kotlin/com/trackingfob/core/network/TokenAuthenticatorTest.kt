package com.trackingfob.core.network

import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import mockwebserver3.Dispatcher
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import mockwebserver3.RecordedRequest
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import java.util.concurrent.atomic.AtomicInteger

class TokenAuthenticatorTest {

    private lateinit var server: MockWebServer
    private val refreshCalls = AtomicInteger(0)

    @Volatile
    private var refreshStatus = 200

    @Volatile
    private var validAccessToken = "new-access"

    private val user = """{"id":"u","email":"a@example.com","is_admin":false,"discovery_enabled":true,
        "external_search_enabled":false,"mastodon_instance":null,"created_at":"2026-12-01T00:00:00Z"}"""

    @Before
    fun setUp() {
        server = MockWebServer()
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                return when (request.url.encodedPath) {
                    "/api/v1/auth/refresh" -> {
                        refreshCalls.incrementAndGet()
                        // Widen the race window so concurrent 401s overlap.
                        Thread.sleep(200)
                        if (refreshStatus == 200) {
                            json(200, tokenJson(validAccessToken, "new-refresh"))
                        } else {
                            json(refreshStatus, """{"error":{"code":"unauthorized","message":"invalid or expired token"}}""")
                        }
                    }
                    else -> if (request.headers["Authorization"] == "Bearer $validAccessToken") {
                        json(200, user)
                    } else {
                        json(401, """{"error":{"code":"unauthorized","message":"invalid or expired token"}}""")
                    }
                }
            }
        }
        server.start()
    }

    @After
    fun tearDown() {
        server.close()
    }

    private fun json(code: Int, body: String) = MockResponse.Builder()
        .code(code)
        .addHeader("Content-Type", "application/json")
        .body(body)
        .build()

    @Test
    fun expired_token_is_refreshed_and_request_retried() = runBlocking {
        val tokens = InMemoryTokenStore(access = "expired", refresh = "old-refresh")
        val api = ApiClientFactory.create(FixedServerConfig(server.url("/")), tokens).api

        val result = apiCall { api.me() }

        assertTrue(result is ApiResult.Success)
        assertEquals(1, refreshCalls.get())
        assertEquals("new-access", tokens.accessToken)
        assertEquals("new-refresh", tokens.storedRefreshToken)

        val first = server.takeRequest()
        assertEquals("Bearer expired", first.headers["Authorization"])
        val refresh = server.takeRequest()
        assertEquals("/api/v1/auth/refresh", refresh.url.encodedPath)
        assertNull(refresh.headers["Authorization"])
        assertEquals("""{"refresh_token":"old-refresh"}""", refresh.body!!.utf8())
        val retry = server.takeRequest()
        assertEquals("Bearer new-access", retry.headers["Authorization"])
    }

    @Test
    fun missing_access_token_after_process_start_is_refreshed() = runBlocking {
        val tokens = InMemoryTokenStore(access = null, refresh = "old-refresh")
        val api = ApiClientFactory.create(FixedServerConfig(server.url("/")), tokens).api

        assertTrue(apiCall { api.me() } is ApiResult.Success)
        assertEquals(1, refreshCalls.get())
    }

    @Test
    fun concurrent_401s_trigger_exactly_one_refresh() = runBlocking {
        val tokens = InMemoryTokenStore(access = "expired", refresh = "old-refresh")
        val api = ApiClientFactory.create(FixedServerConfig(server.url("/")), tokens).api

        val results = withContext(Dispatchers.IO) {
            (1..8).map { async { apiCall { api.me() } } }.awaitAll()
        }

        assertTrue(results.all { it is ApiResult.Success })
        assertEquals(1, refreshCalls.get())
    }

    @Test
    fun refresh_failure_moves_to_logged_out_state() = runBlocking {
        refreshStatus = 401
        val tokens = InMemoryTokenStore(access = "expired", refresh = "revoked-refresh")
        val api = ApiClientFactory.create(FixedServerConfig(server.url("/")), tokens).api

        val result = apiCall { api.me() }

        assertTrue(result is ApiResult.HttpError && result.code == 401)
        assertEquals(1, refreshCalls.get())
        assertNull(tokens.accessToken)
        assertNull(tokens.storedRefreshToken)
        assertFalse(tokens.hasSession.first())
    }

    @Test
    fun transient_refresh_failure_keeps_session() = runBlocking {
        refreshStatus = 503
        val tokens = InMemoryTokenStore(access = "expired", refresh = "old-refresh")
        val api = ApiClientFactory.create(FixedServerConfig(server.url("/")), tokens).api

        val result = apiCall { api.me() }

        assertTrue(result is ApiResult.HttpError && result.code == 401)
        assertEquals("old-refresh", tokens.storedRefreshToken)
        assertTrue(tokens.hasSession.first())
    }

    @Test
    fun login_401_does_not_trigger_refresh() = runBlocking {
        val tokens = InMemoryTokenStore(access = null, refresh = "old-refresh")
        val api = ApiClientFactory.create(FixedServerConfig(server.url("/")), tokens).api

        val result = apiCall {
            api.login(com.trackingfob.core.network.dto.LoginRequest("a@example.com", "wrong-password"))
        }

        assertTrue(result is ApiResult.HttpError && result.code == 401)
        assertEquals(0, refreshCalls.get())
    }
}
