package com.trackingfob.core.network

import com.trackingfob.core.network.dto.CandidateStatus
import com.trackingfob.core.network.dto.ChangePasswordRequest
import com.trackingfob.core.network.dto.CreateInviteRequest
import com.trackingfob.core.network.dto.CreateInviteResponse
import com.trackingfob.core.network.dto.CreateSubscriptionRequest
import com.trackingfob.core.network.dto.EntryDetailDto
import com.trackingfob.core.network.dto.EntryPageResponse
import com.trackingfob.core.network.dto.EntryStateUpdateRequest
import com.trackingfob.core.network.dto.EntryStatus
import com.trackingfob.core.network.dto.FolderDto
import com.trackingfob.core.network.dto.FolderListResponse
import com.trackingfob.core.network.dto.FolderNameRequest
import com.trackingfob.core.network.dto.FolderOrderRequest
import com.trackingfob.core.network.dto.HealthResponse
import com.trackingfob.core.network.dto.InterestListResponse
import com.trackingfob.core.network.dto.InterestModeRequest
import com.trackingfob.core.network.dto.InterestTermDto
import com.trackingfob.core.network.dto.InviteListResponse
import com.trackingfob.core.network.dto.LoginRequest
import com.trackingfob.core.network.dto.MarkAllReadRequest
import com.trackingfob.core.network.dto.MarkAllReadResponse
import com.trackingfob.core.network.dto.MenuResponse
import com.trackingfob.core.network.dto.OpmlImportResponse
import com.trackingfob.core.network.dto.RecommendationListResponse
import com.trackingfob.core.network.dto.RecommendationSubscribeRequest
import com.trackingfob.core.network.dto.RefreshQueuedResponse
import com.trackingfob.core.network.dto.RefreshTokenRequest
import com.trackingfob.core.network.dto.RegisterRequest
import com.trackingfob.core.network.dto.SubscriptionDto
import com.trackingfob.core.network.dto.SubscriptionListResponse
import com.trackingfob.core.network.dto.SubscriptionOrderRequest
import com.trackingfob.core.network.dto.SyncResponse
import com.trackingfob.core.network.dto.TokenResponse
import com.trackingfob.core.network.dto.UnreadCountResponse
import com.trackingfob.core.network.dto.UpdateMeRequest
import com.trackingfob.core.network.dto.UpdateSubscriptionRequest
import com.trackingfob.core.network.dto.UserDto
import okhttp3.RequestBody
import okhttp3.ResponseBody
import retrofit2.http.Body
import retrofit2.http.DELETE
import retrofit2.http.GET
import retrofit2.http.PATCH
import retrofit2.http.POST
import retrofit2.http.PUT
import retrofit2.http.Path
import retrofit2.http.Query

/**
 * Hand-written Retrofit interface for every endpoint of docs/api.md (design 5.4).
 *
 * Paths are relative ("api/v1/...") and resolved against a placeholder base URL; the real
 * server URL from the settings screen is applied by [BaseUrlInterceptor].
 * Functions throw on failure; callers wrap them with [apiCall] so exceptions never reach the
 * repository layer.
 */
interface TrackingfobApi {

    // 3.1 Auth and user

    @POST("api/v1/auth/register")
    suspend fun register(@Body body: RegisterRequest): TokenResponse

    @POST("api/v1/auth/login")
    suspend fun login(@Body body: LoginRequest): TokenResponse

    @POST("api/v1/auth/refresh")
    suspend fun refresh(@Body body: RefreshTokenRequest): TokenResponse

    @POST("api/v1/auth/logout")
    suspend fun logout(@Body body: RefreshTokenRequest)

    @GET("api/v1/me")
    suspend fun me(): UserDto

    @PATCH("api/v1/me")
    suspend fun updateMe(@Body body: UpdateMeRequest): UserDto

    @PUT("api/v1/me/password")
    suspend fun changePassword(@Body body: ChangePasswordRequest)

    // 3.2 Menu, folders, subscriptions

    @GET("api/v1/menu")
    suspend fun menu(): MenuResponse

    @GET("api/v1/folders")
    suspend fun folders(): FolderListResponse

    @POST("api/v1/folders")
    suspend fun createFolder(@Body body: FolderNameRequest): FolderDto

    @PATCH("api/v1/folders/{id}")
    suspend fun renameFolder(@Path("id") id: String, @Body body: FolderNameRequest): FolderDto

    @DELETE("api/v1/folders/{id}")
    suspend fun deleteFolder(@Path("id") id: String)

    @PUT("api/v1/folders/order")
    suspend fun reorderFolders(@Body body: FolderOrderRequest)

