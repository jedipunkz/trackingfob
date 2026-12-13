package com.trackingfob.core.network

import com.trackingfob.core.network.dto.CandidateStatus
import com.trackingfob.core.network.dto.ChangePasswordRequest
import com.trackingfob.core.network.dto.CreateInviteRequest
import com.trackingfob.core.network.dto.CreateSubscriptionRequest
import com.trackingfob.core.network.dto.EntryStateUpdate
import com.trackingfob.core.network.dto.EntryStateUpdateRequest
import com.trackingfob.core.network.dto.EntryStatus
import com.trackingfob.core.network.dto.FolderNameRequest
import com.trackingfob.core.network.dto.FolderOrderRequest
import com.trackingfob.core.network.dto.InterestModeRequest
import com.trackingfob.core.network.dto.LoginRequest
import com.trackingfob.core.network.dto.MarkAllReadRequest
import com.trackingfob.core.network.dto.RecommendationSubscribeRequest
import com.trackingfob.core.network.dto.RegisterRequest
import com.trackingfob.core.network.dto.SubscriptionOrderRequest
import com.trackingfob.core.network.dto.UpdateMeRequest
import com.trackingfob.core.network.dto.UpdateSubscriptionRequest
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.jsonObject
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

/** Serialization of every DTO family against the shapes in docs/api.md. */
class ApiSerializationTest {

    private lateinit var server: MockWebServer
    private lateinit var api: TrackingfobApi
    private val tokens = InMemoryTokenStore(access = "access-1", refresh = "refresh-1")

    @Before
    fun setUp() {
        server = MockWebServer()
        server.start()
        api = ApiClientFactory.create(FixedServerConfig(server.url("/")), tokens).api
    }

    @After
    fun tearDown() {
        server.close()
    }

    private fun enqueueJson(body: String, code: Int = 200) {
        server.enqueue(
            MockResponse.Builder()
                .code(code)
                .addHeader("Content-Type", "application/json; charset=utf-8")
                .body(body)
                .build(),
        )
    }

    private fun enqueueNoContent() {
        server.enqueue(MockResponse.Builder().code(204).build())
    }

    private fun RecordedRequest.bodyJson(): JsonElement =
        Json.parseToJsonElement(body!!.utf8())

    private fun RecordedRequest.bodyKeys(): Set<String> = bodyJson().jsonObject.keys

    @Test
    fun auth_login_register_refresh_logout() = runTest {
        enqueueJson(tokenJson("a2", "r2"), code = 201)
        val reg = api.register(RegisterRequest("a@example.com", "correct horse battery", "CODE"))
        assertEquals("a2", reg.accessToken)
        assertTrue(reg.user.isAdmin)
        assertNull(reg.user.mastodonInstance)
        var req = server.takeRequest()
        assertEquals("POST", req.method)
        assertEquals("/api/v1/auth/register", req.url.encodedPath)
        assertEquals(setOf("email", "password", "invite_code"), req.bodyKeys())
        // Unauthenticated endpoints never carry the bearer token.
        assertNull(req.headers["Authorization"])

        enqueueJson(tokenJson("a3", "r3"))
        api.login(LoginRequest("a@example.com", "pw"))
        req = server.takeRequest()
        assertEquals("/api/v1/auth/login", req.url.encodedPath)
        assertNull(req.headers["Authorization"])

        enqueueNoContent()
        api.logout(com.trackingfob.core.network.dto.RefreshTokenRequest("r3"))
        req = server.takeRequest()
        assertEquals("/api/v1/auth/logout", req.url.encodedPath)
        assertEquals("Bearer access-1", req.headers["Authorization"])
        assertEquals("""{"refresh_token":"r3"}""", req.body!!.utf8())
    }

