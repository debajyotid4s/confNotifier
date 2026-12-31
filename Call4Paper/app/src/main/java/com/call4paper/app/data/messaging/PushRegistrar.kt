package com.call4paper.app.data.messaging

import android.util.Log
import com.call4paper.app.data.local.Settings
import com.call4paper.app.data.remote.ApiService
import com.google.firebase.messaging.FirebaseMessaging
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.tasks.await
import kotlinx.coroutines.withTimeoutOrNull
import javax.inject.Inject
import javax.inject.Singleton

private const val TAG = "PushRegistrar"
private const val TOPIC = "all_users"
private const val FCM_WAIT_MS = 5_000L
private const val MONTH_MS = 30L * 24 * 60 * 60 * 1000

/** In place of a time: asked for, but not confirmed. It may still happen, so it is due to be repeated and to be undone. */
private const val BEGUN = 1L

/**
 * This phone's push notifications: the topic of the daily summary, for everybody, and the
 * token the backend sends news about bookmarks to, for a signed-in user. They are on until
 * the user turns them off in the app. A failure is logged, never shown: it must not stop a
 * sign-in, and the next start tries again.
 */
@Singleton
class PushRegistrar @Inject constructor(
    private val settings: Settings,
    private val api: dagger.Lazy<ApiService>
) {
    private val fcm get() = FirebaseMessaging.getInstance()
    private val syncing = Mutex()

    /**
     * Brings Firebase and the backend in step with the switch and the sign-in: does what is
     * not done yet or failed before, and registers again after a month, as Firebase advises.
     */
    suspend fun sync(signedIn: Boolean) = syncing.withLock {
        val now = System.currentTimeMillis()
        fun due(doneAt: Long) = now - doneAt > MONTH_MS
        if (settings.notificationsOn) {
            if (signedIn && due(settings.pushRegisteredAt)) attempt("register") {
                val token = currentToken() ?: return@attempt
                settings.pushRegisteredAt = BEGUN
                api.get().postDevice(mapOf("fcm_token" to token))
                settings.pushRegisteredAt = now
            }
            if (due(settings.summaryJoinedAt)) attempt("join the summary") {
                settings.summaryJoinedAt = BEGUN
                withTimeoutOrNull(FCM_WAIT_MS) { fcm.subscribeToTopic(TOPIC).await(); settings.summaryJoinedAt = now }
            }
        } else {
            if (signedIn && settings.pushRegisteredAt > 0) attempt("unregister") {
                api.get().deleteDevice(currentToken() ?: return@attempt)
                settings.pushRegisteredAt = 0
            }
            if (settings.summaryJoinedAt > 0) attempt("leave the summary") {
                withTimeoutOrNull(FCM_WAIT_MS) { fcm.unsubscribeFromTopic(TOPIC).await(); settings.summaryJoinedAt = 0 }
            }
        }
    }

    /** What was registered belongs to a token that Firebase no longer uses. */
    fun startOver() {
        settings.summaryJoinedAt = 0
        settings.pushRegisteredAt = 0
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
        startOver()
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
