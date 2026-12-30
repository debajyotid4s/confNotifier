package com.call4paper.app.di

import com.call4paper.app.BuildConfig
import com.call4paper.app.data.auth.SessionManager
import com.call4paper.app.data.local.TokenManager
import com.call4paper.app.data.remote.ApiService
import com.jakewharton.retrofit2.converter.kotlinx.serialization.asConverterFactory
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.components.SingletonComponent
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import okhttp3.Authenticator
import okhttp3.Dispatcher
import okhttp3.Interceptor
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.logging.HttpLoggingInterceptor
import retrofit2.Retrofit
import java.util.concurrent.TimeUnit
import javax.inject.Singleton

private const val LOGIN_PATH = "/auth/login"

/** Only these need to know who is asking. Everything else goes out without the token. */
private val Request.isPersonal: Boolean
    get() = url.encodedPath == "/auth/logout" || url.encodedPath == "/me" || url.encodedPath.startsWith("/me/")

private fun Request.withToken(token: String) = newBuilder().header("Authorization", "Bearer $token").build()

@Module
@InstallIn(SingletonComponent::class)
object NetworkModule {
    val json = Json { ignoreUnknownKeys = true }

    @Provides @Singleton
    fun provideOkHttp(tokens: TokenManager, session: dagger.Lazy<SessionManager>): OkHttpClient {
        // OkHttp calls both of these on its own threads, so they may wait.
        val addToken = Interceptor { chain ->
            val request = chain.request()
            val token = if (request.isPersonal) tokens.currentToken ?: runBlocking { session.get().renew(null) } else null
            chain.proceed(if (token == null) request else request.withToken(token))
        }
        // A 401 means the token expired or was revoked: get a new one and repeat, once.
        val renewToken = Authenticator { _, response ->
            val refused = response.request.header("Authorization")?.removePrefix("Bearer ")
            if (refused == null || response.priorResponse != null) null
            else runBlocking { session.get().renew(refused) }?.let(response.request::withToken)
        }
        val logging = HttpLoggingInterceptor().apply {
            level = if (BuildConfig.DEBUG) HttpLoggingInterceptor.Level.BASIC else HttpLoggingInterceptor.Level.NONE
        }
        return OkHttpClient.Builder()
            .connectTimeout(15, TimeUnit.SECONDS)
            // The free server sleeps when unused and takes about a minute to wake up.
            .readTimeout(90, TimeUnit.SECONDS)
            .writeTimeout(15, TimeUnit.SECONDS)
            .addInterceptor(addToken)
            .authenticator(renewToken)
            .addInterceptor(logging)
            .build()
    }

    @Provides @Singleton
    fun provideApi(okHttp: OkHttpClient): ApiService = createApi(okHttp, BuildConfig.API_URL)

    fun createApi(okHttp: OkHttpClient, baseUrl: String): ApiService {
        // The sign-in has its own queue. OkHttp runs five requests at a time to one server:
        // five that wait for a token would otherwise keep out the sign-in that gets it.
        val signIn = okHttp.newBuilder().dispatcher(Dispatcher()).build()
        return Retrofit.Builder()
            .baseUrl(baseUrl)
            .callFactory { request -> (if (request.url.encodedPath == LOGIN_PATH) signIn else okHttp).newCall(request) }
            .addConverterFactory(json.asConverterFactory("application/json".toMediaType()))
            .build()
            .create(ApiService::class.java)
    }
}