    @Test
    fun me_patch_omits_unset_fields_and_sends_empty_string_to_clear() = runTest {
        val user = """{"id":"u","email":"a@example.com","is_admin":false,"discovery_enabled":false,
            "external_search_enabled":true,"mastodon_instance":"mstdn.jp","created_at":"2026-12-01T00:00:00Z"}"""
        enqueueJson(user)
        val me = api.me()
        assertEquals("mstdn.jp", me.mastodonInstance)
        assertTrue(me.externalSearchEnabled)
        server.takeRequest()

        enqueueJson(user)
        api.updateMe(UpdateMeRequest(mastodonInstance = ""))
        val req = server.takeRequest()
        assertEquals("PATCH", req.method)
        assertEquals("""{"mastodon_instance":""}""", req.body!!.utf8())

        enqueueJson(user)
        api.updateMe(UpdateMeRequest(discoveryEnabled = true))
        assertEquals("""{"discovery_enabled":true}""", server.takeRequest().body!!.utf8())

        enqueueNoContent()
        api.changePassword(ChangePasswordRequest("old-password-1", "new-password-12"))
        val pw = server.takeRequest()
        assertEquals("PUT", pw.method)
        assertEquals("/api/v1/me/password", pw.url.encodedPath)
        assertEquals(setOf("current_password", "new_password"), pw.bodyKeys())
    }

    @Test
    fun menu_folders_subscriptions() = runTest {
        enqueueJson(
            """{"all_unread":120,"starred_count":8,"recommendations_new":3,
              "folders":[{"id":"f1","name":"Tech","sort_order":0,"unread_count":50,
                "subscriptions":[{"id":"s1","feed_id":"fd1","title":"Blog","site_url":null,"unread_count":5,"has_error":true}]}],
              "unfiled":{"unread_count":10,"subscriptions":[]}}""",
        )
        val menu = api.menu()
        assertEquals(120, menu.allUnread)
        assertEquals("Tech", menu.folders.single().name)
        assertTrue(menu.folders.single().subscriptions.single().hasError)
        assertNull(menu.folders.single().subscriptions.single().siteUrl)
        assertEquals(10, menu.unfiled.unreadCount)
        server.takeRequest()

        enqueueJson("""{"items":[{"id":"f1","name":"Tech","sort_order":0,"unread_count":12}]}""")
        assertEquals(12, api.folders().items.single().unreadCount)
        server.takeRequest()

        enqueueJson("""{"id":"f2","name":"News","sort_order":1,"unread_count":0}""", code = 201)
        api.createFolder(FolderNameRequest("News"))
        assertEquals("""{"name":"News"}""", server.takeRequest().body!!.utf8())

        enqueueNoContent()
        api.reorderFolders(FolderOrderRequest(listOf("f2", "f1")))
        val order = server.takeRequest()
        assertEquals("/api/v1/folders/order", order.url.encodedPath)
        assertEquals("""{"folder_ids":["f2","f1"]}""", order.body!!.utf8())

        enqueueNoContent()
        api.reorderSubscriptions(TrackingfobApi.FOLDER_NONE, SubscriptionOrderRequest(listOf("s2", "s1")))
        val subOrder = server.takeRequest()
        assertEquals("/api/v1/folders/none/subscriptions/order", subOrder.url.encodedPath)
        assertEquals("""{"subscription_ids":["s2","s1"]}""", subOrder.body!!.utf8())

        val sub = """{"id":"s1","feed_id":"fd1","feed_url":"https://example.com/feed","site_url":"https://example.com",
            "title":"Example","title_override":null,"folder_id":null,"sort_order":0,"unread_count":3,
            "last_fetched_at":null,"last_error":"timeout","created_at":"2026-12-13T05:14:36Z"}"""
        enqueueJson(sub, code = 201)
        val created = api.createSubscription(CreateSubscriptionRequest(url = "https://example.com"))
        assertNull(created.folderId)
        assertEquals("timeout", created.lastError)
        assertEquals("""{"url":"https://example.com"}""", server.takeRequest().body!!.utf8())

        enqueueJson(sub)
        api.updateSubscription("s1", UpdateSubscriptionRequest(folderId = ""))
        val patch = server.takeRequest()
        assertEquals("PATCH", patch.method)
        assertEquals("""{"folder_id":""}""", patch.body!!.utf8())

        enqueueJson("""{"items":[$sub]}""")
        assertEquals("Example", api.subscriptions().items.single().title)
        server.takeRequest()

        enqueueNoContent()
        api.deleteSubscription("s1")
        val del = server.takeRequest()
        assertEquals("DELETE", del.method)
        assertEquals("/api/v1/subscriptions/s1", del.url.encodedPath)
    }