    /** [folderId] is a folder UUID or [FOLDER_NONE] for unfiled subscriptions. */
    @PUT("api/v1/folders/{id}/subscriptions/order")
    suspend fun reorderSubscriptions(
        @Path("id") folderId: String,
        @Body body: SubscriptionOrderRequest,
    )

    @GET("api/v1/subscriptions")
    suspend fun subscriptions(): SubscriptionListResponse

    @POST("api/v1/subscriptions")
    suspend fun createSubscription(@Body body: CreateSubscriptionRequest): SubscriptionDto

    @PATCH("api/v1/subscriptions/{id}")
    suspend fun updateSubscription(
        @Path("id") id: String,
        @Body body: UpdateSubscriptionRequest,
    ): SubscriptionDto

    @DELETE("api/v1/subscriptions/{id}")
    suspend fun deleteSubscription(@Path("id") id: String)

    // 3.3 Entries

    @GET("api/v1/entries")
    suspend fun entries(
        @Query("status") status: EntryStatus = EntryStatus.UNREAD,
        @Query("feed_id") feedId: String? = null,
        @Query("folder_id") folderId: String? = null,
        @Query("cursor") cursor: String? = null,
        @Query("limit") limit: Int? = null,
    ): EntryPageResponse

    @GET("api/v1/entries/{id}")
    suspend fun entry(@Path("id") id: Long): EntryDetailDto

    @PUT("api/v1/entries/state")
    suspend fun updateEntryStates(@Body body: EntryStateUpdateRequest)

    @POST("api/v1/entries/mark-all-read")
    suspend fun markAllRead(@Body body: MarkAllReadRequest): MarkAllReadResponse

    @GET("api/v1/unread-count")
    suspend fun unreadCount(): UnreadCountResponse

    // 3.4 Sync

    @GET("api/v1/sync")
    suspend fun sync(
        @Query("since") since: String? = null,
        @Query("cursor") cursor: String? = null,
    ): SyncResponse

    // 3.5 OPML (not used by the Android UI, design 1.2; kept so the client covers the contract)

    @POST("api/v1/opml/import")
    suspend fun importOpml(@Body opml: RequestBody): OpmlImportResponse

    @GET("api/v1/opml/export")
    suspend fun exportOpml(): ResponseBody

    // 3.6 Recommendations

    @GET("api/v1/recommendations")
    suspend fun recommendations(
        @Query("status") status: CandidateStatus = CandidateStatus.NEW,
    ): RecommendationListResponse

    @POST("api/v1/recommendations/{id}/subscribe")
    suspend fun subscribeRecommendation(
        @Path("id") id: String,
        @Body body: RecommendationSubscribeRequest,
    ): SubscriptionDto

    @POST("api/v1/recommendations/{id}/dismiss")
    suspend fun dismissRecommendation(@Path("id") id: String)

    @POST("api/v1/recommendations/{id}/later")
    suspend fun laterRecommendation(@Path("id") id: String)

    @POST("api/v1/recommendations/refresh")
    suspend fun refreshRecommendations(): RefreshQueuedResponse

    @GET("api/v1/interests")
    suspend fun interests(): InterestListResponse

    /** Retrofit percent-encodes [term] (including '/' and non-ASCII) as one path segment. */
    @PUT("api/v1/interests/{term}")
    suspend fun setInterestMode(
        @Path("term") term: String,
        @Body body: InterestModeRequest,
    ): InterestTermDto

    // 3.7 Admin

    @GET("api/v1/admin/invites")
    suspend fun invites(): InviteListResponse

    @POST("api/v1/admin/invites")
    suspend fun createInvite(@Body body: CreateInviteRequest): CreateInviteResponse

    @DELETE("api/v1/admin/invites/{id}")
    suspend fun deleteInvite(@Path("id") id: String)

    // 3.8 Misc

    @GET("api/v1/healthz")
    suspend fun health(): HealthResponse

    @GET("api/v1/openapi.json")
    suspend fun openApi(): ResponseBody

    companion object {
        /** Path / query value meaning "unfiled" (subscriptions without a folder). */
        const val FOLDER_NONE = "none"

        /** Placeholder base URL; replaced per request by [BaseUrlInterceptor]. */
        const val PLACEHOLDER_BASE_URL = "https://trackingfob.invalid/"
    }
}

/** Separate interface for the token refresh call, served by a client without the authenticator. */
interface AuthRefreshApi {
    @POST("api/v1/auth/refresh")
    suspend fun refresh(@Body body: RefreshTokenRequest): TokenResponse
}
