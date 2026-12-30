package com.call4paper.app.data.messaging

import android.util.Log
import com.call4paper.app.data.local.Settings
import com.call4paper.app.data.remote.ApiService
import com.google.firebase.messaging.FirebaseMessaging
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.tasks.await
import kotlinx.coroutines.withTimeoutOrNull
import javax.inject.Inject
import javax.inject.Singleton

private const val TAG = "PushRegistrar"
private const val TOPIC = "all_users"
private const val FCM_WAIT_MS = 5_000L
private const val MONTH_MS = 30L * 24 * 60 * 60 * 1000

/**
 * This phone's push notifications: the token the backend sends news about bookmarks to,
 * and the topic of the daily digest. A failure is logged, never shown: it must not stop
 * a sign-in, and the next start tries again.
 */
@Singleton
class PushRegistrar @Inject constructor(
    private val settings: Settings,
    private val api: dagger.Lazy<ApiService>
) {
    private val fcm get() = FirebaseMessaging.getInstance()

    suspend fun setEnabled(on: Boolean) {
        if (on) register() else attempt("turn off") {
            settings.pushRegisteredAt = 0
            fcm.unsubscribeFromTopic(TOPIC).await()
            currentToken()?.let { api.get().deleteDevice(it) }
        }
    }

    /** Sends this phone's token to the backend, unless the user turned notifications off. */
    suspend fun register() {
        if (!settings.notificationsOn) return
        attempt("register") {
            api.get().postDevice(mapOf("fcm_token" to fcm.token.await()))
            fcm.subscribeToTopic(TOPIC).await()
            settings.pushRegisteredAt = System.currentTimeMillis()
        }
    }

    /** Registers again when the last time failed or was a month ago, as Firebase advises. */
    suspend fun refresh() {
        if (System.currentTimeMillis() - settings.pushRegisteredAt > MONTH_MS) register()
    }

    suspend fun currentToken(): String? = withTimeoutOrNull(FCM_WAIT_MS) {
        try {
            fcm.token.await()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            null
        }
    }

    /**
     * Drops the token at sign-out, so nothing meant for this user reaches the phone, and
     * the next user registers with a new one.
     */
    suspend fun forget() {
        settings.pushRegisteredAt = 0
        withTimeoutOrNull(FCM_WAIT_MS) { attempt("forget") { fcm.deleteToken().await() } }
    }

    private suspend fun attempt(what: String, block: suspend () -> Unit) {
        try {
            block()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            Log.w(TAG, "$what failed", e)
        }
    }
}