    @Test
    fun entries_query_detail_state_mark_all_read() = runTest {
        enqueueJson(
            """{"items":[{"id":9007199254740991,"feed_id":"fd1","subscription_id":"s1","feed_title":"Blog",
               "url":"https://example.com/1","title":"T","author":null,"summary":null,
               "published_at":"2026-12-13T05:14:36Z","is_read":false,"is_starred":true}],"next_cursor":null}""",
        )
        val page = api.entries(status = EntryStatus.STARRED, folderId = TrackingfobApi.FOLDER_NONE, cursor = "abc", limit = 50)
        assertEquals(9007199254740991L, page.items.single().id)
        assertNull(page.nextCursor)
        val req = server.takeRequest()
        assertEquals("starred", req.url.queryParameter("status"))
        assertEquals("none", req.url.queryParameter("folder_id"))
        assertEquals("abc", req.url.queryParameter("cursor"))
        assertEquals("50", req.url.queryParameter("limit"))
        assertNull(req.url.queryParameter("feed_id"))

        enqueueJson(
            """{"id":1,"feed_id":"fd1","subscription_id":"s1","feed_title":"Blog","url":"https://e/1","title":"T",
               "author":"A","summary":"S","published_at":"2026-12-13T05:14:36Z","is_read":true,"is_starred":false,
               "content_html":"<p>x</p>"}""",
        )
        assertEquals("<p>x</p>", api.entry(1).contentHtml)
        assertEquals("/api/v1/entries/1", server.takeRequest().url.encodedPath)

        enqueueNoContent()
        api.updateEntryStates(
            EntryStateUpdateRequest(listOf(EntryStateUpdate(1, isRead = true), EntryStateUpdate(2, isStarred = false))),
        )
        assertEquals(
            """{"items":[{"entry_id":1,"is_read":true},{"entry_id":2,"is_starred":false}]}""",
            server.takeRequest().body!!.utf8(),
        )

        enqueueJson("""{"updated":42}""")
        val marked = api.markAllRead(MarkAllReadRequest(folderId = "none", before = "2026-12-13T05:14:36Z"))
        assertEquals(42, marked.updated)
        assertEquals("""{"folder_id":"none","before":"2026-12-13T05:14:36Z"}""", server.takeRequest().body!!.utf8())

        enqueueJson("""{"unread":120}""")
        assertEquals(120, api.unreadCount().unread)
        server.takeRequest()
    }

    @Test
    fun sync_with_and_without_since() = runTest {
        enqueueJson(
            """{"server_time":"2026-12-13T05:14:36Z","folders":[],"subscriptions":[],
               "entries":[],"states":[{"entry_id":5,"is_read":true,"is_starred":false,"updated_at":"2026-12-13T05:00:00Z"}],
               "has_more":true,"next_cursor":"c1"}""",
        )
        val first = api.sync()
        assertTrue(first.hasMore)
        assertEquals("c1", first.nextCursor)
        assertEquals(5L, first.states.single().entryId)
        val req1 = server.takeRequest()
        assertNull(req1.url.queryParameter("since"))

        enqueueJson(
            """{"server_time":"2026-12-13T05:20:00Z","folders":[],"subscriptions":[],"entries":[],"states":[],
               "has_more":false,"next_cursor":null}""",
        )
        val second = api.sync(since = "2026-12-13T05:14:36Z", cursor = "c1")
        assertFalse(second.hasMore)
        val req2 = server.takeRequest()
        assertEquals("2026-12-13T05:14:36Z", req2.url.queryParameter("since"))
        assertEquals("c1", req2.url.queryParameter("cursor"))
    }

