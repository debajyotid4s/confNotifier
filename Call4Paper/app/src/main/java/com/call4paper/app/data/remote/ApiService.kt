package com.call4paper.app.data.remote

import kotlinx.serialization.Serializable
import retrofit2.http.Body
import retrofit2.http.DELETE
import retrofit2.http.GET
import retrofit2.http.POST
import retrofit2.http.Path
import retrofit2.http.Query

@Serializable
data class AuthRequest(
    val provider: String,
    val id_token: String,
    val phone_model: String? = null,
    val device_info: String? = null
)

/** [username] is made up by the backend when the account is created, such as "QuietFalcon42". */
@Serializable
data class UserDto(val username: String)

@Serializable
data class AuthResponse(val token: String, val user: UserDto)

@Serializable
data class ConferenceDto(
    val id: Int,
    val name: String,
    val start_date: String? = null,
    val end_date: String? = null,
    val website: String? = null,
    val location: String? = null,
    val organizer: String? = null,
    val category: String? = null,
    val abstract_deadline: String? = null,
    val full_paper_deadline: String? = null,
    val abstract_deadline_previous: String? = null,
    val full_paper_deadline_previous: String? = null,
    val description: String? = null
)

/** The backend. The contract is go_based_scraper/docs/api-spec.yaml. */
interface ApiService {
    /** At most [PAGE] conferences at a time, newest first. */
    @GET("conferences")
    suspend fun getConferences(@Query("offset") offset: Int, @Query("limit") limit: Int = PAGE): List<ConferenceDto>

    @GET("conferences/{id}")
    suspend fun getConference(@Path("id") id: Int): ConferenceDto

    @POST("auth/login")
    suspend fun login(@Body body: AuthRequest): AuthResponse

    /** [body] may name the device (`fcm_token`) that stops getting pushes. */
    @POST("auth/logout")
    suspend fun logout(@Body body: Map<String, String>)

    @GET("me")
    suspend fun getMe(): UserDto

    @DELETE("me")
    suspend fun deleteMe()

    @GET("me/bookmarks")
    suspend fun getBookmarks(): List<ConferenceDto>

    @POST("me/bookmarks/{id}")
    suspend fun addBookmark(@Path("id") id: Int)

    @DELETE("me/bookmarks/{id}")
    suspend fun removeBookmark(@Path("id") id: Int)

    @POST("me/devices")
    suspend fun postDevice(@Body body: Map<String, String>)

    @DELETE("me/devices/{token}")
    suspend fun deleteDevice(@Path("token") token: String)

    companion object {
        const val PAGE = 100
    }
}