    @Test
    fun recommendations_and_interests() = runTest {
        enqueueJson(
            """{"items":[{"id":"c1","feed_url":"https://x/feed","site_url":"https://x","title":"X","description":null,
               "score":0.73,"sources":["link","hatena","future-source"],"linked_by":[{"subscription_id":"s1","title":"Y"}],
               "matched_terms":["機械学習","rust"],"sample_entries":[{"title":"a","url":"https://x/a","published_at":"2026-12-01T00:00:00Z"}],
               "status":"later","discovered_at":"2026-12-10T00:00:00Z"}],"last_run_at":null}""",
        )
        val recs = api.recommendations(CandidateStatus.LATER)
        assertEquals(0.73, recs.items.single().score, 0.0001)
        assertEquals(listOf("機械学習", "rust"), recs.items.single().matchedTerms)
        assertNull(recs.lastRunAt)
        assertEquals("later", server.takeRequest().url.queryParameter("status"))

        enqueueJson(
            """{"id":"s9","feed_id":"fd9","feed_url":"https://x/feed","site_url":null,"title":"X","title_override":null,
               "folder_id":"f1","sort_order":3,"unread_count":0,"last_fetched_at":"2026-12-13T05:14:36Z","last_error":null,
               "created_at":"2026-12-13T05:14:36Z"}""",
            code = 201,
        )
        api.subscribeRecommendation("c1", RecommendationSubscribeRequest(folderId = "f1"))
        assertEquals("""{"folder_id":"f1"}""", server.takeRequest().body!!.utf8())

        enqueueJson("""{"queued":true}""", code = 202)
        assertTrue(api.refreshRecommendations().queued)
        server.takeRequest()

        enqueueJson("""{"items":[{"term":"機械学習","weight":0.42,"mode":"pinned"}]}""")
        assertEquals("pinned", api.interests().items.single().mode)
        server.takeRequest()

        enqueueJson("""{"term":"a/b c","weight":0.1,"mode":"excluded"}""")
        api.setInterestMode("a/b c", InterestModeRequest("excluded"))
        val put = server.takeRequest()
        // The term must stay one path segment: '/' and ' ' are percent-encoded.
        assertEquals("/api/v1/interests/a%2Fb%20c", put.url.encodedPath)

        enqueueJson("""{"term":"機械学習","weight":0.1,"mode":"auto"}""")
        api.setInterestMode("機械学習", InterestModeRequest("auto"))
        assertEquals(
            "/api/v1/interests/%E6%A9%9F%E6%A2%B0%E5%AD%A6%E7%BF%92",
            server.takeRequest().url.encodedPath,
        )
    }

    @Test
    fun admin_invites() = runTest {
        val invite = """{"id":"i1","email":null,"status":"active","created_at":"2026-12-13T05:14:36Z",
            "expires_at":"2026-12-20T05:14:36Z","used_at":null,"used_by_email":null}"""
        enqueueJson("""{"invite":$invite,"code":"ABCDEFGHIJKLMNOP"}""", code = 201)
        val created = api.createInvite(CreateInviteRequest())
        assertEquals("ABCDEFGHIJKLMNOP", created.code)
        assertEquals("{}", server.takeRequest().body!!.utf8())

        enqueueJson("""{"items":[$invite]}""")
        assertEquals("active", api.invites().items.single().status)
        server.takeRequest()
    }

    @Test
    fun error_body_is_parsed_into_http_error() = runTest {
        enqueueJson(
            """{"error":{"code":"conflict","message":"multiple feeds found",
               "details":["https://example.com/atom.xml","https://example.com/rss.xml"]}}""",
            code = 409,
        )
        val result = apiCall { api.createSubscription(CreateSubscriptionRequest("https://example.com")) }
        result as ApiResult.HttpError
        assertEquals(409, result.code)
        assertEquals("conflict", result.errorBody!!.code)
        assertEquals(2, result.errorBody.details!!.size)

        enqueueJson("""{"error":{"code":"too_many_requests","message":"try later"}}""", code = 429)
        val limited = apiCall { api.refreshRecommendations() }
        limited as ApiResult.HttpError
        assertEquals(429, limited.code)
        assertNull(limited.errorBody!!.details)
    }

    @Test
    fun missing_server_url_is_a_network_error() = runTest {
        val noServer = ApiClientFactory.create(FixedServerConfig(null), tokens).api
        val result = apiCall { noServer.me() }
        assertTrue(result is ApiResult.NetworkError)
    }
}
